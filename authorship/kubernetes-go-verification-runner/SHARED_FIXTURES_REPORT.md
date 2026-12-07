# Shared SDK Arguments & Mock Responses Report (`fix/shared-sdk-fixtures`)

**Branch**: `fix/shared-sdk-fixtures` (base `5bc7d09`, includes merged PR #18)  
**Tested Microcks Image & Platform**: `quay.io/microcks/microcks-uber:1.16.0` (`sha256:0e487a792d542595fe718ec278d22ad9f5f954bb2d84446388d570ca4452b618`, `linux/amd64` container on `windows/amd64` host; `MAX_UPLOAD_FILE_SIZE=20MB`, `SPRING_SERVLET_MULTIPART_MAX_REQUEST_SIZE=20MB`).

## 1. Root-Cause Table (47 Baseline Failures)

| Baseline Failure Category | Count | Root Cause Found | Reusable Rule Changed |
| :--- | :---: | :--- | :--- |
| `Apply` / `ApplyStatus` local errors | 24 | `*ApplyConfiguration` embeds `*ObjectMetaApplyConfiguration` with `*string` `Name`/`Namespace` | `findIdentityCarrier` + `codegen.go` support `*string` and pointer-to-struct carriers (preferring unique embedded carrier) |
| `Events.*WithEventNamespace` local errors | 6 | `corev1.Event` embeds `ObjectMeta` (with `Name` + `Namespace`) plus `InvolvedObject`; `Namespace` was omitted | `codegen.go` populates `Namespace` on `namespaced` carriers with `HasNamespace`, and `findIdentityCarrier` prefers embedded carrier |
| Cluster-scoped `namespaces`/`nodes`/`persistentvolumes` `400` | 8 | `apiexamples.py` omitted `request` on no-parameter operations, causing Microcks `1.16.0` `no_response_found` | `apiexamples.py` always emits `request` (`{'parameters': ...}` or `{}`) |
| `componentstatuses-list` `400` (`no_response_available`) | 1 | Same omitted `request` key in `APIExamples` | Same shared `apiexamples.py` `request` fix |
| `Scale` (`2`) & `TokenRequest` (`1`) decode errors | 3 | `mockspec.build_example_from_schema` hardcoded `apiVersion: "v1"` instead of `autoscaling/v1` / `authentication.k8s.io/v1` | `apiexamples.py` derives `apiVersion` from `x-kubernetes-group-version-kind` (`group/version`) |
| `componentstatuses` writes (`Create`/`Update`/`Patch`/`Delete`/`DeleteCollection`) | 5 | No `POST`/`PUT`/`PATCH`/`DELETE` routes exist in `v1.36.2` `core/v1` OpenAPI | Left explicit as `unmatched_route_or_missing_example` (no fabricated routes) |

## 2. Identity-Selection Policy & Limitations

- **Structural rule (`findIdentityCarrier` in `contract.go`)**: Inspects exported `Name` (`string` or `*string`) and `Namespace` (`string` or `*string`) directly on the struct, or on exported struct/`*struct` fields. When multiple subfields qualify, a **unique embedded carrier** (`f.Embedded() == true`, e.g. `metav1.ObjectMeta` or `*metaapplyv1.ObjectMetaApplyConfiguration`) is selected over non-embedded subfields (`InvolvedObject`, `Target`, `Template`). Multiple equally eligible embedded carriers are rejected as ambiguous (returning an empty carrier).
- **Limitation**: Embedded preference is a fixture heuristic, not a universal guarantee of arbitrary API semantics; `Namespace` is populated only when `Scope == "namespaced"` and `HasNamespace` is true.

## 3. Exact `force` (vs. `fieldManager`) Diagnosis for the 23 `Apply` / `ApplyStatus` Failures

- Recording `queryKeys` in `invoke/main.go` revealed that all `23` `Apply` / `ApplyStatus` calls sent `PATCH` with `queryKeys: ["force"]` (`?force=false` from `metav1.ApplyOptions{}`), **not** `fieldManager`.
- **Controlled diagnostic comparison (`configmaps-apply` on Microcks `1.16.0`)**:
  - Existing generated example (`namespace=demo`, `name=fixture-item`): HTTP `400`, `no_response_found`, `sdkSuccess=false`.
  - Equivalent example adding `force: "false"`: HTTP `200`, `response_selected`, `sdkSuccess=true`.
- Kept as diagnostic evidence only (not altered in the headline `159`-candidate metrics).

## 4. Three-Stage Controls & Candidate-Level Reconciliation (`159` Candidates)

- **Three-stage controls (`results/microcks-apiexamples-improved/stage-*.json`)**:
  - `no-examples`: `5/5` HTTP `404` (`operation_not_found`).
  - `examples-without-put`: `4/4` single-request calls `200` (`sdkSuccess=true`); handwritten `Get->Update` `[200, 404]` (`partially_matched`, `sdkSuccess=false`).
  - `examples-with-put`: `5/5` `200` (`sdkSuccess=true`), including handwritten `Get->Update` (`2` requests under one trace).
  - Deliberate mismatch (`GET .../configmaps/other`): route matched (`readCoreV1NamespacedConfigMap`), HTTP `400` (`no_response_found`).
- **Headline before/after (`results/microcks-apiexamples/` vs `results/microcks-apiexamples-improved/`)**:
  - Baseline: `159` compiled, `129` emitted requests (`30` local errors), `124` `all_observed_requests_matched`, `112` `sdkSuccess` & `responseVerified`, `47` unsuccessful.
  - Improved: `159` compiled, **`159` emitted requests (`0` local errors)**, **`153` `all_observed_requests_matched`**, **`130` `sdkSuccess` & `responseVerified`**, `29` unsuccessful (`still_ok=112`, `newly_ok=18`, `regressed=0`, `still_fail=29`).
  - Remaining `29`: `23` `Apply`/`ApplyStatus` (`example_argument_dispatch_mismatch` on `?force=false`) and `6` `componentstatuses` write/apply methods (`unmatched_route_or_missing_example`, `404` — no authoritative OpenAPI route).

## 5. Verification Summary

- `microcks_apiexamples_experiment.py --stage no-examples|examples-without-put|examples-with-put|full` against `quay.io/microcks/microcks-uber:1.16.0`: **Passed**.
- Controlled `force=false` diagnostic comparison on `quay.io/microcks/microcks-uber:1.16.0`: **Passed**.
- `python -m unittest -v test_apiexamples.py test_runner.py`, `go test -count=1 ./...`, `go vet ./...`, `go mod verify`, `gofmt -l .`, `python prepare.py --check`, `python tests/test_workflows.py` (Git Bash), `git diff --check`: **Passed**.
