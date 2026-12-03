# Bounded `common-integrations` Coverage Study (Corrected Classification)

This study evaluates whether the immutable `common-integrations` (`v1alpha4`) `api/http` Condition is adequate across a finite **37-case** matrix on branch `experiment/common-integrations-sdk-api`.

## 1. Measured Counts by Invocation Origin, Backend, and Control Kind

- **Total cases**: `37` (`33` positive/gap probes, `4` expected negative/rejection controls, `0` unexpected failures).
- **By `invocationOrigin`**:
  - `generated_real_sdk`: `10` (`9` `k8s.io/client-go` calls `generated_and_correlated`; `1` `go-github` discovery attempt `generation_unsupported`)
  - `handwritten_real_sdk`: `1` (`github.com/google/go-github/v69/github` `Repositories.Get` `handwritten_and_correlated`)
  - `generated_synthetic_sdk`: `1` (offline `*http.Client` fixture `generation_unsupported`, expected negative control)
  - `raw_http_synthetic`: `25` (`22` `raw_http_correlated`, `1` `static_spec_validated`, `2` `expected_rejection`)
- **By `backend`**:
  - `microcks`: `8` (live `quay.io/microcks/microcks-uber:latest-native` for `k8s.io/client-go` top-level operations)
  - `controlled_local_server`: `24` (`22` `raw_http_synthetic` + `1` `generated_real_sdk` `Pods.UpdateStatus` + `1` `handwritten_real_sdk` `go-github` `Repositories.Get`)
  - `none_discovery_only`: `2` (`nonk8s-gogithub-discovery-probe`, `nonk8s-synthetic-sdk-discovery-reject`)
  - `none_openapi_only`: `3` (`openapi-duplicate-operationid-reject`, `openapi-cyclic-missing-ref-reject`, `openapi-303-vs-310-dialect`)

## 2. Correlation, HTTP Outcome, SDK Decoding, and Response Verification

- **Positive & gap probes (`33`)**:
  - `9` `generated_real_sdk` (`k8s.io/client-go`): request correlated, HTTP `200`, SDK decode succeeded, response verified.
  - `1` `handwritten_real_sdk` (`go-github` `Repositories.Get`): request correlated to `/repos/{owner}/{repo}`, HTTP `200`, Go struct decode succeeded (`octocat/Hello-World`), response verified.
  - `21` `raw_http_synthetic` HTTP probes (`HEAD`, `OPTIONS`, `TRACE`, params, bodies, pagination, `202`+poll, bounded SSE, `$ref` resolution, missing `operationId`): request correlated, expected HTTP status (`200`/`201`/`204`/`404`), response verified (`sdkDecodeOutcome: not_applicable_raw_http`).
  - `1` `raw_http_synthetic` static dialect check (`openapi-303-vs-310-dialect`): `static_spec_validated`.
  - `1` `generated_real_sdk` non-K8s discovery probe (`nonk8s-gogithub-discovery-probe`): `generation_unsupported`.
- **Expected negative/rejection controls (`4` — kept separate from unexpected failures)**:
  - `body-malformed-200`: `requestCorrelation: matched` (`GET /items-malformed`), `httpStatus: 200` (transport succeeded), `sdkDecodeOutcome: not_applicable_raw_http`, `responseVerification: failed` (`responseParsingOutcome: failed`, `JSONDecodeError`).
  - `openapi-duplicate-operationid-reject`: `requestCorrelation: rejected_before_http` (`Rejected: duplicate operationId 'dupOp'`).
  - `openapi-cyclic-missing-ref-reject`: `requestCorrelation: rejected_before_http` (`Rejected` on both cyclic `A->B->A` and missing `#/components/schemas/Missing`).
  - `nonk8s-synthetic-sdk-discovery-reject`: `generation_unsupported` (`no HTTP transport config struct found in example.com/nonk8ssdk import graph`).

## 3. Concrete Representation Gaps & Collisions (Question B)

