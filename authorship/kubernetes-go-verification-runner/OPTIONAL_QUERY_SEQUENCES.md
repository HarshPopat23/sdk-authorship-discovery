# Optional-query dispatch and multi-request trace verification

## Scope and acceptance

Verified on `fix/optional-query-sequence-traces`, based on `ceac52776857d71bfba3fbe5076b1150a782f3a5`.
The committed change introduced optional-query variants, safe boolean diagnostics, request-array ordering,
and a handwritten retry control. This verification adds the focused fixes and evidence below.
Extension schemas, mapping-format design, generated SDK discovery policy, permissions and profiler integration are unchanged.

Acceptance requires declared/schema-valid scalar fixtures; preserved query-absent examples; safe repeated-value
diagnostics; bounded polling of distinct request-bearing spans; per-request correlation to independently observed
method/path/query and authoritative OpenAPI; negative evidence rejected; client ordering and trace isolation;
exact baseline candidate-set equality; all prior successes preserved; every affected candidate measured; and six
unmatched ComponentStatus cases retained. Success totals are calculated from invocation evidence, not assumed.

## Root causes and fixes

The #20 baseline's 23 dispatch failures sent `force=false`, but only query-absent response examples existed.
`force=false` is an explicit experimental fixture policy, not an inferred workload requirement or OpenAPI default.
The generator adds a variant only when an operation declares the optional parameter, validates the typed value
against its schema, and serializes the wire value as a string (`'false'` for boolean false). The original
`generated-fixture` remains present. Empty policy disables optional variants. No SDK method name selects the policy.
Arrays, objects and null optional-query fixture values are rejected by this scalar serializer.

The first full verification selected all 23 optional fixtures and returned HTTP 200, but all 23 SDK calls failed
with `0-length response with status code: 200 and content type: application/vnd.kubernetes.protobuf`.
Shared Python response dictionaries had produced YAML aliases. Microcks 1.16.0 selected those alias-backed
secondary-artifact responses with `response.mediaType=none`. Giving each example its own response dictionary
emits explicit response mappings. The fresh full rerun then decoded and verified all 23 responses.
A regression test checks both response equality and absence of YAML alias events.
A compact reproducer is retained in `YAML_ALIAS_REPRO.md` instead of the duplicated failed full-run dump.

Trace polling is bounded, including its HTTP timeout, and counts distinct request-bearing spans in the requested
trace rather than dispatcher children. Summaries reject duplicate/missing IDs, cross-trace evidence, wrong service,
wrong operations and missing invocation events. Client requests are paired to observed server method, concrete path,
query keys and safe values, independently of the expected mock response. Repeated identical requests remain separate
occurrences; interchangeable server occurrences are paired by span ID without claiming server chronology.
`sequenceVerification.complete=false` now produces a full-stage validation failure after saving evidence.
Each of the three stage controls also validates actual HTTP, SDK, response-check, route and sequence outcomes.

Safe query diagnostics retain only lowercase `true`/`false` values for `force` and `watch`, at most eight values per key,
including repetitions. Other values and raw event bodies/queries are omitted; query-key diagnostics remain available.
Redacted/unsupported server query values prevent claiming exact request correlation. This is a bounded serial
experimental recorder, not a concurrent production tracer. Request array positions define client ordering;
server span-array order is never treated as chronological.

A deadline test also found that the handwritten RetryOnConflict control could report success when the first GET
was cancelled: the SDK retry helper can return nil on interruption without a prior conflict. The control now
requires a completed update and retains the context error when no update completed.
PyYAML, already imported by the implementation, is now declared in `requirements.txt`.

## Measured baseline comparison

Baseline: `results/microcks-apiexamples-improved/experiment-results.json` from the #20 tree.
SHA-256: `e7ccffc5dee583b2e1b41ced36da616fb0567205a32f8925b7c89372abaa02d8`.
The older `microcks-apiexamples/` report is historical and is not the 130-success baseline.

