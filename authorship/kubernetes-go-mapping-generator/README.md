# Kubernetes Go core-v1 mapping generator

Experimental SDK-authoring tooling that generates candidate `RuntimeConditionsSDKMapping` rules for `k8s.io/client-go` (`v0.36.2`) core-v1 `List` and `Get` operations by joining resolved Go types (`go/packages` + `go/types`) with the authoritative Kubernetes `v1.36.2` core-v1 OpenAPI v3 specification.

This is **offline SDK-authoring tooling**: it never executes application code or SDK operations to generate mappings, and it leaves the merged consumer in [`../kubernetes-go-demo`](../kubernetes-go-demo/) unchanged.

## Selected inputs and integrity

- **Go**: `1.26.x` (`go 1.26.0`, no `toolchain` pin).
- **Kubernetes Go modules**: `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` pinned at `v0.36.2` (module replacements are rejected).
- **Authoritative OpenAPI v3**: Kubernetes `v1.36.2` revision `24e2b02af5543d7910c2bb074c7264df5a8f0467` `api/openapi-spec/v3/api__v1_openapi.json`, SHA-256 `a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8` (113 paths, 248 HTTP operations).
- **Existing extension & profile schema**: [`../kubernetes-go-demo/inputs/extension.yaml`](../kubernetes-go-demo/inputs/extension.yaml) (`https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml`) and [`../kubernetes-go-demo/inputs/core.schema.yaml`](../kubernetes-go-demo/inputs/core.schema.yaml), verified by SHA-256 in `prepare.py --check`.

## Discovery and join algorithm

1. **Typed SDK discovery (`discover.go`)**:
   - Loads `k8s.io/client-go/kubernetes`, `k8s.io/client-go/kubernetes/typed/core/v1`, `k8s.io/api/core/v1`, and `k8s.io/apimachinery/pkg/apis/meta/v1` via `go/packages` and verifies module versions with no `Replace`.
   - Resolves `(*kubernetes.Clientset).CoreV1() -> CoreV1Interface`, completes embedded interfaces (`Complete()`), and inspects every getter on `CoreV1Interface`:
     - `(string) <CoreV1ResourceInterface>` → `namespaced` getter candidate.
     - `() <CoreV1ResourceInterface>` → `cluster` getter candidate.
     - Anything else (e.g. `RESTClient() rest.Interface`) is recorded in `excludedInterfaceMethods` as an excluded `CoreV1Interface` method, not a resource getter.
   - Inspects `List` and `Get` on each resource interface by resolved `go/types` identity (`context.Context`, `metav1.ListOptions`/`GetOptions`, `error`, non-variadic):
     - For `List`, inspects the returned `*corev1.<X>List` struct's `Items` slice element type to derive the API object type (never by stripping `"List"` from a type name).
     - For `Get`, inspects the returned `*corev1.<X>` named object type.
     - Cross-checks `List` and `Get` object types when both exist; rejects mismatches.
2. **OpenAPI v3 index (`openapi.go`)**:
   - Verifies the OpenAPI JSON SHA-256 before parsing.
   - Indexes only `GET` operations on the four top-level `/api/v1/` resource path shapes (`namespaced` collection/object and `cluster` collection/object, excluding `/status` and `/finalize` subresources on `/api/v1/namespaces/{name}` and deeper subresource/proxy paths).
   - Validates `operationId`, `x-kubernetes-action`, and `x-kubernetes-group-version-kind` (`group: ""`, `version: "v1"`).
3. **Fail-closed join (`join.go`)**:
   - Joins `(scope, action, group="", version="v1", kind=ObjectName)` to the OpenAPI index.
   - Requires **exactly one** matching OpenAPI operation; extracts the literal REST `resource` segment from the matched path template (never by pluralizing Go type names).
   - Zero matches or >1 matches are recorded in `excludedMethods` and emit no terminal rule.
