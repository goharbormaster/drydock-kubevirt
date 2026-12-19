# HarborMaster drydock: KubeVirt

<a href="#contributors"><img src="https://img.shields.io/badge/all_contributors-0-orange.svg?style=flat-square" alt="All Contributors"></a>

A [HarborMaster](https://github.com/goharbormaster/harbormaster)
**drydock** that provisions cluster nodes as
[KubeVirt](https://kubevirt.io) VirtualMachines in an existing
Kubernetes cluster. The root disk comes from a containerdisk image,
additional node disks become PVCs, and power operations drive the
VirtualMachine's `spec.running`.

Drydock plugins are standalone RPC binaries implementing
`plugins.PluginProvider` from the public SDK (`pkg/plugins` in the main
repository). Full guide:
[docs/drydocks.md](https://github.com/goharbormaster/harbormaster/blob/main/docs/drydocks.md).

## Requirements

- A Kubernetes cluster with KubeVirt installed (`kubevirt.io/v1`).
- A bootable containerdisk image for the root disk (default
  `quay.io/containerdisks/ubuntu:24.04`), with an SSH server the cluster
  credentials can reach.
- Optional: a `cloud-init` user-data snippet to install your SSH key or
  configure the guest user.

## Connection fields

| Field | Required | What |
|---|---|---|
| Kubeconfig | yes | Contents of a kubeconfig with access to the KubeVirt cluster. Stored on the cluster record, redacted in API responses. |
| Namespace | no | Namespace for the VirtualMachine objects and disks (default `default`). |

## Additional fields

| Field | What |
|---|---|
| Root disk image | Containerdisk image used when the deployment does not override the template. |
| Storage class | Storage class for additional node disks (empty = cluster default). |
| Cloud-init user data | Optional user-data injected into every VM; empty disables the cloud-init disk. |

## Settings

- **Operation timeout** - how long to wait for a VM IP or power
  transition.
- **Poll interval** - how often the VirtualMachineInstance status is
  polled.

## How nodes are created

- One `VirtualMachine` named `<cluster>-<node>` in the configured
  namespace, `spec.running: true`.
- CPU/memory from the deploy form, root disk from the image, each
  additional disk as a `PersistentVolumeClaim` named
  `<vm>-disk-<n>` attached with the per-disk bus (default `virtio`).
- Pod networking with a `masquerade` interface; `GetVMIP` reads the
  address from the VMI status.
- `CreateVM` is idempotent: an existing VM is resumed (powered on)
  unless `Force` requests a recreate. `DeleteVM` removes the VM, its
  VMI and its disks, and is a no-op when they are already gone.

## Build & install

The binary file stem is the plugin name:

```bash
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -o kubevirt.hdp .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o kubevirt.hdp .
```

Install it in **Drydocks → Install Drydock**, attach this `README.md`
(shown as the plugin description), or use the CLI:

```bash
harbormaster drydock install ./kubevirt.hdp --name kubevirt
```

## Development

```bash
go test ./...     # fake dynamic + typed clients, no live KubeVirt needed
go vet ./...
gofmt -l .        # must print nothing
```

`go.mod` requires a released HarborMaster SDK module. For unreleased SDK
changes, add a temporary `replace` to a sibling `harbormaster` checkout
and leave it uncommitted.

## Contract notes

- `Init` receives three namespaces: `Conn` (credentials), `Additional`
  (per-deployment), `Settings` (operator settings from
  Settings → Drydocks). Fall back to schema `Default`s in `Init` -
  the host does not fill them in.
- Log structured JSON to stderr in hclog shape (`@message`/`@level`);
  lines with a `"cluster"` attribute are mirrored into the cluster's
  job log in the UI.
- There is no context on the RPC methods: cancelling a job kills the
  plugin process. Bound outbound calls with `context.WithTimeout`.
- Per-node schema fields (Target `disk`/`network`) arrive per object in
  `Disk.DiskConfig` / `Network.NetworkConfig`.

Licensed under Apache-2.0.

## Contributors

<!-- ALL-CONTRIBUTORS-LIST:START - Do not remove or modify this section -->
<!-- prettier-ignore-start -->
<!-- markdownlint-disable -->
<!-- markdownlint-restore -->
<!-- prettier-ignore-end -->

<!-- ALL-CONTRIBUTORS-LIST:END -->

This project follows the [all-contributors](https://github.com/all-contributors/all-contributors) specification. Contributions of any kind welcome!
