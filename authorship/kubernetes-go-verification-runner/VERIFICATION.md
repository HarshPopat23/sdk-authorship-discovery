# Verification report

Branch: `demo/client-go-construction-chains` (branched from upstream `main` at `0e1287ac716f229fbf4627ef3815807f0e519788`, merged PR #12; independent of unmerged `demo/client-go-typed-arguments`).

## Summary

- Replaced hardcoded `kubernetes.NewForConfig`, `*kubernetes.Clientset`, and `clientset.CoreV1()` assumptions with [`chaindiscover/`](chaindiscover/), discovering `(*rest.Config) -> *kubernetes.Clientset -> CoreV1Interface -> <ResourceInterface>` from resolved `go/packages` + `go/types`.
- Updated `invoke/generated_cases.go` callbacks to accept `(ctx context.Context, config *rest.Config)` and handle constructor errors explicitly (`constructionError` vs `sdkSuccess`).
- Verified `chaindiscover` via synthetic compiled tests (positive chains, error-returning constructors, pointer/value method sets, embedded interfaces, package-name collisions, reordered inputs, ambiguity, cycles, budgets, signature mutation) and a real `apps/v1` `DeploymentInterface` discovery/compile test (`kubernetes.NewForConfig -> AppsV1 -> Deployments("demo")`, compile-verified only; not live Microcks executed).
- Fixed pre-existing Windows CRLF line-ending comparison in `verify.py` (`test_failed_rerun_removes_stale_evidence`).

- Cross-validated all 32 candidate terminal rules from `kubernetes-go-mapping-generator` (`runtimeconditions.sdk-mapping.yaml` + `provenance.json`) against `k8s.io/client-go v0.36.2` via `go/packages` + `go/types`.
- Mechanically generated `invoke/generated_cases.go` and `results/cases.json` (verified deterministic across reversed contract order).
- Built authoritative OpenAPI v3 mock inputs (`rc-kubernetes-core`, `rc-kubernetes-sparse`, `rc-kubernetes-malformed`) independently from `core-v1.json` and validated all 32 response examples against their resolved OpenAPI JSON Schemas.
- Executed all 32 generated `client-go` cases against `quay.io/microcks/microcks-uber:latest-native` (`windows/amd64` host + `linux/amd64` container, port `18585`), verified independent Microcks trace spans and OpenAPI/Condition joins (`32/32` `routing_and_response_verified`), and confirmed all negative controls (malformed HTTP-200 decode failure, sparse 404, missing trace 404, unmatched request 404, synthetic duplicate span, and 4 wrong-mapping mutations).

## Local verification status (`windows/amd64`, Go `1.26.5`, Python `3.13.13`)

- **Passed**:
  - `go test -count=1 ./...`
  - `go vet ./...`
  - `go mod verify`
  - `gofmt -l .`
  - `python prepare.py --check`
  - `python -m unittest -v test_runner.py` (3/3 tests)
  - `python verify.py --host http://127.0.0.1:18585 --out results/evidence.json --coverage-out results/coverage.json` (`GENERATED RUNNER VERIFIED: 32/32 candidates verified`)
  - `tests/test_workflows.py` (3/3 tests with Git Bash `C:\Program Files\Git\usr\bin\bash.exe`)
  - `git diff --check`
- **Not run / blocked on this host**:
  - `actionlint` (not installed on this Windows host)
  - ARM Mac (`darwin/arm64`) execution (not available on this machine)
