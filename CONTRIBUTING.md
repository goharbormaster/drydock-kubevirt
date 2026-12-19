# Contributing to HarborMaster drydock: KubeVirt

Thanks for your interest in improving this KubeVirt drydock
for HarborMaster plugins! For community standards, see
[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md); for the org-wide rules, see
the main [harbormaster repository](https://github.com/goharbormaster/harbormaster).

## Getting started

- Requires Go 1.27+ (see `go.mod`).
- This is the KubeVirt drydock plugin for HarborMaster: `kubevirt.go`
  implements the VM lifecycle against the KubeVirt API, `schema.go`
  declares the fields.
- Build and test (the SDK comes from the released module in `go.mod`;
  add a temporary `replace` to a sibling `harbormaster` checkout if you
  need unreleased SDK changes):

  ```bash
  go vet ./...
  go test ./...
  gofmt -l .   # must print nothing
  ```

- Cross-compile check (releases ship linux/amd64, linux/arm64,
  windows/amd64, windows/arm64, darwin/amd64, darwin/arm64):

  ```bash
  CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -o /tmp/kubevirt-windows-arm64.hdp .
  ```

## Pull requests

- Branch from `main` with a prefixed slug: `feat/<slug>`,
  `fix/<slug>`, `docs/<slug>`, `ci/<slug>`, `chore/<slug>`
- One-line commit subjects (see the PR template checklist); squash
  merges land as a single commit, so write the subject to read well
  standalone in this repo's history
- Keep the plugin focused: KubeVirt provisioning only. Schema examples
  must carry descriptions **and** hints (the HarborMaster UI renders both)
- Update `README.md` whenever the schema or workflows change, and add a
  `changelogs/<version>.md` entry for user-visible changes
- CI must be green (vet, race tests, cross-builds); Dependabot
  GitHub-Actions PRs may auto-merge after checks pass

## Releases

Releases are cut from annotated `v*` tags on `main` by
`.github/workflows/release.yml` (binaries + `checksums.txt`). Tags are
immutable once published — fix forward with a new patch tag.