| Metric | #20 baseline | Verified full rerun |
|---|---:|---:|
| Candidate IDs / compiled candidates | 159 | 159, identical set |
| Invocations emitting requests | 159 | 159 |
| All observed requests matched | 153 | 153 |
| Invocations with response selection | 130 | 153 |
| SDK success | 130 | 153 |
| Response checks passed | 130 | 153 |
| Previously successful and still successful | ? | 130 |
| Newly successful | ? | 23 |
| Regressions | ? | 0 |
| Still unsuccessful | 29 | 6 |

All 18 previously successful ordinary PATCH candidates without query parameters still select `generated-fixture`
and pass SDK and response checks. Their IDs are recorded in `reconciliation.json`.
The six remaining HTTP-404/unmatched candidates are `componentstatuses-apply`, `componentstatuses-create`,
`componentstatuses-delete`, `componentstatuses-deletecollection`, `componentstatuses-patch` and `componentstatuses-update`.
They remain in the candidate set. No endpoints were fabricated or removed.
Matching all observed requests does not prove that a failed call exposed every possible later operation.

## All 23 optional-query outcomes

Every row independently verifies a declared optional boolean `force` parameter, schema-valid false, client and
server `force: ['false']`, and selected fixture `generated-optional-query-fixture`.
`reconciliation.json` records each operation ID, trace ID, schema and separate outcome fields.

| Candidate ID | Observed OpenAPI route | HTTP | SDK success | Response verified |
|---|---|---:|---|---|
| `configmaps-apply` | `PATCH /api/v1/namespaces/{namespace}/configmaps/{name}` | 200 | true | true |
| `endpoints-apply` | `PATCH /api/v1/namespaces/{namespace}/endpoints/{name}` | 200 | true | true |
| `events-apply` | `PATCH /api/v1/namespaces/{namespace}/events/{name}` | 200 | true | true |
| `limitranges-apply` | `PATCH /api/v1/namespaces/{namespace}/limitranges/{name}` | 200 | true | true |
| `namespaces-apply` | `PATCH /api/v1/namespaces/{name}` | 200 | true | true |
| `namespaces-applystatus` | `PATCH /api/v1/namespaces/{name}/status` | 200 | true | true |
| `nodes-apply` | `PATCH /api/v1/nodes/{name}` | 200 | true | true |
| `nodes-applystatus` | `PATCH /api/v1/nodes/{name}/status` | 200 | true | true |
| `persistentvolumeclaims-apply` | `PATCH /api/v1/namespaces/{namespace}/persistentvolumeclaims/{name}` | 200 | true | true |
| `persistentvolumeclaims-applystatus` | `PATCH /api/v1/namespaces/{namespace}/persistentvolumeclaims/{name}/status` | 200 | true | true |
| `persistentvolumes-apply` | `PATCH /api/v1/persistentvolumes/{name}` | 200 | true | true |
| `persistentvolumes-applystatus` | `PATCH /api/v1/persistentvolumes/{name}/status` | 200 | true | true |
| `pods-apply` | `PATCH /api/v1/namespaces/{namespace}/pods/{name}` | 200 | true | true |
| `pods-applystatus` | `PATCH /api/v1/namespaces/{namespace}/pods/{name}/status` | 200 | true | true |
| `podtemplates-apply` | `PATCH /api/v1/namespaces/{namespace}/podtemplates/{name}` | 200 | true | true |
| `replicationcontrollers-apply` | `PATCH /api/v1/namespaces/{namespace}/replicationcontrollers/{name}` | 200 | true | true |
| `replicationcontrollers-applystatus` | `PATCH /api/v1/namespaces/{namespace}/replicationcontrollers/{name}/status` | 200 | true | true |
| `resourcequotas-apply` | `PATCH /api/v1/namespaces/{namespace}/resourcequotas/{name}` | 200 | true | true |
| `resourcequotas-applystatus` | `PATCH /api/v1/namespaces/{namespace}/resourcequotas/{name}/status` | 200 | true | true |
| `secrets-apply` | `PATCH /api/v1/namespaces/{namespace}/secrets/{name}` | 200 | true | true |
| `serviceaccounts-apply` | `PATCH /api/v1/namespaces/{namespace}/serviceaccounts/{name}` | 200 | true | true |
| `services-apply` | `PATCH /api/v1/namespaces/{namespace}/services/{name}` | 200 | true | true |
| `services-applystatus` | `PATCH /api/v1/namespaces/{namespace}/services/{name}/status` | 200 | true | true |

