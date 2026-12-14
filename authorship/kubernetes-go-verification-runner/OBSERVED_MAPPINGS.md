# Observed SDK Mappings (`evidence.py`)

## What This Emits

`python evidence.py` connects the `159` discovered `client-go` candidates (`results/cases.json`, `results/chains.json`) and replayed Microcks `1.16.0` experiment evidence from merged PR #21 (`results/optional-query-verification/full/experiment-results.json`) with the pinned `core/v1` OpenAPI document to produce:

- `results/observed-sdk-mapping.yaml` (`RuntimeConditionsSDKMapping`, `apiVersion: runtimeconditions.io/sdk-mapping/v1alpha1`)
- `results/observed-sdk-provenance.json` (discovery provenance: `openapiSha256`, `sdkModule`, `sdkVersion`, `extensionId`, `fixturePolicy`, and `reconciliation` counts)

*(No fresh Microcks run was performed for this emitter-only change; invocation, fixture generation, and trace-correlation code are unchanged.)*

## What the Mapping Proves vs. What Remains Unresolved

- **Verified SDK-to-operation links (`153 / 159`)**: For each passing candidate, the mapping records the exact Go receiver/method/chain, ordered HTTP request observations (`method`, authoritative `pathTemplate`, optional `operationId`, `httpStatus`), and `condition.writes` derived from OpenAPI `x-kubernetes-action` + `x-kubernetes-group-version-kind` + Kubernetes path template (covering top-level resources, `deletecollection`, and subresources such as `pods/eviction`, `pods/status`, `nodes/status`, `namespaces/finalize`).
- **Observed query parameters vs. application requirements**: Query parameters seen during fixture runs (such as `force=false` from `metav1.ApplyOptions{}`) are recorded under `observedQuery` with `status: observed_fixture_or_sdk_default` and `applicationRequirementStatus: unresolved_needs_rest_extension`, **not** as unconditional application constraints. Absent queries (`status: absent`) and redacted/truncated queries (`status: redacted_or_truncated`, omitting exact values) are kept distinct.
- **Fixture separation**: Fixture observations are kept separate from application requirements. Path templates come from authoritative OpenAPI templates (`{namespace}`, `{name}`) and `fixturePolicy` is recorded in `observed-sdk-provenance.json`, while meaningful observed query values remain intact even when they happen to equal `demo` or `fixture-item`.
- **Unsupported & incomplete cases (`6 / 159`)**: `componentstatuses-apply`, `componentstatuses-create`, `componentstatuses-delete`, `componentstatuses-deletecollection`, `componentstatuses-patch`, and `componentstatuses-update` are emitted with `status: unsupported`, `traceStatus: incomplete`, `unsupportedReason: unmatched_route_or_missing_example`, and have no actionable `condition`.
- **Handwritten sequence controls**: `handwrittenGetUpdate` and `handwrittenRetryGetUpdate` are recorded under `sequences` separately from the `159` generated candidates. Both saved Microcks controls observed `GET -> PUT` (`conflictObserved: false`, `retryObserved: false`); local conflict injection (`GET -> PUT -> GET -> PUT`) is verified separately by `invoke/sequence_test.go`.
- **Scope boundaries**: `153` verified records from single-fixture runs (`coverageScope: single_fixture_execution_not_exhaustive`) do not prove all branches of an SDK method, do not perform static application profiling, do not establish RBAC/permission equivalence, and do not alter extension schemas (general REST query/header requirements await Vardan's REST API extension).

## Consumer Capabilities & Compatibility

- `consume_sdk_mapping(mapping_doc, receiver_pkg, receiver_name, method_name, arg_count=..., sdk_package=...)`:
  - Validates `apiVersion` (`runtimeconditions.io/sdk-mapping/v1alpha1`), `kind` (`RuntimeConditionsSDKMapping`), and `sdk.package`.
  - Resolves strictly by full Go receiver package, receiver type, method name, and optional argument count (rejecting ambiguous matches and never resolving by method name alone).
  - Validates the `receiverSurface` producer chain back to a `root: true` constructor.
  - Rejects `unsupported` or `incomplete` rules (and rejects any such rule carrying a `condition`).
- Existing `verify_observation` and `build_sdk_mapping` in `evidence.py` remain intact for `test_runner.py` and `verify.py`.

## Reproduction

```bash
cd authorship/kubernetes-go-verification-runner
python prepare.py --check
python evidence.py
python -m unittest -v test_runner.py test_apiexamples.py test_optional_query.py test_observed_mapping.py
```