- `represented_directly`: `4` (`HEAD`, `OPTIONS`, synthetic `TRACE`, missing-`operationId` `GET /ping` — `common-integrations` `v1alpha4` enum accepts `TRACE`).
- `represented_via_referenced_spec`: `20` (request/response schemas, `204`/`404` status codes, `multipart/form-data`, `application/octet-stream`, `param-query-repeated-tags` `style=form, explode=true` defined in OpenAPI, `k8s-subresource-pods-status` `/status` preserved in `path` and defined in OpenAPI, `$ref` resolution, OpenAPI `3.0.3`/`3.1.0`, cluster-scoped `Namespaces.List`, handwritten `go-github` `GET`).
- `partially_represented`: `4`:
  - `behavior-pagination-multirequest`: captures `2` spans per call, but Condition deduplicates to one `{GET, /events}` and drops cursor termination.
  - `behavior-async-202-poll`: captures `2` spans (`POST /jobs` -> `202`, `GET /jobs/{jobId}` -> `200`), but Condition drops ordering/polling dependency.
  - `behavior-sse-stream-bounded`: captures bounded `text/event-stream` (`2` frames), but Condition omits streaming semantics.
  - `k8s-namespaced-vs-all-namespaces`: preserves distinct paths (`/api/v1/namespaces/{namespace}/pods` vs `/api/v1/pods`), but omits explicit RBAC scope/namespace binding.
- `representation_collision`: `5` cases across `3` paired collision groups (distinct workload requirements emit identical `{method, path}` Conditions):
  - `query-items-collision` (`param-query-required-limit` + `param-query-collision-filter`): `GET /items?limit=25` and `GET /items?filter=active&sort=desc` both emit `{method: GET, path: /items}`. Matters when the workload relies on required query parameters for bounded reads, filtering, or authorization scope (whereas incidental query values do not constitute a schema gap).
  - `header-orders-collision` (`param-header-required-idempotency` + `param-header-collision-audit`): `POST /orders` with `Idempotency-Key` + `X-Tenant=alpha` vs `X-Tenant=beta` + `X-Audit-Mode=strict` both emit `{method: POST, path: /orders}`. Matters because idempotency guarantees and tenant/audit routing alter the mutation's operational contract.
  - `k8s-list-watch-collision` (`k8s-list-vs-watch-pair`): Kubernetes `List` (`GET .../pods`) and `Watch` (`GET .../pods?watch=true`) both emit `{method: GET, path: /api/v1/namespaces/{namespace}/pods}`. Matters because Kubernetes RBAC enforces `list` and `watch` as separate authorization verbs.
- `rejected_input`: `2` (invalid OpenAPI negative controls: `openapi-duplicate-operationid-reject` and `openapi-cyclic-missing-ref-reject`, which tests a non-terminating direct `$ref` cycle `A->B->A` and a dangling `$ref`—not valid recursive object/array schemas).
- `not_assessed`: `2` (unsupported discovery probes that emitted no Condition: `nonk8s-gogithub-discovery-probe`, `nonk8s-synthetic-sdk-discovery-reject`).

## 4. Observed vs. Possible / Untested Limitations

- **Observed generator limitation (`DiscoverPlanFromSDK` in `contract.go`)**: `findHTTPConfigSeed` requires a `client-go`-style config struct with `Host` and `WrapTransport`, rejecting `github.com/google/go-github/v69/github@v69.2.0` (`no HTTP transport config struct found`). Meanwhile, a handwritten `go-github` `Repositories.Get` call against a local `httptest.Server` succeeded (`200`) and produced a valid `api/http` Condition.
- **Observed mock fixture limitation (`mockspec.py`)**: `classify_top_level_core_path` skips subresources, so Microcks (`rc-kubernetes-core`) returns `404` for `PodInterface.UpdateStatus`. The real generated `client-go` `Pods.UpdateStatus` call was therefore exercised against `controlled_local_server` instead.
- **Observed OpenAPI matcher limitation (`evidence.match_openapi`)**: Requires `operationId` (`Rejected('missing operationId')`), whereas path-only matching resolves `GET /ping` without `operationId`.
- **Possible / untested platform limitations (Question C)**: `adapter_not_exercised` (`37/37`). No Kubernetes RBAC or platform adapter exists in this repository, so whether downstream platform tooling can recover `list` vs `watch`, `subresource`, query/header constraints, or pagination/streaming semantics from the referenced OpenAPI spec—or fails due to the observed representation collisions—remains **untested**, not an observed platform failure.

## 5. Commands & Outcomes

- `python coverage_study.py --host http://127.0.0.1:18585` (live Microcks): **Passed** (`37` cases reconciled; `0` unexpected failures).
- `python experiment_common_integrations.py --host http://127.0.0.1:18585`: **Passed** (`COMMON-INTEGRATIONS EXPERIMENT VERIFIED: 2/2 cases correlated and validated`).
- `python prepare.py --check`: **Passed** (`PINNED INPUTS VERIFIED`).
- `python -m unittest -v test_runner.py test_common_integrations.py test_coverage_study.py`: **Passed** (`13` tests `OK`).
- `go test -count=1 ./...`, `go vet ./...`, `go mod verify`, `gofmt -l .`: **Passed**.
- `python tests/test_workflows.py` (Git Bash): **Passed**.
