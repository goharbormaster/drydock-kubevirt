package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	plugins "github.com/goharbormaster/harbormaster/pkg/plugins"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

// KubeVirt API resources (dynamic client, no generated KubeVirt types).
var (
	virtualMachineGVR = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines"}
	vmiGVR            = schema.GroupVersionResource{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances"}
)

// managedByLabel marks everything this drydock creates.
const managedByLabel = "app.kubernetes.io/managed-by"

// defaultRootImage is a containerdisk image bootable on KubeVirt.
const defaultRootImage = "quay.io/containerdisks/ubuntu:24.04"

// KubeVirtDrydock provisions cluster nodes as KubeVirt VirtualMachines
// in an existing Kubernetes cluster: root disk from a containerdisk
// image, extra disks as PVCs, pod networking, and power control through
// the VirtualMachine's spec.running.
type KubeVirtDrydock struct {
	namespace         string
	defaultImage      string
	storageClass      string
	cloudInitUserData string
	timeout           time.Duration
	pollInterval      time.Duration

	kube kubernetes.Interface
	dyn  dynamic.Interface
}

func (d *KubeVirtDrydock) Init(config plugins.PluginConfig) error {
	kubeconfig := strings.TrimSpace(config.Conn["kubeconfig"])
	if kubeconfig == "" {
		return fmt.Errorf("kubeconfig is required")
	}
	restCfg, err := clientcmd.RESTConfigFromKubeConfig([]byte(kubeconfig))
	if err != nil {
		return fmt.Errorf("parse kubeconfig: %w", err)
	}
	d.namespace = strings.TrimSpace(config.Conn["namespace"])
	if d.namespace == "" {
		d.namespace = "default"
	}
	d.defaultImage = strings.TrimSpace(config.Additional["image"])
	if d.defaultImage == "" {
		d.defaultImage = defaultRootImage
	}
	d.storageClass = strings.TrimSpace(config.Additional["storageClass"])
	d.cloudInitUserData = config.Additional["cloudInitUserData"]
	d.timeout = 10 * time.Minute
	d.pollInterval = 5 * time.Second
	if v := strings.TrimSpace(config.Settings["operationTimeoutSeconds"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			d.timeout = time.Duration(n) * time.Second
		}
	}
	if v := strings.TrimSpace(config.Settings["pollIntervalSeconds"]); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			d.pollInterval = time.Duration(n) * time.Second
		}
	}
	if d.kube, err = kubernetes.NewForConfig(restCfg); err != nil {
		return fmt.Errorf("kube client: %w", err)
	}
	if d.dyn, err = dynamic.NewForConfig(restCfg); err != nil {
		return fmt.Errorf("kubevirt client: %w", err)
	}
	return nil
}

func (d *KubeVirtDrydock) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d.timeout)
}

// dnsName normalizes s to a DNS-1123 label fragment.
func dnsName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// vmName builds the Kubernetes object name for one node, prefixed by the
// HarborMaster cluster so equal node names in different clusters never
// collide in the shared namespace.
func vmName(cluster, name string) string {
	c, n := dnsName(cluster), dnsName(name)
	full := n
	if c != "" {
		full = c + "-" + n
	}
	if len(full) > 63 {
		full = strings.Trim(full[:63], "-")
	}
	if full == "" {
		full = "harbormaster-vm"
	}
	return full
}

func (d *KubeVirtDrydock) CreateVM(args plugins.CreateVMArgs) error {
	ctx, cancel := d.ctx()
	defer cancel()
	name := vmName(args.ClusterName, args.Name)

	existing, err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Get(ctx, name, metav1.GetOptions{})
	switch {
	case err == nil:
		if !args.Force {
			// Contract: resume - make sure the VM is set to run.
			return d.setRunning(ctx, existing, true)
		}
		if err := d.deleteVM(ctx, name); err != nil {
			return err
		}
	case apierrors.IsNotFound(err):
	default:
		return fmt.Errorf("get KubeVirt VM %q: %w", name, err)
	}

	if err := d.createDisks(ctx, name, args.Disks); err != nil {
		return err
	}
	vm := d.buildVM(name, args)
	if _, err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Create(ctx, vm, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("create KubeVirt VM %q: %w", name, err)
	}
	slog.Info("created KubeVirt VM", "cluster", args.ClusterName, "name", name, "cpu", args.CPU, "ram", args.RAM)
	return nil
}