## Live stage and sequence controls

Each stage used a distinct fresh container and checked successful `/api/services` readiness with zero services
before importing anything. All imported 248 operations. Each stage has its own `environment.json` and actual call evidence.

| Stage | Four single-request calls | Handwritten Get/Update |
|---|---|---|
| `no-examples` | HTTP 404, operation_not_found, SDK/check false | GET 404 only; PUT never issued |
| `examples-without-put` | HTTP 200, SDK/check true | GET 200, PUT 404; one matched request; SDK/check false |
| `examples-with-put` | HTTP 200, SDK/check true | GET 200, PUT 200; two matched requests; SDK/check true |
| `full` | 159 generated candidates reconciled above | Normal and retry-capable controls both GET 200, PUT 200; sequence complete |

The full-stage raw HTTP argument-mismatch control GETs `configmaps/other`: HTTP 400, route matched,
`no_response_found`, no response selected. It remains separate from generated SDK candidates.
The live RetryOnConflict control observed no conflict and did not retry. It is labelled handwritten orchestration,
not automatically discovered SDK internal chaining.

Controlled-local-server tests (not Microcks evidence) supply a real first PUT 409 followed by success, asserting
GET, PUT, GET, PUT and statuses 200, 409, 200, 200. The missing-PUT fixture returns GET 200, PUT 404 and fails SDK/checks.
Both fixtures repeat invocations with distinct trace IDs and isolated attempt counts. A stalled-server test proves
context-bounded termination. Python tests separately remove intermediate spans and reject incomplete sequences,
including equal-count wrong method/path/query, duplicate, cross-trace and wrong-service evidence.

## Environment and check status

Tested host: Windows/amd64, Go 1.26.5, Python 3.13.13, Docker Desktop context `desktop-linux`.
Image tag: `quay.io/microcks/microcks-uber:1.16.0`; resolved image/repository digest:
`sha256:0e487a792d542595fe718ec278d22ad9f5f954bb2d84446388d570ca4452b618`; container `linux/amd64`.
ARM execution has not been run.

The original `D:\go-build-cache` previously returned Access Denied and was preserved.
Verification uses a fresh temporary session-local GOCACHE; GOPROXY/GOSUMDB and persistent Go configuration are unchanged.
No dependencies needed installing in this session; existing jsonschema and PyYAML imports worked.
Three repository workflow tests pass with explicit Git Bash, avoiding the WSL stub.
Actionlint is unavailable and explicitly unrun.

Windows loopback publication on 18586 failed with a socket permission error. A loopback publication on 18587
produced empty effective Docker port bindings and host connection refusal despite the running application.
Startup logs were captured in the temporary directory. The documented Windows fallback `-p 18586:8080`
worked; HTTP calls still used `127.0.0.1`. Telemetry-export warnings remained enabled and did not prevent
required trace-endpoint evidence. No Docker permissions, tracing settings or global configuration were changed.
Only experiment-owned containers were replaced; unrelated containers and historical artifacts were preserved.

The first local deadline test and first full SDK decode checks failed for the defects described above; both were fixed
and their affected checks rerun. Final acceptance checks passed: 25 Python tests (including saved-evidence
mutation-negative controls), all three Go packages, `go vet ./...`, `go mod verify`, pinned preparation/check,
empty `gofmt -l .`, `git diff --check`, three repository workflow tests with explicit Git Bash,
all four stage-outcome checks, and exact-ID saved-evidence reconciliation. No live checks remain blocked.

The final live trace endpoint was independently reread for 162 distinct invocation/control traces and 164
request-bearing spans using the final orphan-span and redacted-query rules. Original SDK/HTTP outcomes were
retained; this recheck issued no additional SDK invocations. `traceReverification` records that distinction.

## Reproduction (PowerShell)

Run module checks from this directory; run workflow checks from the repository root.
Use a free port. The following loop stops only the disposable container it creates for that stage.
Do not reuse an imported container for another stage.

