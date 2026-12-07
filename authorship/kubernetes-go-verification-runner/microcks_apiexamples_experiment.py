"""Reproduce Yacine's Microcks ZIP findings and automate separate APIExamples + SDK trace correlation."""
from __future__ import annotations

import argparse
import http.client
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
from typing import Any
import urllib.error
import urllib.parse
import urllib.request
import zipfile

from apiexamples import atomic_write_text, generate_api_examples, sha256_bytes
from evidence import HTTP_METHODS, Rejected, dump_yaml, event_attributes, match_openapi
import prepare
import verify
import yaml

ROOT = Path(__file__).resolve().parent
DEFAULT_OUT_DIR = ROOT / 'results' / 'microcks-apiexamples'
STAGE_CASE_IDS = ('pods-list', 'configmaps-list', 'configmaps-get', 'pods-create', 'handwritten-configmap-get-update')
PUT_CONFIGMAP_OP = 'PUT /api/v1/namespaces/{namespace}/configmaps/{name}'


def upload_artifact(base: str, name: str, content: bytes, *, main_artifact: bool) -> tuple[int, bytes]:
    boundary = 'rc-apiex-' + sha256_bytes(content)[:16]
    ctype = 'application/json' if name.endswith('.json') else 'application/yaml'
    body = (
        f'--{boundary}\r\n'
        f'Content-Disposition: form-data; name="file"; filename="{name}"\r\n'
        f'Content-Type: {ctype}\r\n\r\n'
    ).encode('utf-8') + content + f'\r\n--{boundary}--\r\n'.encode('utf-8')
    qs = 'true' if main_artifact else 'false'
    return verify.request(
        base,
        f'/api/artifact/upload?mainArtifact={qs}',
        body,
        {'Content-Type': f'multipart/form-data; boundary={boundary}'},
    )


def poll_trace_spans(base: str, trace_id: str, min_expected_requests: int = 1, timeout: float = 5.0) -> list[dict[str, Any]]:
    """Bounded polling for Microcks trace spans until at least min_expected_requests arrive or timeout."""
    deadline = time.monotonic() + timeout
    last_spans: list[dict[str, Any]] = []
    while time.monotonic() < deadline:
        status, raw = verify.request(base, f'/api/traces/{trace_id}/spans')
        if status == 200:
            spans = json.loads(raw)
            if isinstance(spans, list) and len(spans) >= min_expected_requests:
                return spans
            last_spans = spans if isinstance(spans, list) else []
        time.sleep(0.2)
    return last_spans


def summarize_trace(spans: list[dict[str, Any]], k8s_doc: dict[str, Any], service_prefix: str) -> dict[str, Any]:
    """Separate request-bearing spans from dispatcher child spans and correlate to OpenAPI."""
    request_spans: list[dict[str, Any]] = []
    dispatch_events: list[str] = []
    for sp in spans:
        attrs = sp.get('attributes') or {}
        if 'operation.name' in attrs or any(ev.get('name') == 'operation_not_found' for ev in (sp.get('events') or [])):
            request_spans.append(sp)
        for ev in (sp.get('events') or []):
            name = ev.get('name')
            if isinstance(name, str):
                dispatch_events.append(name)

    correlated_ops: list[dict[str, Any]] = []
    for sp in request_spans:
        attrs = sp.get('attributes') or {}
        op_name = attrs.get('operation.name')
        entry: dict[str, Any] = {
            'spanId': sp.get('spanId'),
            'parentSpanId': sp.get('parentSpanId'),
            'matchedMicrocksOperation': op_name,
        }
        if isinstance(op_name, str) and ' ' in op_name:
            method, path_part = op_name.split(' ', 1)
            rel_path = path_part[len(service_prefix):] if path_part.startswith(service_prefix) else path_part
            try:
                tmpl, op = match_openapi(k8s_doc, method, rel_path)
                entry['openapiTemplate'] = tmpl
                entry['operationId'] = op.get('operationId')
            except Rejected as exc:
                entry['openapiMatchError'] = str(exc)
        correlated_ops.append(entry)

    return {
        'totalSpans': len(spans),
        'requestSpanCount': len(request_spans),
        'dispatchEvents': sorted(set(dispatch_events)),
        'correlatedOperations': correlated_ops,
    }


