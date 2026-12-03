# Pod List vs. Pod Watch Permission-Derivation Experiment

**Scope**: Two operations only — namespaced `Pod` `List` and `Pod` `Watch` (`k8s.io/client-go v0.36.2`, Kubernetes `v1.36.2`).  
**Conclusion for these two operations**: The existing `common-integrations` (`v1alpha4`) `api/http` Condition plus its referenced Kubernetes OpenAPI document **does not contain enough information** to derive exact Kubernetes RBAC permissions for Pod List vs. Pod Watch. An explicit `ambiguous` result (with no actionable `Role`/`RoleBinding` emitted) is the honest outcome.

## 1. What Real `client-go` Calls Sent (Controlled Local Server)

Captured via `podcapture` (`clientset.CoreV1().Pods("perm-demo").List` and `.Watch` with `rest.Config.WrapTransport`, bounded contexts, no credentials recorded):
- **Pod List**: `GET /api/v1/namespaces/perm-demo/pods`, `decodedQuery: {}`, HTTP `200`, `sdkOutcome: list_decoded_ok`.
- **Pod Watch**: `GET /api/v1/namespaces/perm-demo/pods`, `decodedQuery: {"watch": ["true"]}`, HTTP `200`, `sdkOutcome: watch_stream_established_and_stopped`.

*(Captured against a controlled local `httptest.Server`, not Microcks, because Microcks does not serve a Kubernetes watch stream.)*

## 2. Generic `api/http` Conditions vs. Referenced OpenAPI

- Both observations validate against `core.schema.yaml` + `common-integrations` `v1alpha4`, and collapse to **identical** requirement-bearing `interface` fields:
  - `spec.format: openapi`, `spec.uri: https://raw.githubusercontent.com/kubernetes/kubernetes/24e2b02af5543d7910c2bb074c7264df5a8f0467/api/openapi-spec/swagger.json`
  - `operations: [{method: "GET", path: "/api/v1/namespaces/{namespace}/pods"}]`
- **What OpenAPI adds**: `x-kubernetes-group-version-kind` (`kind: Pod`, `version: v1`), `x-kubernetes-action: list`, and an optional query parameter `watch` (`in: query`, `required: false`).
- **Why OpenAPI does not resolve the ambiguity (Authoritative Source Evidence)**: In Kubernetes `v1.36.2` [`requestinfo.go`](https://github.com/kubernetes/kubernetes/blob/v1.36.2/staging/src/k8s.io/apiserver/pkg/endpoints/request/requestinfo.go) (`NewRequestInfo`), collection `GET` requests (`len(Name) == 0 && Verb == "get"`) decode `ListOptions` from `req.URL.Query()` and switch `requestInfo.Verb` from `"list"` to `"watch"` when `opts.Watch` is true. Because OpenAPI lists `watch` as optional, it cannot establish which value a workload actually sent.

## 3. Isolated Consumer Result (`permission_consumer.py`)

Running `derive_permissions(condition, openapi_document)` in an isolated subprocess (with **no** access to Condition names, capture files, trace spans, or K8s baseline profiles) returns the identical result for both Conditions:
- `status`: `"ambiguous"`
- `resource`: `"pods"`, `apiGroup`: `""`, `scope`: `"namespaced"` (Kubernetes-specific interpretation)
- `candidateVerbs`: `["list", "watch"]` (diagnostic possibilities only; `actionablePolicy: null`)
- `missingInformation`:
  1. Selected runtime value of query parameter `"watch"` (optional in OpenAPI; determines `"list"` vs `"watch"`).
  2. Concrete target namespace (Condition path carries `"{namespace}"` template only).

## 4. Live Kubernetes RBAC Verification (`envtest` v1.36.2)

Verified against a real disposable `envtest` `v1.36.2` `kube-apiserver` + `etcd` with RBAC enabled (`authorship/kubernetes-go-envtest-demo/pod_list_watch_rbac_test.go`), using two restricted `ServiceAccount` token clients in namespace `perm-rbac-test` (namespace and identity bindings are explicit test setup, not derived from the Condition):

| Identity | `Pods(ns).List` | `Pods(ns).Watch` |
| :--- | :--- | :--- |
| `list-only-sa` (`verbs: ["list"]`) | **Allowed (`200`)** | **Forbidden (`403`)** (`cannot watch resource "pods"`) |
| `watch-only-sa` (`verbs: ["watch"]`) | **Forbidden (`403`)** (`cannot list resource "pods"`) | **Allowed (`200`)** |

## 5. Design Question for Colin

Since `common-integrations` `api/http` (`v1alpha4`) intentionally omits selected query parameter values (and concrete path parameter bindings like `namespace`), how should Conditions or OpenAPI extensions capture workload-selected query parameters like `watch=true` when distinct runtime behaviors and authorization verbs depend on them? (The existing 37-case coverage study counts remain separate; platform consumption in that study remains `adapter_not_exercised`.)
