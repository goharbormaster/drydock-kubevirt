package main

import (
	"context"
	"strings"
	"testing"
	"time"

	plugins "github.com/goharbormaster/harbormaster/pkg/plugins"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
)

func newTestDrydock(objs ...runtime.Object) (*KubeVirtDrydock, *dynamicfake.FakeDynamicClient, *k8sfake.Clientset) {
	listKinds := map[schema.GroupVersionResource]string{
		virtualMachineGVR: "VirtualMachineList",
		vmiGVR:            "VirtualMachineInstanceList",
	}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds, objs...)
	kube := k8sfake.NewSimpleClientset()
	d := &KubeVirtDrydock{
		namespace:    "default",
		defaultImage: defaultRootImage,
		timeout:      5 * time.Second,
		pollInterval: time.Millisecond,
		kube:         kube,
		dyn:          dyn,
	}
	return d, dyn, kube
}

func testVM(name string, running bool) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "kubevirt.io/v1",
		"kind":       "VirtualMachine",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": "default",
		},
		"spec": map[string]interface{}{"running": running},
	}}
}

func testVMI(name, ip, phase string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "kubevirt.io/v1",
		"kind":       "VirtualMachineInstance",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": "default",
		},
		"status": map[string]interface{}{
			"phase": phase,
			"interfaces": []interface{}{
				map[string]interface{}{"ipAddress": ip},
			},
		},
	}}
}

func TestSchemaHints(t *testing.T) {
	for _, hint := range []string{} {
		_ = hint
	}
	conn := []plugins.ConnFieldSchema{}
	conn = append(conn, ConnectionSchema...)
	for _, f := range AdditionalSchema {
		conn = append(conn, f.ConnFieldSchema)
	}
	for _, f := range PerNodeSchema {
		conn = append(conn, f.ConnFieldSchema)
	}
	for _, f := range conn {
		if f.Hint == "" {
			t.Errorf("field %q has no Hint", f.Key)
		}
	}
	for _, f := range SettingsSchema {
		if f.Hint == "" {
			t.Errorf("settings field %q has no Hint", f.Key)
		}
	}
}

func TestInitRequiresKubeconfig(t *testing.T) {
	d := &KubeVirtDrydock{}
	if err := d.Init(plugins.PluginConfig{}); err == nil {
		t.Fatal("Init without kubeconfig must fail")
	}
}

func TestInitParsesKubeconfig(t *testing.T) {
	kubeconfig := `apiVersion: v1
kind: Config
clusters:
- cluster:
    server: https://127.0.0.1:6443
  name: test
contexts:
- context:
    cluster: test
    user: test
  name: test
current-context: test
users:
- name: test
  user:
    token: abc
`
	d := &KubeVirtDrydock{}
	if err := d.Init(plugins.PluginConfig{Conn: map[string]string{"kubeconfig": kubeconfig}}); err != nil {
		t.Fatal(err)
	}
	if d.namespace != "default" {
		t.Errorf("namespace = %q, want default", d.namespace)
	}
	if d.kube == nil || d.dyn == nil {
		t.Fatal("clients not initialized")
	}
	if d.timeout <= 0 || d.pollInterval <= 0 {
		t.Errorf("timeout/pollInterval not defaulted: %v/%v", d.timeout, d.pollInterval)
	}
}

func TestCreateVMCreatesVirtualMachine(t *testing.T) {
	d, dyn, kube := newTestDrydock()
	args := plugins.CreateVMArgs{
		VMArgs: plugins.VMArgs{ClusterName: "prod", Name: "worker-1"},
		CPU:    2,
		RAM:    4096,
		Disks:  []plugins.Disk{{SizeGB: 20, DiskConfig: map[string]string{"diskBus": "scsi"}}},
	}
	if err := d.CreateVM(args); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	vm, err := dyn.Resource(virtualMachineGVR).Namespace("default").Get(ctx, "prod-worker-1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("VM not created: %v", err)
	}
	mem, _, _ := unstructured.NestedString(vm.Object, "spec", "template", "spec", "domain", "resources", "requests", "memory")
	cpu, _, _ := unstructured.NestedString(vm.Object, "spec", "template", "spec", "domain", "resources", "requests", "cpu")
	if mem != "4096Mi" || cpu != "2" {
		t.Errorf("resources = %s/%s, want 4096Mi/2", mem, cpu)
	}
	running, _, _ := unstructured.NestedBool(vm.Object, "spec", "running")
	if !running {
		t.Error("VM should be created running")
	}
	vols, _, _ := unstructured.NestedSlice(vm.Object, "spec", "template", "spec", "volumes")
	claim := ""
	for _, v := range vols {
		m := v.(map[string]interface{})
		if pvc, ok := m["persistentVolumeClaim"].(map[string]interface{}); ok {
			claim, _ = pvc["claimName"].(string)
		}
	}
	if claim != "prod-worker-1-disk-0" {
		t.Errorf("disk claim = %q, want prod-worker-1-disk-0", claim)
	}
	pvc, err := kube.CoreV1().PersistentVolumeClaims("default").Get(ctx, "prod-worker-1-disk-0", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("PVC not created: %v", err)
	}
	if got := pvc.Spec.Resources.Requests.Storage().Value(); got != 20<<30 {
		t.Errorf("PVC size = %d, want %d", got, int64(20)<<30)
	}
}

