# Verification report

Branch: `demo/client-go-core-mapping-generator` (branched from upstream `main` at `a6ca3807b493e58be8f71a1494bef59198a52d8a`).

## Summary

- Generated `results/runtimeconditions.sdk-mapping.yaml`, `results/provenance.json`, and `results/coverage.json` from real `k8s.io/client-go v0.36.2` (`go/packages` + `go/types`) and Kubernetes `v1.36.2` `core-v1.json`.
- Measured coverage: 17 `CoreV1Interface` methods inspected — 16 resource getters emitted and 1 excluded interface method (`RESTClient`, not a resource getter), 32 terminal `list`/`get` rules across 16 core resources (12 namespaced, 4 cluster-scoped), 49 total rules, 149 excluded resource methods.
- Replayed [`fixture/main.go`](fixture/main.go) (panic-guarded in `init()`, never executed) through the **unchanged** [`../kubernetes-go-demo`](../kubernetes-go-demo/) analyser, producing 8 expected Conditions (`pods` list, `configmaps` get, `endpoints` list/get, `nodes` list/get, `namespaces` list/get) and 0 Conditions for the 4 negative fixture calls (empty namespace, dynamic namespace, dynamic object name, nonempty `ListOptions`).
- Validated the generated Profile against `core.schema.yaml` and every Condition against `extension.yaml`.
- Verified ablation: removing `endpoints-list` removed only that Condition; restoring it restored the exact Profile.

## Local verification status (`windows/amd64`, Go `1.26.5`, Python `3.13.13`)

- **Passed**:
  - `go test -count=1 ./...` (real SDK + OpenAPI generation, determinism with reversed OpenAPI order, and 18+ negative/synthetic unit & integration controls)
  - `go vet ./...`
  - `go mod verify`
  - `gofmt -l .`
  - `python prepare.py --check`
  - `python verify.py` (double-run determinism, snapshot match, unchanged `kubernetes-go-demo` static replay, `core.schema.yaml` + `extension.yaml` validation, rule-removal ablation, negative fixture controls)
  - `tests/test_workflows.py` (3/3 tests using Git Bash `C:\Program Files\Git\usr\bin\bash.exe`)
  - `git diff --check`
- **Not available locally**:
  - `actionlint` is not installed on this Windows host.