def filter_apiexamples_excluding_put(api_examples_bytes: bytes) -> bytes:
    doc = yaml.safe_load(api_examples_bytes.decode('utf-8'))
    ops = dict(doc.get('operations') or {})
    ops.pop(PUT_CONFIGMAP_OP, None)
    doc['operations'] = ops
    return dump_yaml(doc).encode('utf-8')


def classify_invocation(
    *,
    rule_id: str,
    sdk_method: str,
    requests_list: list[dict[str, Any]],
    sdk_success: bool,
    response_verified: bool,
    trace_summary: dict[str, Any] | None,
    exec_error: str | None = None,
    error_category: str | None = None,
) -> dict[str, Any]:
    req_count = len(requests_list)
    if req_count == 0:
        return {
            'ruleId': rule_id,
            'sdkMethod': sdk_method,
            'compiled': True,
            'executed': False,
            'requestCount': 0,
            'tracedRequestCount': 0,
            'matchedRequestCount': 0,
            'matchedOperations': [],
            'dispatchOutcomes': [],
            'httpStatuses': [],
            'sdkSuccess': False,
            'responseVerified': False,
            'sequenceCompleteness': 'no_request_sent_coverage_unknown',
            'invocationMatchClassification': 'no_request_observed',
            'failureCategory': 'no_request_observed_local_construction_error',
            'errorCategory': error_category or 'sdk_error_before_request',
            'error': exec_error,
        }

    ts = trace_summary or {'requestSpanCount': 0, 'dispatchEvents': [], 'correlatedOperations': []}
    traced_count = int(ts.get('requestSpanCount', 0))
    corr_ops = ts.get('correlatedOperations') or []
    matched_ops = [c['openapiTemplate'] for c in corr_ops if 'openapiTemplate' in c]
    matched_count = len(matched_ops)
    events = list(ts.get('dispatchEvents') or [])
    statuses = [r.get('status') for r in requests_list]

    if traced_count < req_count:
        match_cls = 'insufficient_trace_evidence'
    elif matched_count == req_count and req_count > 0:
        match_cls = 'all_observed_requests_matched'
    elif matched_count > 0:
        match_cls = 'partially_matched'
    else:
        match_cls = 'no_requests_matched'

    if sdk_success and response_verified:
        failure_cat = 'none_succeeded'
        seq_comp = 'complete'
    elif 'operation_not_found' in events or any(s == 404 for s in statuses):
        failure_cat = 'unmatched_route_or_missing_example'
        seq_comp = 'incomplete_or_coverage_may_be_incomplete'
    elif 'no_response_found' in events:
        failure_cat = 'example_argument_dispatch_mismatch'
        seq_comp = 'coverage_may_be_incomplete'
    elif 'no_response_available' in events:
        failure_cat = 'response_unavailable'
        seq_comp = 'coverage_may_be_incomplete'
    elif any(s == 200 for s in statuses):
        failure_cat = 'matched_route_sdk_decode_or_check_failed'
        seq_comp = 'coverage_may_be_incomplete'
    else:
        failure_cat = 'other_http_or_sdk_error'
        seq_comp = 'coverage_may_be_incomplete'

    return {
        'ruleId': rule_id,
        'sdkMethod': sdk_method,
        'compiled': True,
        'executed': True,
        'requestCount': req_count,
        'tracedRequestCount': traced_count,
        'matchedRequestCount': matched_count,
        'matchedOperations': matched_ops,
        'dispatchOutcomes': events,
        'httpStatuses': statuses,
        'sdkSuccess': sdk_success,
        'responseVerified': response_verified,
        'sequenceCompleteness': seq_comp,
        'invocationMatchClassification': match_cls,
        'failureCategory': failure_cat,
        'errorCategory': error_category or ('none' if sdk_success and response_verified else 'unknown'),
        'error': exec_error,
    }