// createDisks provisions one PVC per additional disk.
func (d *KubeVirtDrydock) createDisks(ctx context.Context, vm string, disks []plugins.Disk) error {
	for i, disk := range disks {
		claim := fmt.Sprintf("%s-disk-%d", vm, i)
		sizeGB := int64(disk.SizeGB)
		if sizeGB <= 0 {
			sizeGB = 10
		}
		spec := corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: *resource.NewQuantity(sizeGB<<30, resource.BinarySI),
				},
			},
		}
		if d.storageClass != "" {
			sc := d.storageClass
			spec.StorageClassName = &sc
		}
		pvc := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{
				Name:      claim,
				Namespace: d.namespace,
				Labels:    map[string]string{managedByLabel: "harbormaster", "harbormaster/vm": vm},
			},
			Spec: spec,
		}
		if _, err := d.kube.CoreV1().PersistentVolumeClaims(d.namespace).Create(ctx, pvc, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create disk %q: %w", claim, err)
		}
	}
	return nil
}

func (d *KubeVirtDrydock) buildVM(name string, args plugins.CreateVMArgs) *unstructured.Unstructured {
	image := strings.TrimSpace(args.Template)
	if image == "" {
		image = d.defaultImage
	}
	ram := args.RAM
	if ram <= 0 {
		ram = 4096
	}
	cpu := args.CPU
	if cpu <= 0 {
		cpu = 2
	}

	disks := []interface{}{
		map[string]interface{}{"name": "rootdisk", "disk": map[string]interface{}{"bus": "virtio"}},
	}
	volumes := []interface{}{
		map[string]interface{}{"name": "rootdisk", "containerDisk": map[string]interface{}{"image": image}},
	}
	for i, disk := range args.Disks {
		dn := fmt.Sprintf("data-%d", i)
		bus := strings.TrimSpace(disk.DiskConfig["diskBus"])
		if bus == "" {
			bus = "virtio"
		}
		disks = append(disks, map[string]interface{}{"name": dn, "disk": map[string]interface{}{"bus": bus}})
		volumes = append(volumes, map[string]interface{}{
			"name":                  dn,
			"persistentVolumeClaim": map[string]interface{}{"claimName": fmt.Sprintf("%s-disk-%d", name, i)},
		})
	}
	if strings.TrimSpace(d.cloudInitUserData) != "" {
		disks = append(disks, map[string]interface{}{"name": "cloudinitdisk", "disk": map[string]interface{}{"bus": "virtio"}})
		volumes = append(volumes, map[string]interface{}{
			"name":             "cloudinitdisk",
			"cloudInitNoCloud": map[string]interface{}{"userData": d.cloudInitUserData},
		})
	}

	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "kubevirt.io/v1",
		"kind":       "VirtualMachine",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": d.namespace,
			"labels": map[string]interface{}{
				managedByLabel:       "harbormaster",
				"kubevirt.io/domain": name,
			},
		},
		"spec": map[string]interface{}{
			"running": true,
			"template": map[string]interface{}{
				"metadata": map[string]interface{}{
					"labels": map[string]interface{}{"kubevirt.io/domain": name},
				},
				"spec": map[string]interface{}{
					"domain": map[string]interface{}{
						"devices": map[string]interface{}{
							"disks":      disks,
							"interfaces": []interface{}{map[string]interface{}{"name": "default", "masquerade": map[string]interface{}{}}},
						},
						"resources": map[string]interface{}{
							"requests": map[string]interface{}{
								"memory": fmt.Sprintf("%dMi", ram),
								"cpu":    strconv.Itoa(cpu),
							},
						},
					},
					"networks": []interface{}{map[string]interface{}{"name": "default", "pod": map[string]interface{}{}}},
					"volumes":  volumes,
				},
			},
		},
	}}
}

func (d *KubeVirtDrydock) DeleteVM(args plugins.DeleteVMArgs) error {
	ctx, cancel := d.ctx()
	defer cancel()
	return d.deleteVM(ctx, vmName(args.ClusterName, args.Name))
}