```powershell
$env:GOCACHE = Join-Path $env:TEMP ('rc-go-cache-' + [guid]::NewGuid().ToString('N'))
$env:GOTOOLCHAIN = 'local'
$env:GOWORK = 'off'
$env:GOFLAGS = '-mod=readonly -buildvcs=false'
$env:CGO_ENABLED = '0'
$env:GOPACKAGESDRIVER = 'off'
python prepare.py
python prepare.py --check
python -m unittest -v test_optional_query test_apiexamples test_runner
go test -count=1 ./...
go vet ./...
go mod verify
gofmt -l .
git diff --check

docker --context desktop-linux info
$image = 'quay.io/microcks/microcks-uber:1.16.0'
docker --context desktop-linux image inspect $image --format '{{.Id}} {{.Os}}/{{.Architecture}} {{json .RepoDigests}}'
$runId = [guid]::NewGuid().ToString('N')
$out = "results/optional-query-verification-$runId"
foreach ($stage in 'no-examples','examples-without-put','examples-with-put','full') {
    $name = "rc-optional-$runId-$stage"
    docker --context desktop-linux run -d --rm --name $name -p 18586:8080 `
        -e MAX_UPLOAD_FILE_SIZE=20MB -e SPRING_SERVLET_MULTIPART_MAX_REQUEST_SIZE=20MB $image
    if ($LASTEXITCODE -ne 0) { throw "Container start failed: $stage" }
    try {
        $ready = $false
        $deadline = (Get-Date).AddSeconds(120)
        while ((Get-Date) -lt $deadline) {
            try {
                $services = Invoke-RestMethod 'http://127.0.0.1:18586/api/services' -TimeoutSec 3 -ErrorAction Stop
                $ready = $true
                break
            } catch { Start-Sleep -Seconds 2 }
        }
        if (-not $ready) {
            docker --context desktop-linux logs $name
            throw 'Readiness failed; stage not run'
        }
        if (@($services).Count -ne 0) { throw 'Container is not clean' }
        python microcks_apiexamples_experiment.py --host http://127.0.0.1:18586 --stage $stage --out-dir "$out/$stage"
        if ($LASTEXITCODE -ne 0) { throw "Stage failed: $stage; inspect saved evidence" }
    } finally { docker --context desktop-linux stop $name }
}
python check_optional_query_results.py --results $out
if ($LASTEXITCODE -ne 0) { throw 'Saved-evidence acceptance failed' }
```

Run the repository workflow suite from the repository root with explicit Git Bash (the tracked tests are unchanged):

```powershell
Push-Location ../..
try {
    @'
import runpy
import subprocess
original = subprocess.run
def run(args, *a, **kw):
    if isinstance(args, list) and args and args[0] == 'bash':
        args = [r'C:\Program Files\Git\usr\bin\bash.exe'] + args[1:]
    return original(args, *a, **kw)
subprocess.run = run
runpy.run_path('tests/test_workflows.py', run_name='__main__')
'@ | python -
    if ($LASTEXITCODE -ne 0) { throw 'Workflow tests failed' }
} finally { Pop-Location }
```

Remaining limits: scalar optional-query fixtures only; boolean-only bounded query diagnostics; serial recorder;
interchangeable identical server occurrences do not establish server chronology; six unmatched ComponentStatus
methods; no live conflict injection; no ARM test; actionlint unrun. These results validate fixture dispatch and
observed HTTP sequences, not production traffic or automatic orchestration discovery.

## Review follow-up (not a new live run)

The redundant serialized `Sequence` field is removed. Client request array order
preserves repetitions and retry order. Both handwritten controls are isolated in
`invoke/handwritten_controls.go`; they remain executable experimental controls,
not automatically discovered methods or additions to generated coverage.

Operation totals now use each correlated request's method/path and its own response
selection subtree. Both runners reject drift between freshly generated Go source
and the checked-in source before building. Zero-request failures preserve the known
constructor/SDK category, otherwise remain unknown instead of assuming construction.

Saved final evidence has only had redundant ordinal fields removed; it is historical
live evidence, not a fresh run of this follow-up. Candidate results remain 153/159,
with all 130 prior successes retained. Full live stages must be rerun on the user's
Docker-enabled PC (or CI) before claiming this revision is live-verified.