def run_stage_calls(
    *,
    host: str,
    binary: Path,
    k8s_doc: dict[str, Any],
    service_name: str,
    service_version: str,
    case_ids: tuple[str, ...] = STAGE_CASE_IDS,
) -> list[dict[str, Any]]:
    prefix = f'/rest/{service_name}/{service_version}'
    out: list[dict[str, Any]] = []
    for cid in case_ids:
        proc = subprocess.run(
            [str(binary), '--host', host, '--service', service_name, '--version', service_version, '--case', cid],
            cwd=str(ROOT),
            capture_output=True,
            text=True,
            timeout=20,
            check=False,
        )
        if proc.returncode != 0:
            out.append(classify_invocation(
                rule_id=cid,
                sdk_method=cid,
                requests_list=[],
                sdk_success=False,
                response_verified=False,
                trace_summary=None,
                exec_error=proc.stderr.strip(),
            ))
            continue
        inv = json.loads(proc.stdout)
        spans = poll_trace_spans(host, inv['traceId'], min_expected_requests=max(1, len(inv.get('requests') or [])))
        ts = summarize_trace(spans, k8s_doc, prefix)
        rec = classify_invocation(
            rule_id=cid,
            sdk_method=inv['sdkMethod'],
            requests_list=inv.get('requests') or [],
            sdk_success=bool(inv.get('sdkSuccess')),
            response_verified=bool(inv.get('responseVerified')),
            trace_summary=ts,
        )
        rec['traceId'] = inv['traceId']
        rec['requests'] = inv.get('requests') or []
        rec['traceSummary'] = ts
        out.append(rec)
    return out


def run_generated_and_control_calls(
    *,
    host: str,
    binary: Path,
    k8s_doc: dict[str, Any],
    manifest: dict[str, Any],
    service_name: str,
    service_version: str,
) -> dict[str, Any]:
    """Run all supported generated SDK calls + handwritten Get->Update + argument-mismatch control."""
    prefix = f'/rest/{service_name}/{service_version}'
    seen_traces: set[str] = set()
    invocations: list[dict[str, Any]] = []

    for cand in manifest['cases']:
        rule_id = cand['ruleId']
        proc = subprocess.run(
            [str(binary), '--host', host, '--service', service_name, '--version', service_version, '--case', rule_id],
            cwd=str(ROOT),
            capture_output=True,
            text=True,
            timeout=20,
            check=False,
        )
        invocations.append(classify_invocation(
            rule_id=rule_id,
            sdk_method=cand['sdkMethod'],
            requests_list=[],
            sdk_success=False,
            response_verified=False,
            trace_summary=None,
            exec_error=proc.stderr.strip(),
        ) if proc.returncode != 0 else {})
        if proc.returncode != 0:
            continue
        invocations.pop()
        inv = json.loads(proc.stdout)
        assert inv['traceId'] not in seen_traces, f"duplicate traceId {inv['traceId']}"
        seen_traces.add(inv['traceId'])
        spans = poll_trace_spans(host, inv['traceId'], min_expected_requests=max(1, len(inv.get('requests') or [])))
        trace_summary = summarize_trace(spans, k8s_doc, prefix)
        rec = classify_invocation(
            rule_id=rule_id,
            sdk_method=inv['sdkMethod'],
            requests_list=inv.get('requests') or [],
            sdk_success=bool(inv.get('sdkSuccess')),
            response_verified=bool(inv.get('responseVerified')),
            trace_summary=trace_summary,
            exec_error=inv.get('error'),
            error_category=inv.get('errorCategory'),
        )
        rec['origin'] = 'generated_sdk'
        rec['traceId'] = inv['traceId']
        rec['requests'] = inv.get('requests') or []
        rec['traceSummary'] = trace_summary
        invocations.append(rec)

    # Labelled handwritten Get->Update ConfigMap orchestration control.
    hw_proc = subprocess.run(
        [str(binary), '--host', host, '--service', service_name, '--version', service_version, '--case', 'handwritten-configmap-get-update'],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        timeout=20,
        check=True,
    )
    hw_inv = json.loads(hw_proc.stdout)
    assert hw_inv['traceId'] not in seen_traces
    seen_traces.add(hw_inv['traceId'])
    hw_spans = poll_trace_spans(host, hw_inv['traceId'], min_expected_requests=len(hw_inv['requests']))
    hw_summary = summarize_trace(hw_spans, k8s_doc, prefix)

    # Argument-mismatch control: GET .../configmaps/other (route matches, no_response_found -> 400).
    mismatch_trace = verify.secrets.token_hex(16)
    req = urllib.request.Request(
        f'{host}{prefix}/api/v1/namespaces/demo/configmaps/other',
        headers={'X-Trace-Id': mismatch_trace},
        method='GET',
    )
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            mm_status = resp.status
    except urllib.error.HTTPError as exc:
        mm_status = exc.code
    mm_spans = poll_trace_spans(host, mismatch_trace, min_expected_requests=1)
    mm_summary = summarize_trace(mm_spans, k8s_doc, prefix)

    return {
        'generatedInvocations': invocations,
        'handwrittenGetUpdate': {
            'origin': 'handwritten_orchestration_control',
            'traceId': hw_inv['traceId'],
            'requests': hw_inv['requests'],
            'sdkSuccess': hw_inv['sdkSuccess'],
            'responseVerified': hw_inv['responseVerified'],
            'traceSummary': hw_summary,
        },
        'argumentMismatchControl': {
            'origin': 'raw_http_control',
            'path': '/api/v1/namespaces/demo/configmaps/other',
            'traceId': mismatch_trace,
            'httpStatus': mm_status,
            'traceSummary': mm_summary,
        },
    }