func (d *KubeVirtDrydock) deleteVM(ctx context.Context, name string) error {
	propagation := metav1.DeletePropagationBackground
	delOpts := metav1.DeleteOptions{PropagationPolicy: &propagation}
	if err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Delete(ctx, name, delOpts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete KubeVirt VM %q: %w", name, err)
	}
	// A leftover VMI (after a force delete) would keep running.
	if err := d.dyn.Resource(vmiGVR).Namespace(d.namespace).Delete(ctx, name, delOpts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete KubeVirt VMI %q: %w", name, err)
	}
	pvcs, err := d.kube.CoreV1().PersistentVolumeClaims(d.namespace).List(ctx, metav1.ListOptions{LabelSelector: "harbormaster/vm=" + name})
	if err != nil {
		return fmt.Errorf("list disks of %q: %w", name, err)
	}
	for _, pvc := range pvcs.Items {
		if err := d.kube.CoreV1().PersistentVolumeClaims(d.namespace).Delete(ctx, pvc.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("delete disk %q: %w", pvc.Name, err)
		}
	}
	slog.Info("deleted KubeVirt VM", "name", name)
	return nil
}

func (d *KubeVirtDrydock) GetVMIP(args plugins.VMArgs) (string, error) {
	ctx, cancel := d.ctx()
	defer cancel()
	name := vmName(args.ClusterName, args.Name)
	for {
		vmi, err := d.dyn.Resource(vmiGVR).Namespace(d.namespace).Get(ctx, name, metav1.GetOptions{})
		if err == nil {
			ifaces, _, _ := unstructured.NestedSlice(vmi.Object, "status", "interfaces")
			for _, i := range ifaces {
				m, ok := i.(map[string]interface{})
				if !ok {
					continue
				}
				if ip, _ := m["ipAddress"].(string); ip != "" {
					return ip, nil
				}
			}
		} else if !apierrors.IsNotFound(err) {
			return "", fmt.Errorf("get KubeVirt VMI %q: %w", name, err)
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("timed out waiting for VMI %q IP: %w", name, ctx.Err())
		case <-time.After(d.pollInterval):
		}
	}
}

func (d *KubeVirtDrydock) StartVM(args plugins.VMArgs) error {
	return d.setRunningByName(args, true)
}

func (d *KubeVirtDrydock) StopVM(args plugins.VMArgs) error {
	return d.setRunningByName(args, false)
}

func (d *KubeVirtDrydock) setRunningByName(args plugins.VMArgs, running bool) error {
	ctx, cancel := d.ctx()
	defer cancel()
	vm, err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Get(ctx, vmName(args.ClusterName, args.Name), metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get KubeVirt VM %q: %w", args.Name, err)
	}
	return d.setRunning(ctx, vm, running)
}

func (d *KubeVirtDrydock) setRunning(ctx context.Context, vm *unstructured.Unstructured, running bool) error {
	if err := unstructured.SetNestedField(vm.Object, running, "spec", "running"); err != nil {
		return fmt.Errorf("set running=%v: %w", running, err)
	}
	if _, err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Update(ctx, vm, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("update KubeVirt VM %q: %w", vm.GetName(), err)
	}
	return nil
}

func (d *KubeVirtDrydock) GetVMPowerState(args plugins.VMArgs) (plugins.PowerState, error) {
	ctx, cancel := d.ctx()
	defer cancel()
	name := vmName(args.ClusterName, args.Name)
	if _, err := d.dyn.Resource(virtualMachineGVR).Namespace(d.namespace).Get(ctx, name, metav1.GetOptions{}); err != nil {
		if apierrors.IsNotFound(err) {
			return plugins.PowerStateUnknown, nil
		}
		return plugins.PowerStateUnknown, fmt.Errorf("get KubeVirt VM %q: %w", name, err)
	}
	vmi, err := d.dyn.Resource(vmiGVR).Namespace(d.namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return plugins.PowerStateOff, nil
		}
		return plugins.PowerStateUnknown, fmt.Errorf("get KubeVirt VMI %q: %w", name, err)
	}
	phase, _, _ := unstructured.NestedString(vmi.Object, "status", "phase")
	if phase == "Running" {
		return plugins.PowerStateOn, nil
	}
	return plugins.PowerStateOff, nil
}
