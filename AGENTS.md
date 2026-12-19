# AGENTS.md — HarborMaster drydock: KubeVirt

Guidance for AI assistants and maintainers working in this repository
(`goharbormaster/drydock-kubevirt`, the KubeVirt drydock for
HarborMaster).

## Layout

- `main.go` — plugin entry point (go-plugin serve, protocol 1
  handshake) and the schema getters.
- `kubevirt.go` — the implementation: dynamic client for
  `kubevirt.io/v1` VirtualMachine/VirtualMachineInstance objects, typed
  core client for disk PVCs, power control via `spec.running`.
- `schema.go` — connection, additional, settings and per-node fields.
- `kubevirt_test.go` — tests against fake dynamic + typed clients.
- `.github/workflows/` — CI (vet, race tests, cross-builds incl.
  windows/arm64) and `release.yml` (tagged releases only).

## Build and test

```bash
go vet ./...
go test ./...
gofmt -l .              # must print nothing
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -o /tmp/kubevirt-windows-arm64.hdp .
```

`go.mod` requires the released SDK module. Add a temporary `replace` to
a sibling `harbormaster` checkout for unreleased SDK changes and leave
it uncommitted; CI rewrites it against a fresh SDK checkout.

## Rules

- Protocol 1 (`HARBORMASTER_PLUGIN` / `HARBORMASTER_v1`) is additive
  only — never break older HarborMaster binaries.
- Every schema field needs a `Hint` (locales map is optional; the
  English hint is the fallback).
- Secrets are write-only: never log kubeconfig contents, tokens or
  other credential values.
- VM operations must be idempotent per the contract: existing VM +
  `Force` false = resume, absent VM on delete = success.
- Bound every Kubernetes call with a context timeout
  (`operationTimeoutSeconds` setting).
- Commits: one-line subjects. Releases: annotated `vX.Y.Z` tags from
  `main`; tags are immutable once pushed — fix forward with a patch tag.
- **No force-pushes** (branches or tags) without explicit maintainer
  instruction. Docs/CI-only pushes may use `[skip ci]` in the subject.
- CI checkouts initialize SHA-256 repos
  (`GIT_DEFAULT_HASH`/`GIT_DEFAULT_OBJECT_FORMAT` + pre-checkout
  `git config`); keep new workflows consistent with that pattern.