def wait_for_microcks_bounded(base: str, timeout: float = 90.0) -> None:
    deadline = time.monotonic() + timeout
    last_error: str | None = None
    while time.monotonic() < deadline:
        try:
            status, raw = verify.request(base, '/api/services')
            if status == 200:
                verify.ensure_clean_services(json.loads(raw))
                return
            last_error = f'HTTP {status}'
        except (urllib.error.URLError, http.client.HTTPException, ConnectionError) as exc:
            last_error = str(exc)
        time.sleep(0.5)
    raise RuntimeError(f'Microcks not reachable at {base} within {timeout}s ({last_error})')


def main() -> int:
    parser = argparse.ArgumentParser(description='Run Microcks APIExamples SDK discovery experiment.')
    parser.add_argument('--host', required=True, help='Isolated Microcks URL (e.g. http://127.0.0.1:18585)')
    parser.add_argument('--stage', choices=('no-examples', 'examples-without-put', 'examples-with-put', 'full'), default='full')
    parser.add_argument('--out-dir', type=Path, default=DEFAULT_OUT_DIR)
    args = parser.parse_args()

    base = verify.validate_host(args.host)
    wait_for_microcks_bounded(base, timeout=90.0)
    openapi_path = prepare.prepare(check=True)
    raw_openapi = openapi_path.read_bytes()
    before_sha = sha256_bytes(raw_openapi)
    k8s_doc = json.loads(raw_openapi)

    api_examples_bytes, example_report = generate_api_examples(raw_openapi)
    assert sha256_bytes(raw_openapi) == before_sha

    st_primary, _ = upload_artifact(base, 'api__v1_openapi.json', raw_openapi, main_artifact=True)
    assert st_primary == 201, f'primary OpenAPI upload failed: HTTP {st_primary}'

    if args.stage == 'examples-without-put':
        stage_examples = filter_apiexamples_excluding_put(api_examples_bytes)
        st_ex, _ = upload_artifact(base, 'generated-apiexamples-no-put.yaml', stage_examples, main_artifact=False)
        assert st_ex == 201, f'APIExamples (no PUT) upload failed: HTTP {st_ex}'
    elif args.stage in ('examples-with-put', 'full'):
        st_ex, _ = upload_artifact(base, 'generated-apiexamples.yaml', api_examples_bytes, main_artifact=False)
        assert st_ex == 201, f'APIExamples upload failed: HTTP {st_ex}'

    _, raw_svcs = verify.request(base, '/api/services')
    services = json.loads(raw_svcs)
    imported_ops = len(services[0]['operations']) if services else 0

    with tempfile.TemporaryDirectory(prefix='rc-apiex-runner-') as tmp:
        tmp_path = Path(tmp)
        gen_go = tmp_path / 'generated_cases.go'
        gen_manifest = tmp_path / 'cases.json'
        gen_chains = tmp_path / 'chains.json'
        go_bin = os.environ.get('GO', 'go')
        subprocess.run(
            [go_bin, 'run', '.', '--openapi', str(openapi_path), '--out-go', str(gen_go), '--out-manifest', str(gen_manifest), '--out-chains', str(gen_chains)],
            cwd=ROOT,
            check=True,
        )
        manifest = json.loads(gen_manifest.read_bytes())
        binary_name = 'invoke.exe' if os.name == 'nt' else 'invoke'
        binary = tmp_path / binary_name
        subprocess.run([go_bin, 'build', '-mod=readonly', '-o', str(binary), './invoke'], cwd=ROOT, check=True)

        if args.stage != 'full':
            stage_calls = run_stage_calls(
                host=base,
                binary=binary,
                k8s_doc=k8s_doc,
                service_name=example_report['serviceName'],
                service_version=example_report['serviceVersion'],
            )
            stage_out = {
                'stage': args.stage,
                'importedServicesCount': len(services),
                'importedOperationsCount': imported_ops,
                'calls': stage_calls,
            }
            atomic_write_text(args.out_dir / f'stage-{args.stage}.json', json.dumps(stage_out, indent=2, sort_keys=True) + '\n')
            print(f"STAGE {args.stage} COMPLETE: importedOps={imported_ops} | calls={len(stage_calls)}")
            return 0

        run_results = run_generated_and_control_calls(
            host=base,
            binary=binary,
            k8s_doc=k8s_doc,
            manifest=manifest,
            service_name=example_report['serviceName'],
            service_version=example_report['serviceVersion'],
        )

    assert sha256_bytes(openapi_path.read_bytes()) == before_sha
    invs = run_results['generatedInvocations']
    from collections import Counter

    # Set reconciliation on source OpenAPI operations and SDK candidates.
    source_op_keys = {f"{r['method']} {r['pathTemplate']}" for r in example_report['operations']}
    if len(source_op_keys) != example_report['totalSourceOperations']:
        raise RuntimeError('duplicate source OpenAPI operation keys in example_report')
    if [i['ruleId'] for i in invs] != [c['ruleId'] for c in manifest['cases']]:
        raise RuntimeError('SDK invocation list does not reconcile 1:1 with manifest cases')

    distinct_path_templates = sorted({op for i in invs for op in i.get('matchedOperations', [])})
    distinct_ops_exercised = sorted({
        f"{i['requests'][0]['method']} {op}"
        for i in invs
        if i.get('requests')
        for op in i.get('matchedOperations', [])
    })
    distinct_ops_response_selected = sorted({
        f"{c['requests'][0]['method']} {op}"
        for c in invs
        if 'response_selected' in c.get('dispatchOutcomes', []) and c.get('requests')
        for op in c.get('matchedOperations', [])
    })
    invocations_with_response_selected = sum(
        1 for c in invs if 'response_selected' in c.get('dispatchOutcomes', [])
    )
    summary = {
        'openapiSha256': before_sha,
        'importedServicesCount': len(services),
        'importedOperationsCount': imported_ops,
        'exampleCoverage': {
            'totalSourceOperations': example_report['totalSourceOperations'],
            'importedOperations': imported_ops,
            'operationsWithGeneratedExamples': example_report['generatedCount'],
            'successfullyImportedExampleRecords': 'not_independently_measurable_from_microcks_api',
            'distinctOperationsExercised': len(distinct_ops_exercised),
            'distinctPathTemplatesExercised': len(distinct_path_templates),
            'distinctOperationsWithResponseSelected': len(distinct_ops_response_selected),
            'sdkInvocationsWithResponseSelected': invocations_with_response_selected,
            'unsupportedOperations': example_report['unsupportedCount'],
        },
        'invocationReconciliation': {
            'totalCompiledCandidates': len(invs),
            'invocationsEmittingHttpRequests': sum(1 for i in invs if i['requestCount'] > 0),
            'failedLocallyBeforeRequest': sum(1 for i in invs if i['requestCount'] == 0),
            'sdkSuccessCount': sum(1 for i in invs if i['sdkSuccess']),
            'responseVerifiedCount': sum(1 for i in invs if i['responseVerified']),
            'byMatchClassification': dict(Counter(i['invocationMatchClassification'] for i in invs)),
            'byFailureCategory': dict(Counter(i['failureCategory'] for i in invs)),
        },
        'runResults': run_results,
    }
    atomic_write_text(args.out_dir / 'generated-apiexamples.yaml', api_examples_bytes.decode('utf-8'))
    atomic_write_text(args.out_dir / 'example-coverage.json', json.dumps(example_report, indent=2, sort_keys=True) + '\n')
    atomic_write_text(args.out_dir / 'experiment-results.json', json.dumps(summary, indent=2, sort_keys=True) + '\n')
    print(
        f"MICROCKS APIEXAMPLES COMPLETE: sourceOps={example_report['totalSourceOperations']} | "
        f"generated={example_report['generatedCount']} | importedOps={imported_ops} | "
        f"sdkInvocations={len(run_results['generatedInvocations'])}"
    )
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
