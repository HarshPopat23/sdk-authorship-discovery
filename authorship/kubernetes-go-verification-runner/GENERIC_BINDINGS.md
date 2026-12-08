# Generic SDK Field Bindings & Fixture Policy Separation

## Overview

This follow-up separates **domain/fixture semantics** from the **shared SDK discovery, argument-binding, and Go code-generation machinery** so that `chaindiscover`, `contract.go` binding primitives, and `codegen.go` no longer depend on Kubernetes-specific concepts (`Scope == "namespaced"`, `HasNamespace`, `NameDirect`, `NamePtr`, `NameField`, `fixtureNamespace`, or `ResponseHas*`).

## Architecture

### Shared Generic Layer

- **`chaindiscover/discover.go`**
  - `Policy.StringArgValue` replaces `Policy.FixtureNamespace`; `ArgBinding.Kind = "stringLiteral"` / `Role = "string_arg"` replaces `"fixtureNamespace"` / `"namespace"`.
  - `bindProducerParams` accepts `"string_getter"` (as well as `"namespaced"` for compatibility with existing manifest specs).
- **`contract.go` (generic resolution & policy interface)**
  - `SDKBindingPolicy`: interface (`DefaultStringArgValue`, `TargetScope`, `EnrichDiscoveredCase`, `ResolveTerminalArgs`, `ResolveResponseAssertions`) so `ReadAndCrossValidatePlanWithPolicy`, `validateCasesAndDiscoverChains`, and `DiscoverPlanFromSDKWithPolicy` have zero hardcoded Kubernetes fixture defaults or heuristics.
  - `TerminalArg`: `Kind` (`"structLiteral"`, `"literalString"`, `"patchType"`, `"byteSlice"`, `"zero"`), `TypeRef`, `LiteralValue`, `FieldBindings`.
  - `FieldBindingSpec` / `FieldBinding` / `FieldSegment`: typed multi-segment field paths (`struct` and `*struct`, including promoted fields through embedded structs) with `classifyStringType` supporting `string`, named string types (e.g. `TenantID`), type aliases (e.g. `ProjectAlias = string`), and `*string` / `*NamedString`.
  - `ResolveStructFieldBindings` and `ResolveResponseAssertions`: validate field exportability, cycle/depth bounds, ambiguity across embedded structs, conflicting assignments, and supported leaf types.
  - `ResponseAssertionSpec` / `ResponseAssertion`: generic `"sliceLenEqZero"` and `"fieldEquals"` assertions on `FieldPath`.
- **`codegen.go`**
  - Renders `rcPtr[T any](v T) *T { return &v }` only when needed, builds arbitrary nested struct/pointer literals from `FieldBindings`, and emits generic `ResponseChecks` (`sliceLenEqZero`, `fieldEquals`) with zero references to Kubernetes scopes, namespaces, or object names.

### Kubernetes Fixture Policy Layer

- **`k8s_fixture_policy.go`**
  - Houses `FixtureNamespace` (`"demo"`), `FixtureObjectName` (`"fixture-item"`), `FixturePatchMediaType` (`"application/merge-patch+json"`), `KubernetesFixturePolicy` (implementing `SDKBindingPolicy`), `DefaultKubernetesFixturePolicy()`, `findKubernetesIdentityCarrier`, `ResolveKubernetesTerminalArgs`, `ResolveKubernetesResponseAssertions`, and the Kubernetes entrypoint wrappers (`ReadAndCrossValidate`, `ReadAndCrossValidatePlan`, `DiscoverPlanFromSDK`).

## Supplying Another Vocabulary

A non-Kubernetes SDK plugs in without touching `codegen.go` or `chaindiscover`:

1. Pass `chaindiscover.Policy{StringArgValue: "<value>"}` (e.g. `"proj-alpha"`) to `chaindiscover.DiscoverSDKTargets` / `DiscoverChain`.
2. Map each target method's struct parameters to `[]FieldBindingSpec` and call `ResolveStructFieldBindings(rootStruct, specs)` to populate `TerminalArg{Kind: "structLiteral", FieldBindings: ...}`.
3. Map response structs to `[]ResponseAssertionSpec` and call `ResolveResponseAssertions(retStruct, specs)` to populate `ResolvedCase.ResponseChecks`.
4. Call `GenerateGoCasesFromPlan(plan)` to emit compilable, deterministic Go invocation code.

## Compiled Synthetic Proof

`TestSyntheticMultiVocabularyCompiledAndExecuted` in `synthetic_sdk_e2e_test.go` exercises the shared pipeline against an isolated temporary Go module (`example.com/acme/synthetic`) containing:
- Colliding package names (`alpha/v1` and `beta/v1`),
- Custom named string (`TenantID`), alias (`ProjectAlias = string`), pointer (`*string`), nested pointer struct (`*TenantMeta`), and promoted field through an embedded struct (`AuditStamp.Region *string`),
- Chain discovery (`NewClient` -> `Scope("proj-alpha")` -> `Upsert`), generic `ResolveStructFieldBindings`, generic `ResolveResponseAssertions`, and `GenerateGoCasesFromPlan`,
- Real `go test -count=1 -v ./invoke` compilation and execution asserting both runtime arguments and response checks.

Negative cases in `identity_carrier_test.go` (`TestGenericFieldBindingNegativeCases`) verify clear errors for missing fields, unexported fields, ambiguous promoted selectors, conflicting assignments, unsupported leaf types, max-depth exhaustion, and invalid response assertion types.

## Remaining Assumptions & Scope Boundaries

- **Transport seed discovery**: `findHTTPConfigSeed` still discovers the SDK config struct by capability (`Host string` and `WrapTransport(http.RoundTripper) http.RoundTripper`).
- **Existing Microcks open items (unchanged by design)**: the `23` `force=false` `Apply`/`ApplyStatus` query-param dispatch mismatches and `6` `componentstatuses` unmatched routes remain out of scope for this refactor.

## Regression Verification (Microcks `1.16.0`)

Re-running all `159` generated candidates against `quay.io/microcks/microcks-uber:1.16.0` produced **0 regressions** compared to the PR #19 baseline:
- `159` compiled candidates, `159` emitting HTTP requests, `0` local pre-request failures
- `153` `all_observed_requests_matched`, `6` `no_requests_matched`
- `130` `sdkSuccess` & `responseVerified`
- `0` candidate-level differences across all `159` `generatedInvocations` and all 3 stage controls (`no-examples`, `examples-without-put`, `examples-with-put`).
