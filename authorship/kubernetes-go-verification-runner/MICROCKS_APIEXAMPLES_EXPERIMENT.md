# Microcks Separate `APIExamples` & SDK Trace Correlation Experiment

**Branch**: `experiment/microcks-generated-api-examples` (from upstream `main` `1f21fa2`)  
**Reference**: [runtimeconditions/sdk-authorship-discovery#8](https://github.com/runtimeconditions/sdk-authorship-discovery/issues/8)  
**Tested Microcks Image & Platform**: `quay.io/microcks/microcks-uber:1.16.0` (`sha256:0e487a792d542595fe718ec278d22ad9f5f954bb2d84446388d570ca4452b618`, `linux/amd64` container on `windows/amd64` host; ARM and native Windows containers were not tested).  
**Settings**: `MAX_UPLOAD_FILE_SIZE=20MB`, `SPRING_SERVLET_MULTIPART_MAX_REQUEST_SIZE=20MB`, `X-Trace-Id` correlation.

## 1. Enriched OpenAPI (`mockspec.py`) vs. Separate `APIExamples` (`apiexamples.py`)

- **Enriched OpenAPI (`mockspec.py`)**: Rewrites a copy of the OpenAPI document to inject `examples` and rename `info.title`/`info.version` (`rc-kubernetes-core` / `v1.36.2`), then imports one combined artifact.
- **Separate `APIExamples` (`apiexamples.py`)**: Keeps the authoritative OpenAPI document **100% unmodified** (SHA-256 verified before and after), imports it as `mainArtifact=true` (`Kubernetes` / `unversioned`), and imports a separate `APIExamples` YAML (`apiVersion: mocks.microcks.io/v1alpha1`, `kind: APIExamples`, `metadata: {name: Kubernetes, version: unversioned}`) as `mainArtifact=false`.

## 2. Three-Stage Reproduction (`quay.io/microcks/microcks-uber:1.16.0`)

Controlled 5-call sequence (`pods-list`, `configmaps-list`, `configmaps-get`, `pods-create`, plus the labelled `handwritten-configmap-get-update` orchestration control using `namespace="demo"`, `name="fixture-item"`):
- **Stage A (`no-examples`)**: `248` imported ops; all `5` calls returned HTTP `404` (`operation_not_found`), `0` matched.
- **Stage B (`examples-without-put`)**: `4` single-request calls succeeded (`200`, `response_selected`, `sdkSuccess: true`). `handwritten-configmap-get-update` issued `2` requests `[200, 404]` (`partially_matched`: `GET` matched `readCoreV1NamespacedConfigMap`, `PUT` hit `operation_not_found`, `sdkSuccess: false`).
- **Stage C (`examples-with-put`)**: All `5` calls succeeded (`200`, `sdkSuccess: true`). `handwritten-configmap-get-update` (`traceId: 28ec8f8a9ae40a0f4580a59de4a1d618`) recorded `6` spans (`2` request-bearing spans: `GET` `readCoreV1NamespacedConfigMap` and `PUT` `replaceCoreV1NamespacedConfigMap`, plus `4` dispatcher child spans).
- **Argument-mismatch negative control (`GET .../configmaps/other`, `traceId: 9d1ef9a7773fc0ea9d18e0b77ccca998`)**: Route matched (`readCoreV1NamespacedConfigMap`), returned HTTP `400` with `no_response_found` (`3` spans: `1` request-bearing + `2` dispatcher child spans).

## 3. Reconciled Coverage Counts & Metric Definitions (`full` Stage on `1.16.0`)

- **A. OpenAPI & Example Coverage (`248` source operations)**:
  - `totalSourceOperations`: `248`
  - `importedOperations`: `248` (from Microcks `/api/services`)
  - `operationsWithGeneratedExamples`: `200` (schema-compatible payloads using `x-kubernetes-action`, `kind`, `scope`, and `resourceVersion: "1"`)
  - `unsupportedOperations`: `48` (all `48` are `missing_json_schema_or_media_type`: streaming/upgrade/non-JSON endpoints such as `attach`, `exec`, `portforward`, `proxy`, `log`)
  - `successfullyImportedExampleRecords`: `not_independently_measurable_from_microcks_api` (upload returned HTTP `201`, but `/api/services` only reports primary operations, not example record counts)
  - `distinctOperationsExercised`: `122` (distinct `(method, pathTemplate)` pairs matched during SDK calls)
  - `distinctPathTemplatesExercised`: `47` (distinct `pathTemplate`s matched during SDK calls)
  - `distinctOperationsWithResponseSelected`: `113` (distinct `(method, pathTemplate)` pairs where Microcks emitted `response_selected` during SDK calls)
  - `sdkInvocationsWithResponseSelected`: `115` (`112` `sdkSuccess` + `3` `matched_route_sdk_decode_or_check_failed`)
- **B. SDK Invocation Accounting (`159` compiled generated `client-go` candidates)**:
  - `totalCompiledCandidates`: `159`
  - `invocationsEmittingHttpRequests`: `129`
  - `failedLocallyBeforeRequest`: `30` (`no_request_observed_local_construction_error`, e.g. `Apply`, `CreateToken`)
  - **Route matching**: `124` `all_observed_requests_matched` (note: for failed invocations, matching observed requests does not prove no later requests were hidden), `5` `no_requests_matched`, `30` `no_request_observed`.
  - **SDK & response verification**: `112` `sdkSuccessCount`, `112` `responseVerifiedCount`.
  - **Failure categories (`47` non-succeeding)**: `30` `no_request_observed_local_construction_error`, `8` `example_argument_dispatch_mismatch`, `5` `unmatched_route_or_missing_example`, `3` `matched_route_sdk_decode_or_check_failed`, `1` `response_unavailable`.

## 4. Reproduction & Cleanup

```sh
python -m unittest -v test_apiexamples.py test_runner.py
go test -count=1 ./...

for st in no-examples examples-without-put examples-with-put full; do
  docker run -d --rm --name rc-microcks-1160 -p 127.0.0.1:18585:8080 \
    -e MAX_UPLOAD_FILE_SIZE=20MB -e SPRING_SERVLET_MULTIPART_MAX_REQUEST_SIZE=20MB \
    quay.io/microcks/microcks-uber:1.16.0
  python microcks_apiexamples_experiment.py --host http://127.0.0.1:18585 --stage "$st"
  docker stop rc-microcks-1160
done
```

Generated artifacts live in `results/microcks-apiexamples/` (`stage-*.json`, `generated-apiexamples.yaml`, `example-coverage.json`, `experiment-results.json`).
