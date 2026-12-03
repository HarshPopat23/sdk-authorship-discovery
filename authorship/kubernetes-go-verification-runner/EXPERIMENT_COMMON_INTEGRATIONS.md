# Experiment: `common-integrations` Generic HTTP API vs `kubernetes.api` Conditions

## Question Being Tested
For OpenAPI-backed Go SDKs (tested on `k8s.io/client-go v0.36.2` `Pod List` and `ConfigMap Create`), how much of the required Condition information is already captured by the existing immutable `common-integrations` (`v1alpha4`) `api` / `http` schema versus the bespoke `kubernetes.api` (`0.1.0`) extension?

## Selected Inputs & Identities
- **Cases**: `pods-list` (`PodInterface.List`) and `configmaps-create` (`ConfigMapInterface.Create`) discovered by `go/types` without a pre-authored mapping.
- **Authoritative OpenAPI v3**: `https://raw.githubusercontent.com/kubernetes/kubernetes/24e2b02af5543d7910c2bb074c7264df5a8f0467/api/openapi-spec/v3/api__v1_openapi.json` (SHA-256 `a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8`).
- **Generic Extension (immutable)**: `https://runtimeconditions.io/extensions/rc/common-integrations/v1alpha4/runtimeconditions.extension.yaml` (SHA-256 `da8ccc4e830251e6c1d0cfdfec2deb7dd816d18c0eb5be50220f687999860b2f`).
- **Baseline Kubernetes Extension**: `https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml` (SHA-256 `a263b42b11a0f209d9c804e1bc98dbb3e23eb2701ba92adbea899b5b725e7e37`).
- **Note on `interface.spec.version`**: Omitted intentionally because Kubernetes OpenAPI `v1.36.2` has a leading `v` (not matching `common-integrations` semver regex), so the commit-addressed `uri` carries document identity and integrity is recorded in experiment provenance.

## Comparison Table

| Information | Kubernetes-specific output (`kubernetes.api`) | Generic output (`common-integrations` `api/http`) | Recoverable from referenced OpenAPI? | Additional input or platform interpretation needed? | Evidence / limitations |
| :--- | :--- | :--- | :--- | :--- | :--- |
| API/document identity & integrity | Extension ID only; no OpenAPI URI | `spec.format: openapi`, commit-addressed `spec.uri` | Yes (referenced document itself) | SHA-256 integrity stays in provenance (no digest field in `spec`) | Verified in `experiment_common_integrations.py` |
| HTTP method & path template | Not emitted directly | Emitted directly (`GET /api/v1/namespaces/{namespace}/pods`, `POST /api/v1/namespaces/{namespace}/configmaps`) | Yes | None | Confirmed via `verify_observation` + `match_openapi` |
| `operationId` | Not emitted in Condition | Not emitted (`additionalProperties: false`) | Yes (unique lookup by method + template) | Retained in `evidence.json` for traceability | `listCoreV1NamespacedPod`, `createCoreV1NamespacedConfigMap` |
| Kubernetes action / permission verb | Emitted (`list`, `create`) | Not emitted | Yes (`x-kubernetes-action`: `list`, `post` -> `create`) | Requires K8s-aware adapter to map `x-kubernetes-action` to RBAC verb | Verified via `recover_k8s_semantics_from_openapi` |
| `apiGroup` & `apiVersion` | Emitted (`""`, `v1`) | Not emitted | Yes (`x-kubernetes-group-version-kind`) | Requires K8s-aware OpenAPI reader | Verified via `recover_k8s_semantics_from_openapi` |
| Resource & scope | Emitted (`pods`/`configmaps`, `namespaced`) | Not emitted | Yes (path template + `x-kubernetes-*`) | Requires K8s-specific path/scope parser (`classify_top_level_core_path`) | Not universal across non-K8s APIs |
| Request/response schemas | Not emitted | Optional (`requestBodySchema` / `responseSchema`) | Yes (`components.schemas` in OpenAPI) | Not emitted in minimal Condition; full OpenAPI schema lives in `spec.uri` | Verified in `mockspec.py` |
| Namespace & object-name constraints | Not emitted (concrete `demo`/`fixture-item` omitted) | Not emitted (template `{namespace}` preserved) | Parameter schema only (`{namespace}`), not workload value | Workload/runtime config needed for concrete namespace | Neither extension records concrete `"demo"` |
| Auth / configuration requirements | Not emitted | Not emitted | Security schemes only; no credentials | Platform/env bindings (`env-configuration`) needed | Out of scope for both |
| Query-sensitive behaviour (`List` vs `Watch`) | `verb: list` vs `watch` | Same `GET /api/v1/namespaces/{namespace}/pods` | Query param `?watch=true` in OpenAPI | Two empty-option calls do not prove query-sensitive RBAC distinction | Not demonstrated by empty `ListOptions{}` |
| Platform permissions / RBAC | Direct RBAC tuple (`verb`, `apiGroup`, `resource`, `scope`) | HTTP operation only | Recoverable via K8s-specific OpenAPI reader | Platform/RBAC equivalence was not tested | No RBAC adapter exercised |

## Consumer Replay & Conclusion
- **Consumer replay**: `contract.go` (`extractConditionOp`) currently expects `kubernetes.api` fields (`verb`, `apiGroup`, `apiVersion`, `resource`, `scope`), so the existing Go mapping consumer cannot replay generic `api/http` writes without consumer changes.
- **Finding**: For these two cases, the existing immutable `common-integrations` (`v1alpha4`) `api/http` schema is **sufficient for API-operation identity** (`method`, `path`, commit-addressed OpenAPI `spec.uri`), while **Kubernetes-specific RBAC semantics (`verb`, `apiGroup`, `resource`, `scope`) remain absent from the generic Condition and recoverable only through Kubernetes-aware OpenAPI interpretation**. Platform/RBAC equivalence was not tested.

## Reproduce
```sh
cd authorship/kubernetes-go-verification-runner
python -m pip install -r requirements.txt
go mod download all
python prepare.py
python -m unittest -v test_runner.py test_common_integrations.py

# With Docker Microcks running on 127.0.0.1:8585:
python experiment_common_integrations.py --host http://127.0.0.1:8585
```