4. **Strict emission (`emit.go`)**:
   - Emits `runtimeconditions.sdk-mapping.yaml` (strictly compatible with `kubernetes-go-demo`'s `KnownFields(true)` YAML decoder), `provenance.json`, and `coverage.json` atomically.

## Worked examples

- **Pod List (namespaced)**:
  - SDK: `(*Clientset).CoreV1()` → `CoreV1Interface.Pods(string)` (`scope=namespaced`, `argumentCount=1`, `nonEmptyString`) → `PodInterface.List(context.Context, metav1.ListOptions)` returning `*corev1.PodList` whose `Items` is `[]corev1.Pod` (`Kind=Pod`).
  - OpenAPI: `GET /api/v1/namespaces/{namespace}/pods` (`operationId: listCoreV1NamespacedPod`, `x-kubernetes-action: list`, `GVK: ""/v1/Pod`) → literal `resource=pods`.
  - Condition: `{verb: list, apiGroup: "", apiVersion: v1, resource: pods, scope: namespaced}`.
- **Namespace List/Get (cluster-scoped)**:
  - SDK: `CoreV1Interface.Namespaces()` (`scope=cluster`, `argumentCount=0`, no namespace constraint) → `NamespaceInterface.Get` returning `*corev1.Namespace`.
  - OpenAPI: `GET /api/v1/namespaces/{name}` (`operationId: readCoreV1Namespace`, `scope=cluster`, `resource=namespaces`), not misclassified as namespaced despite `"namespaces"` in the path.
  - Condition: `{verb: get, apiGroup: "", apiVersion: v1, resource: namespaces, scope: cluster}`.
- **Endpoints List/Get (irregular resource name)**:
  - SDK: `CoreV1Interface.Endpoints(string)` → `EndpointsInterface.List` (`*corev1.EndpointsList`, `Items []corev1.Endpoints`) / `.Get` (`*corev1.Endpoints`).
  - OpenAPI: `GET /api/v1/namespaces/{namespace}/endpoints` (`resource=endpoints`, not `endpointss`).

## Measured coverage (`k8s.io/client-go v0.36.2` + `core-v1.json`)

- **Inspected `CoreV1Interface` methods**: 17 total — **16** resource getters emitted (`12` namespaced + `4` cluster-scoped) and **1** excluded interface method (`RESTClient() rest.Interface`, not a resource getter).
- **Generated rules**: **49** total (`1` root `core-client` + `16` resource getter rules + `32` terminal `list`/`get` rules).
- **Excluded resource methods**: 149 methods outside `List`/`Get` scope (e.g. `Create`, `Update`, `UpdateStatus`, `Delete`, `Watch`, `Patch`, `Apply`, `GetLogs`, `Evict`, `Bind`, `ProxyGet`).
- **OpenAPI routes**: 113 paths, 248 HTTP operations indexed; 0 invalid top-level routes.

## Output files

- [`results/runtimeconditions.sdk-mapping.yaml`](results/runtimeconditions.sdk-mapping.yaml): Generated `RuntimeConditionsSDKMapping` consumed by `kubernetes-go-demo`.
- [`results/provenance.json`](results/provenance.json): Module versions, OpenAPI URL/SHA-256, extension ID, and per-rule join evidence.
- [`results/coverage.json`](results/coverage.json): Measured getter/method/resource counts and all excluded getters/methods with reasons.

## Reproduce

1. Acquire dependencies and pinned OpenAPI input (network-enabled setup step):

```sh
python -m pip install -r requirements.txt
go mod download all
(cd fixture && go mod download all)
(cd ../kubernetes-go-demo && go mod download all)
python prepare.py
```

2. Run generator tests, static checks, and consumer replay (offline):

```sh
go test -count=1 ./...
go vet ./...
go mod verify
python prepare.py --check
python verify.py
```

## Limits and next steps

- **Candidate contracts, not behavioural proof**: Static `go/types` + OpenAPI joins establish typed/API contract alignment, not runtime HTTP behaviour across all 32 generated operations. Future Microcks verification (building on PR #10) can consume `results/provenance.json` (`matchedContracts[]`) to target behavioural trace checks per generated `(sdk, openapi)` pair.
- **Deferred**: Other API groups (`apps/v1`, `rbac.authorization.k8s.io/v1`, etc.), dynamic clients, CRDs, watches/streaming, subresources, write verbs (`Create`/`Update`/`Patch`/`Delete`), nonempty options, wrapper flow analysis, and production profiler integration.
