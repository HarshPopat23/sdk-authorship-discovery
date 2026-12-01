# Automated client-go generated mapping verification runner

Automatically verifies generated core-v1 `k8s.io/client-go` (`v0.36.2`) `List` and `Get` mapping candidates against a real **Microcks** container (`quay.io/microcks/microcks-uber:latest-native`), without any handwritten per-resource SDK dispatch table.

## Inputs and generated artifacts

- **Generation inputs** (from [`../kubernetes-go-mapping-generator/results/`](../kubernetes-go-mapping-generator/results/)):
  - `runtimeconditions.sdk-mapping.yaml`
  - `provenance.json`
  - `coverage.json`
- **Authoritative OpenAPI v3 input**: Pinned Kubernetes `v1.36.2` `api__v1_openapi.json` (SHA-256 `a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8`), acquired explicitly via `python prepare.py`.
- **Generated files** (mechanically emitted by `go run .` using `go/packages`, `go/types`, and `go/format`):
  - [`invoke/generated_cases.go`](invoke/generated_cases.go): Typed constructor and receiver-chain callbacks accepting `(ctx context.Context, config *rest.Config)` (no hardcoded `*kubernetes.Clientset`, `kubernetes.NewForConfig`, or `clientset.CoreV1()`).
  - [`results/cases.json`](results/cases.json): Deterministic candidate manifest discovered directly from the Go SDK (`DiscoverPlanFromSDK`), or cross-validated when `--mapping`/`--provenance` are passed.
  - [`results/chains.json`](results/chains.json): Discovered construction-chain diagnostics (seed types, explicit constructor policy, selected steps, and excluded candidates).
  - `.cache/runtimeconditions.sdk-mapping.yaml` (or `--mapping-out`): `RuntimeConditionsSDKMapping` emitted by `verify.py` from live Microcks trace + OpenAPI correlation.

## Typed construction-chain discovery (`chaindiscover/`)

[`chaindiscover/`](chaindiscover/) replaces hardcoded `kubernetes.NewForConfig` / `*kubernetes.Clientset` / `clientset.CoreV1()` assumptions with bounded `go/packages` + `go/types` graph discovery:

- **Explicit seed & environment boundary**:
  - Environment setup (`invoke/main.go`) configures only `*rest.Config` (Microcks URL, `WrapTransport`, `X-Trace-Id`, W3C `traceparent`) and `context.WithTimeout`.
  - Discovery seeds: `*rest.Config` (`Role: "config"`) and fixture `namespace` (`"demo"`). Type information cannot infer URLs, credentials, or constructor purity/network-freeness.
- **Constructor policy & ambiguity**:
  - Supports exported functions returning `T` or `(T, error)` whose parameters match available seeds.
  - Excludes variadic/generic/multi-result (>2) functions, unexported return types, and methods whose parameters cannot be satisfied by the configured seeds; prefers `(T, error)` constructors over non-error `T` constructors (`PreferErrorReturning`).
  - Because `k8s.io/client-go/kubernetes` and `typed/core/v1` (or `typed/apps/v1`) each expose `NewForConfig(*rest.Config)`, omitting `--constructor` honestly fails with ambiguity; `--constructor` (`k8s.io/client-go/kubernetes.NewForConfig` by default) is a visible, documented selection rather than a hidden special case.
- **Non-core (`apps/v1`) demonstration**:
  - `TestRealAppsV1ChainDiscoveryAndCompile` in [`chaindiscover/discover_test.go`](chaindiscover/discover_test.go) runs the exact same `DiscoverChain` mechanism to discover and compile `kubernetes.NewForConfig(config) -> AppsV1() -> Deployments("demo")` for `appsv1.DeploymentInterface` without any `AppsV1` template (compile-verified only; not live-executed against Microcks).
- **Why the old static fixture is not used**: `kubernetes-go-mapping-generator/fixture/main.go` is a small static replay fixture for `kubernetes-go-demo`. This runner derives its entire invocation surface directly from the generator's `runtimeconditions.sdk-mapping.yaml` + `provenance.json` so adding or removing a contract automatically updates the executable test suite.

