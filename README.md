# KubeVirt Drydock

<a href="#contributors"><img src="https://img.shields.io/badge/all_contributors-0-orange.svg?style=flat-square" alt="All Contributors"></a>

Provisions Kubernetes nodes as KubeVirt VirtualMachines in an existing Kubernetes cluster, through the KubeVirt API with a dynamic client (no KubeVirt SDK dependency).

The deploy form's **template** is the root containerdisk image (the configured default applies when empty). CPU/RAM come from the deploy form; the first disk is the containerdisk root, extra disks become PersistentVolumeClaims attached to the VM, and nodes use pod networking with a masquerade interface.

## Installation via HarborMaster CLI

Install this drydock into HarborMaster from its GitHub release
(SHA-256-verified) with one command:

```bash
harbormaster drydock install goharbormaster/drydock-kubevirt
```

Requires the `drydocks:manage` permission on the HarborMaster server.
Afterwards the plugin appears in the Drydocks view with its connection
settings. Building from source is covered below.

## Prerequisites

1. A Kubernetes cluster with [KubeVirt](https://kubevirt.io) installed (`kubevirt.io/v1`).
2. A kubeconfig for that cluster (stored on the cluster record, redacted in API responses).
3. A bootable containerdisk image whose guest runs an SSH server the cluster SSH credentials can reach, and optionally a cloud-init snippet to install your key.

## Connection fields

| Field | Required | Description |
|---|---|---|
| `kubeconfig` | yes | Kubeconfig contents with access to the KubeVirt cluster |
| `namespace` | no | Namespace for the VirtualMachine objects and disks (default `default`) |

## Additional fields

| Field | Default | Description |
|---|---|---|
| `image` | `quay.io/containerdisks/ubuntu:24.04` | Root containerdisk image when the deploy form sets no template |
| `storageClass` | cluster default | Storage class for the additional-disk PVCs |
| `cloudInitUserData` | — | Optional cloud-init user-data injected into every VM (empty disables the cloud-init disk) |

## Plugin settings (Settings → Drydocks)

`operationTimeoutSeconds` (600), `pollIntervalSeconds` (5).

## Behavior & limitations

- **CreateVM** creates a `VirtualMachine` named `<cluster>-<node>` with `spec.running: true`, the root disk from the containerdisk image, one PVC per additional disk (`<vm>-disk-<n>`, per-disk bus from the deploy form), and a masquerade interface on the pod network. Re-running without `force` resumes (powers on) the existing VM; `force` deletes and recreates it with its disks.
- **GetVMIP** polls the VirtualMachineInstance status until an interface address appears (bounded by the operation timeout).
- **StartVM**/**StopVM** patch `spec.running`; **GetVMPowerState** reads the VMI phase (`running` = on, no VMI = off, unknown VM = unknown).
- **DeleteVM** removes the VM, any leftover VMI and the disk PVCs; deleting an absent VM succeeds.
- Additional disks are PVC-backed: size them in the deploy form and make sure the storage class supports `ReadWriteOnce`.
- Per-node schema: `diskBus` (`virtio`/`scsi`/`sata`).

## Build & install

Built by `cmd/tools/buildplugins` into `plugins/drydocks/<os>/<arch>/kubevirt.hdp` (+ this README as `kubevirt.md`) like every plugin, or upload the binary in the Drydocks view / `harbormaster drydock install`.


## Contributors

<!-- ALL-CONTRIBUTORS-LIST:START - Do not remove or modify this section -->
<!-- prettier-ignore-start -->
<!-- markdownlint-disable -->
<!-- markdownlint-restore -->
<!-- prettier-ignore-end -->

<!-- ALL-CONTRIBUTORS-LIST:END -->

This project follows the [all-contributors](https://github.com/all-contributors/all-contributors) specification. Contributions of any kind welcome!