func TestCreateVMResumesExistingVM(t *testing.T) {
	d, dyn, _ := newTestDrydock(testVM("prod-worker-1", false))
	if err := d.CreateVM(plugins.CreateVMArgs{VMArgs: plugins.VMArgs{ClusterName: "prod", Name: "worker-1"}}); err != nil {
		t.Fatal(err)
	}
	vm, err := dyn.Resource(virtualMachineGVR).Namespace("default").Get(context.Background(), "prod-worker-1", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	running, _, _ := unstructured.NestedBool(vm.Object, "spec", "running")
	if !running {
		t.Error("resume should set spec.running=true")
	}
	list, _ := dyn.Resource(virtualMachineGVR).Namespace("default").List(context.Background(), metav1.ListOptions{})
	if len(list.Items) != 1 {
		t.Errorf("VM count = %d, want 1 (no duplicate)", len(list.Items))
	}
}

func TestGetVMIPReturnsInterfaceAddress(t *testing.T) {
	d, _, _ := newTestDrydock(testVMI("prod-worker-1", "10.0.0.5", "Running"))
	ip, err := d.GetVMIP(plugins.VMArgs{ClusterName: "prod", Name: "worker-1"})
	if err != nil {
		t.Fatal(err)
	}
	if ip != "10.0.0.5" {
		t.Errorf("ip = %q, want 10.0.0.5", ip)
	}
}

func TestGetVMIPTimeout(t *testing.T) {
	d, _, _ := newTestDrydock()
	d.timeout = 50 * time.Millisecond
	if _, err := d.GetVMIP(plugins.VMArgs{ClusterName: "prod", Name: "worker-1"}); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
}

func TestPowerStateLifecycle(t *testing.T) {
	d, dyn, _ := newTestDrydock(testVM("prod-worker-1", false))
	args := plugins.VMArgs{ClusterName: "prod", Name: "worker-1"}

	state, err := d.GetVMPowerState(args)
	if err != nil || state != plugins.PowerStateOff {
		t.Fatalf("state = %v, %v; want off", state, err)
	}
	if err := d.StartVM(args); err != nil {
		t.Fatal(err)
	}
	vm, _ := dyn.Resource(virtualMachineGVR).Namespace("default").Get(context.Background(), "prod-worker-1", metav1.GetOptions{})
	if running, _, _ := unstructured.NestedBool(vm.Object, "spec", "running"); !running {
		t.Error("StartVM must set spec.running=true")
	}

	if _, err := dyn.Resource(vmiGVR).Namespace("default").Create(context.Background(), testVMI("prod-worker-1", "10.0.0.5", "Running"), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	state, err = d.GetVMPowerState(args)
	if err != nil || state != plugins.PowerStateOn {
		t.Fatalf("state = %v, %v; want on", state, err)
	}

	if err := d.StopVM(args); err != nil {
		t.Fatal(err)
	}
	vm, _ = dyn.Resource(virtualMachineGVR).Namespace("default").Get(context.Background(), "prod-worker-1", metav1.GetOptions{})
	if running, _, _ := unstructured.NestedBool(vm.Object, "spec", "running"); running {
		t.Error("StopVM must set spec.running=false")
	}

	state, err = d.GetVMPowerState(plugins.VMArgs{ClusterName: "missing", Name: "nope"})
	if err != nil || state != plugins.PowerStateUnknown {
		t.Fatalf("missing VM state = %v, %v; want unknown", state, err)
	}
}

func TestDeleteVMRemovesVMAndDisks(t *testing.T) {
	d, dyn, kube := newTestDrydock()
	args := plugins.CreateVMArgs{
		VMArgs: plugins.VMArgs{ClusterName: "prod", Name: "worker-1"},
		Disks:  []plugins.Disk{{SizeGB: 5}},
	}
	if err := d.CreateVM(args); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteVM(plugins.DeleteVMArgs{VMArgs: args.VMArgs}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := dyn.Resource(virtualMachineGVR).Namespace("default").Get(ctx, "prod-worker-1", metav1.GetOptions{}); err == nil {
		t.Error("VM still exists after DeleteVM")
	}
	if _, err := kube.CoreV1().PersistentVolumeClaims("default").Get(ctx, "prod-worker-1-disk-0", metav1.GetOptions{}); err == nil {
		t.Error("disk PVC still exists after DeleteVM")
	}
	// Deleting again is a no-op (contract: absent is fine).
	if err := d.DeleteVM(plugins.DeleteVMArgs{VMArgs: args.VMArgs}); err != nil {
		t.Errorf("second DeleteVM = %v, want nil", err)
	}
}

func TestVMName(t *testing.T) {
	cases := []struct{ cluster, name, want string }{
		{"prod", "worker-1", "prod-worker-1"},
		{"Prod Cluster", "Worker_01", "prod-cluster-worker-01"},
		{"", "worker-1", "worker-1"},
	}
	for _, c := range cases {
		if got := vmName(c.cluster, c.name); got != c.want {
			t.Errorf("vmName(%q, %q) = %q, want %q", c.cluster, c.name, got, c.want)
		}
	}
	long := vmName(strings.Repeat("cluster", 10), strings.Repeat("node", 10))
	if len(long) > 63 {
		t.Errorf("vmName length = %d, want <= 63", len(long))
	}
}