## Authoritative mock inputs & example recipes

[`mockspec.py`](mockspec.py) builds mock OpenAPI documents **independently** from `.cache/core-v1.json` (never from the mapping's claimed route) and validates every generated `200` `application/json` example against its resolved OpenAPI JSON Schema using `jsonschema`:

- **Path parameter examples** (authored): `namespace="demo"`, `name="fixture-item"` under example name `fixture`.
- **List responses** (authored recipe): `{"apiVersion": "v1", "kind": "<ListKind>", "metadata": {}, "items": []}`.
- **Get responses** (authored recipe): `{"apiVersion": "v1", "kind": "<Kind>", "metadata": {"name": "fixture-item", ...}}` plus any schema-`required` properties populated recursively from the authoritative schema (e.g. `Event.involvedObject: {}`).
- **Negative mock variants**: `rc-kubernetes-sparse` (un-enriched authoritative OpenAPI) and `rc-kubernetes-malformed` (`pods-list` and `configmaps-get` response examples replaced with `'not-json'`).

## Measured coverage (`k8s.io/client-go v0.36.2`)

- **Candidate terminal rules**: 32 (across 16 core-v1 resources: 12 namespaced, 4 cluster-scoped; `List` + `Get` each).
- **Generated cases**: 32/32.
- **Executed & verified against live Microcks**: 32/32 (`routing_and_response_verified`), with exact 1:1 candidate reconciliation in [`results/coverage.json`](results/coverage.json) and sanitized span evidence in [`results/evidence.json`](results/evidence.json).
- **Unsupported / excluded**: Methods outside core-v1 `List`/`Get` (subresources, write verbs, watches, expansion methods, dynamic clients, CRDs, nonempty options) remain excluded upstream by the mapping generator.

## Reproduce

Requires **Docker**, **Go 1.26.x**, and **Python 3.12+**.

1. Acquire dependencies and pinned OpenAPI input:

```sh
python -m pip install -r requirements.txt
go mod download all
python prepare.py
```

2. Start a dedicated disposable Microcks container:

```sh
docker run --rm -p 127.0.0.1:8585:8080 \
  -e SPRING_SERVLET_MULTIPART_MAX_FILE_SIZE=10MB \
  -e SPRING_SERVLET_MULTIPART_MAX_REQUEST_SIZE=12MB \
  -e MANAGEMENT_TRACING_SAMPLING_PROBABILITY=1.0 \
  -e MANAGEMENT_OTLP_LOGS_EXPORT_ENABLED=false \
  -e OTEL_LOGS_EXPORTER=none \
  -e OTEL_METRICS_EXPORTER=none \
  quay.io/microcks/microcks-uber:latest-native
```

> **Windows fallback:** If `-p 127.0.0.1:8585:8080` fails with a socket permission error on Windows, try `-p 127.0.0.1:18585:8080` first; if Docker Desktop on Windows fails to publish on loopback, fall back to `-p 18585:8080` and pass `--host http://127.0.0.1:18585` to `verify.py`.

3. Run unit, schema, static, and live checks:

```sh
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOWORK=off
export GOFLAGS='-mod=readonly -buildvcs=false' CGO_ENABLED=0
go test -count=1 ./...
go vet ./...
go mod verify
python prepare.py --check
python -m unittest -v test_runner.py
python verify.py --host http://127.0.0.1:8585
```

## Platform coverage & limits

- **Tested**: `windows/amd64` host (`Go 1.26.5`, `Python 3.13.13`) against `linux/amd64` `quay.io/microcks/microcks-uber:latest-native` (`sha256:c0daa6b10aefccb68341828dc98d9fd540f8fd5aa4485ed41c2f428582593d91`).
- **Not tested locally**: ARM Mac (`darwin/arm64`) execution has not been run on this machine.
- **Scaling limits**: Covers sequential execution of empty-option core-v1 `List`/`Get` operations; nonempty options, subresources, write verbs, watches, and other Kubernetes API groups remain deferred.
