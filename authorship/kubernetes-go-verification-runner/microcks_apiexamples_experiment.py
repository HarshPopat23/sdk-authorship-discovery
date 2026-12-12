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


def is_request_span(span: dict[str, Any]) -> bool:
    return ('operation.name' in (span.get('attributes') or {}) or
            any(ev.get('name') == 'operation_not_found' for ev in span.get('events') or []))


def correlate_requests(requests: list[dict], summary: dict) -> dict:
    """Pair observed requests with independent server evidence, never with fixture expectations."""
    remaining = list(summary.get('correlatedOperations') or [])
    pairs = []
    errors = list(summary.get('validationErrors') or [])
    span_ids = [op.get('spanId') for op in remaining]
    if not all(span_ids) or len(set(span_ids)) != len(span_ids):
        errors.append('missing or duplicate request span IDs')
    if summary.get('requestSpanCount') != len(requests) or len(remaining) != len(requests):
        errors.append('request/span count mismatch')
    if any(op.get('queryValuesRedacted') for op in remaining):
        errors.append('unsupported/redacted query values cannot prove exact request correlation')
    for index, req in enumerate(requests):
        if req.get('transportError'):
            errors.append('client transport failure')
        matches = [op for op in remaining
                   if (op.get('requestMethod'), op.get('requestPath'), op.get('queryKeys', []), op.get('queryValues', {}))
                   == (req.get('method'), req.get('path'), req.get('queryKeys', []), req.get('queryValues', {}))]
        # Identical retries are interchangeable evidence occurrences, not inferred server chronology.
        signatures = {(op.get('openapiTemplate'), op.get('operationId'), op.get('method')) for op in matches}
        if not matches or len(signatures) != 1:
            errors.append(f'missing or ambiguous evidence for client request {index + 1}')
            continue
        op = sorted(matches, key=lambda item: item.get('spanId') or '')[0]
        remaining.remove(op)
        pairs.append(dict(op))
    if remaining:
        errors.append('unconsumed server request evidence')
    return {'complete': not errors, 'errors': errors, 'requests': pairs}


def verify_sequence(invocation: dict, summary: dict, expected_methods: list[str]) -> dict:
    requests = invocation.get('requests') or []
    methods = [r['method'] for r in requests]
    correlation = correlate_requests(requests, summary)
    complete = (bool(requests) and methods == expected_methods and invocation.get('sdkSuccess', False)
                and invocation.get('responseVerified', False) and correlation['complete']
                and all(op.get('openapiTemplate') for op in correlation['requests']))
    return {'requestMethods': methods, 'expectedMethods': expected_methods,
            'orderSource': 'client_transport', 'complete': complete,
            'traceOrder': 'not_inferred_from_server_span_array', 'correlation': correlation}


def poll_trace_spans(base: str, trace_id: str, min_expected_requests: int = 1, timeout: float = 5.0) -> list[dict[str, Any]]:
    """Poll for exactly the expected number of distinct request spans in this trace, within timeout."""
    deadline = time.monotonic() + timeout
    last_spans: list[dict[str, Any]] = []
    while time.monotonic() < deadline:
        try:
            status, raw = verify.request(base, f'/api/traces/{trace_id}/spans',
                                         timeout=min(1.0, max(0.001, deadline - time.monotonic())))
        except (urllib.error.URLError, TimeoutError, http.client.HTTPException, ConnectionError):
            time.sleep(min(0.2, max(0, deadline - time.monotonic())))
            continue
        if status == 200:
            spans = json.loads(raw)
            if (isinstance(spans, list) and spans
                    and all(sp.get('traceId') == trace_id and sp.get('spanId') for sp in spans)
                    and len({sp['spanId'] for sp in spans}) == len(spans)
                    and sum(1 for sp in spans if is_request_span(sp)) == min_expected_requests):
                return spans
            last_spans = spans if isinstance(spans, list) else []
        time.sleep(min(0.2, max(0, deadline - time.monotonic())))
    return last_spans


def summarize_trace(spans: list[dict[str, Any]], k8s_doc: dict[str, Any], service_prefix: str,
                    trace_id: str | None = None) -> dict[str, Any]:
    """Separate request-bearing spans from dispatcher child spans and correlate to OpenAPI."""
    request_spans: list[dict[str, Any]] = []
    dispatch_events: list[str] = []
    errors: list[str] = []
    ids = [sp.get('spanId') for sp in spans]
    if not all(ids) or len(set(ids)) != len(ids):
        errors.append('missing or duplicate span IDs')
    traces = {sp.get('traceId') for sp in spans}
    if spans and (None in traces or len(traces) != 1 or (trace_id and traces != {trace_id})):
        errors.append('missing or cross-trace evidence')
    for sp in spans:
        attrs = sp.get('attributes') or {}
        if 'operation.name' in attrs or any(ev.get('name') == 'operation_not_found' for ev in (sp.get('events') or [])):
            request_spans.append(sp)
        for ev in (sp.get('events') or []):
            name = ev.get('name')
            if isinstance(name, str):
                dispatch_events.append(name)

    correlated_ops: list[dict[str, Any]] = []
    accounted_span_ids: set[str] = set()
    for sp in request_spans:
        attrs = sp.get('attributes') or {}
        op_name = attrs.get('operation.name')
        entry: dict[str, Any] = {
            'spanId': sp.get('spanId'),
            'parentSpanId': sp.get('parentSpanId'),
            'matchedMicrocksOperation': op_name,
        }
        service, version = service_prefix.rsplit('/', 2)[-2:]
        if attrs.get('service.name') != service or attrs.get('service.version') != version:
            errors.append('wrong server service/version')
        received = [ev for ev in sp.get('events') or [] if ev.get('name') == 'invocation_received']
        try:
            if len(received) != 1:
                raise Rejected('expected one invocation_received event per request span')
            observed = event_attributes(received[0].get('attributes'))
            uri = urllib.parse.urlsplit(observed.get('uri.full', ''))
            if not uri.path.startswith(service_prefix + '/'):
                raise Rejected('unexpected server request service prefix')
            query = observed.get('query.string', 'empty')
            values = urllib.parse.parse_qs('' if query == 'empty' else query, keep_blank_values=True)
            entry.update(requestMethod=observed.get('http.method'), requestPath=uri.path,
                         queryKeys=sorted(values), queryValues={
                             key: [v for v in vals if v in ('true', 'false')]
                             for key, vals in values.items()
                             if key in ('force', 'watch') and len(vals) <= 8
                             and any(v in ('true', 'false') for v in vals)})
            entry['queryValuesRedacted'] = values != entry['queryValues']
        except (Rejected, ValueError, TypeError):
            errors.append('invalid server invocation evidence')
        if isinstance(op_name, str) and ' ' in op_name:
            method, path_part = op_name.split(' ', 1)
            rel_path = path_part[len(service_prefix):] if path_part.startswith(service_prefix) else path_part
            try:
                tmpl, op = match_openapi(k8s_doc, method, rel_path)
                entry['openapiTemplate'] = tmpl
                entry['operationId'] = op.get('operationId')
                entry['method'] = method
                expected_template, _ = match_openapi(k8s_doc, entry.get('requestMethod', ''),
                                                    entry.get('requestPath', '')[len(service_prefix):])
                if expected_template != tmpl or method != entry.get('requestMethod'):
                    raise Rejected('server operation disagrees with observed request/OpenAPI')
            except Rejected as exc:
                entry.pop('openapiTemplate', None)
                entry['openapiMatchError'] = str(exc)
                errors.append('server operation disagrees with observed request/OpenAPI')
        # Keep only dispatch names and known generated response names; never copy raw event bodies/queries.
        descendants = {sp.get('spanId')}
        while True:
            expanded = descendants | {child.get('spanId') for child in spans
                                      if child.get('parentSpanId') in descendants and not is_request_span(child)}
            if expanded == descendants:
                break
            descendants = expanded
        accounted_span_ids.update(descendants)
        events = [ev for child in spans if child.get('spanId') in descendants for ev in child.get('events') or []]
        entry['dispatchEvents'] = sorted({ev['name'] for ev in events if isinstance(ev.get('name'), str)})
        selected = []
        for ev in events:
            if ev.get('name') == 'response_selected':
                try:
                    data = event_attributes(ev.get('attributes'))
                    selected.extend(value for key, value in data.items()
                                    if key == 'response.name' and value in ('generated-fixture', 'generated-optional-query-fixture'))
                except Rejected:
                    pass
        entry['selectedFixtureNames'] = sorted(set(selected))
        correlated_ops.append(entry)

    if set(ids) - accounted_span_ids:
        errors.append('unrelated spans outside request/dispatcher trees')

    return {
        'totalSpans': len(spans),
        'requestSpanCount': len(request_spans),
        'ordering': 'server_return_order_not_assumed_chronological',
        'dispatchEvents': sorted(set(dispatch_events)),
        'correlatedOperations': correlated_ops,
        'validationErrors': errors,
    }


def filter_apiexamples_excluding_put(api_examples_bytes: bytes) -> bytes:
    doc = yaml.safe_load(api_examples_bytes.decode('utf-8'))
    ops = dict(doc.get('operations') or {})
    ops.pop(PUT_CONFIGMAP_OP, None)
    doc['operations'] = ops
    return dump_yaml(doc).encode('utf-8')


def operation_coverage(invocations: list[dict]) -> dict:
    operations = set()
    selected = set()
    paths = set()
    for invocation in invocations:
        for op in invocation.get('requestCorrelation', {}).get('requests', []):
            if not op.get('openapiTemplate') or not op.get('method'):
                continue
            key = (op['method'], op['openapiTemplate'])
            operations.add(key)
            paths.add(op['openapiTemplate'])
            if 'response_selected' in op.get('dispatchEvents', []):
                selected.add(key)
    return {'distinctOperationsExercised': len(operations),
            'distinctPathTemplatesExercised': len(paths),
            'distinctOperationsWithResponseSelected': len(selected)}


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
            'failureCategory': ('constructor_error' if error_category == 'constructor_error' else
                                'sdk_error_before_request' if error_category == 'sdk_error_before_request' else
                                'runner_error' if error_category == 'runner_error' else 'no_request_observed_unknown'),
            'errorCategory': error_category or 'sdk_error_before_request',
            'error': exec_error,
        }

    ts = trace_summary or {'requestSpanCount': 0, 'dispatchEvents': [], 'correlatedOperations': []}
    traced_count = int(ts.get('requestSpanCount', 0))
    correlation = correlate_requests(requests_list, ts)
    matched_ops = [c['openapiTemplate'] for c in correlation['requests'] if 'openapiTemplate' in c]
    matched_count = len(matched_ops)
    events = list(ts.get('dispatchEvents') or [])
    statuses = [r.get('status') for r in requests_list]

    if not correlation['complete']:
        match_cls = 'insufficient_trace_evidence'
    elif matched_count == req_count and req_count > 0:
        match_cls = 'all_observed_requests_matched'
    elif matched_count > 0:
        match_cls = 'partially_matched'
    else:
        match_cls = 'no_requests_matched'

    if not correlation['complete']:
        failure_cat = 'insufficient_trace_evidence'
        seq_comp = 'incomplete_or_coverage_may_be_incomplete'
    elif sdk_success and response_verified:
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
        'requestCorrelation': correlation,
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
        ts = summarize_trace(spans, k8s_doc, prefix, inv['traceId'])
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
        trace_summary = summarize_trace(spans, k8s_doc, prefix, inv['traceId'])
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
    hw_summary = summarize_trace(hw_spans, k8s_doc, prefix, hw_inv['traceId'])

    retry_proc = subprocess.run(
        [str(binary), '--host', host, '--service', service_name, '--version', service_version,
         '--case', 'handwritten-configmap-get-update-retry'],
        cwd=str(ROOT), capture_output=True, text=True, timeout=20, check=True)
    retry_inv = json.loads(retry_proc.stdout)
    assert retry_inv['traceId'] not in seen_traces
    seen_traces.add(retry_inv['traceId'])
    retry_spans = poll_trace_spans(host, retry_inv['traceId'], max(1, len(retry_inv['requests'])))
    retry_summary = summarize_trace(retry_spans, k8s_doc, prefix, retry_inv['traceId'])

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
    mm_summary = summarize_trace(mm_spans, k8s_doc, prefix, mismatch_trace)

    return {
        'generatedInvocations': invocations,
        'handwrittenRetryGetUpdate': {
            'origin': 'handwritten_orchestration_control',
            'invocation': retry_inv, 'traceSummary': retry_summary,
            'sequenceVerification': verify_sequence(retry_inv, retry_summary, ['GET', 'PUT'] * (1 + sum(r['status'] == 409 for r in retry_inv['requests']))),
            'conflictInjected': False,
            'conflictObserved': any(r['status'] == 409 for r in retry_inv['requests']),
        },
        'handwrittenGetUpdate': {
            'origin': 'handwritten_orchestration_control',
            'traceId': hw_inv['traceId'],
            'requests': hw_inv['requests'],
            'sdkSuccess': hw_inv['sdkSuccess'],
            'responseVerified': hw_inv['responseVerified'],
            'traceSummary': hw_summary,
            'sequenceVerification': verify_sequence(hw_inv, hw_summary, ['GET', 'PUT']),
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


def validate_stage_calls(stage: str, calls: list[dict]) -> list[str]:
    errors = []
    if [c['ruleId'] for c in calls] != list(STAGE_CASE_IDS):
        errors.append('stage candidate IDs differ')
    if len({c.get('traceId') for c in calls}) != len(calls):
        errors.append('stage trace IDs reused')
    for call in calls:
        handwritten = call['ruleId'] == 'handwritten-configmap-get-update'
        expected = [404] if stage == 'no-examples' else ([200, 404] if handwritten and stage == 'examples-without-put'
                                                       else [200, 200] if handwritten else [200])
        success = all(status == 200 for status in expected)
        correlation = call.get('requestCorrelation') or {}
        if (call['httpStatuses'] != expected or call['sdkSuccess'] != success
                or call['responseVerified'] != success or not correlation.get('complete')):
            errors.append(f"unexpected stage outcome: {call['ruleId']}")
        expected_matched = 0 if stage == 'no-examples' else (1 if handwritten and not success else len(expected))
        if call['matchedRequestCount'] != expected_matched:
            errors.append(f"unexpected route matching: {call['ruleId']}")
        methods = ['GET', 'PUT'] if handwritten and stage != 'no-examples' else ['POST'] if call['ruleId'] == 'pods-create' else ['GET']
        if [r['method'] for r in call['requests']] != methods:
            errors.append(f"unexpected request sequence: {call['ruleId']}")
        expected_event = 'operation_not_found' if stage == 'no-examples' or not success else 'response_selected'
        if expected_event not in call['dispatchOutcomes']:
            errors.append(f"missing expected dispatch outcome: {call['ruleId']}")
    return errors


def validate_full_controls(results: dict) -> list[str]:
    errors = []
    for key in ('handwrittenGetUpdate', 'handwrittenRetryGetUpdate'):
        if not results[key]['sequenceVerification']['complete']:
            errors.append(f'{key}: sequenceVerification.complete is false')
    control = results['argumentMismatchControl']
    summary = control['traceSummary']
    if (control['httpStatus'] != 400 or summary['requestSpanCount'] != 1
            or summary.get('validationErrors') or len(summary['correlatedOperations']) != 1
            or not summary['correlatedOperations'][0].get('openapiTemplate')
            or 'no_response_found' not in summary['dispatchEvents']
            or 'response_selected' in summary['dispatchEvents']):
        errors.append('argument mismatch control did not match route and reject response selection')
    return errors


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
        verify.build_verified_invoker(go_bin, gen_go, binary)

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
                'validationErrors': validate_stage_calls(args.stage, stage_calls),
            }
            atomic_write_text(args.out_dir / f'stage-{args.stage}.json', json.dumps(stage_out, indent=2, sort_keys=True) + '\n')
            if stage_out['validationErrors']:
                raise Rejected('; '.join(stage_out['validationErrors']))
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

    operation_counts = operation_coverage(invs)
    invocations_with_response_selected = sum(
        any('response_selected' in op.get('dispatchEvents', [])
            for op in inv.get('requestCorrelation', {}).get('requests', []))
        for inv in invs)
    summary = {
        'openapiSha256': before_sha,
        'importedServicesCount': len(services),
        'importedOperationsCount': imported_ops,
        'exampleCoverage': {
            'totalSourceOperations': example_report['totalSourceOperations'],
            'importedOperations': imported_ops,
            'operationsWithGeneratedExamples': example_report['generatedCount'],
            'successfullyImportedExampleRecords': 'not_independently_measurable_from_microcks_api',
            'distinctOperationsExercised': operation_counts['distinctOperationsExercised'],
            'distinctPathTemplatesExercised': operation_counts['distinctPathTemplatesExercised'],
            'distinctOperationsWithResponseSelected': operation_counts['distinctOperationsWithResponseSelected'],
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
        'controlValidationErrors': validate_full_controls(run_results),
    }
    atomic_write_text(args.out_dir / 'generated-apiexamples.yaml', api_examples_bytes.decode('utf-8'))
    atomic_write_text(args.out_dir / 'example-coverage.json', json.dumps(example_report, indent=2, sort_keys=True) + '\n')
    atomic_write_text(args.out_dir / 'experiment-results.json', json.dumps(summary, indent=2, sort_keys=True) + '\n')
    if summary['controlValidationErrors']:
        raise Rejected('; '.join(summary['controlValidationErrors']))
    print(
        f"MICROCKS APIEXAMPLES COMPLETE: sourceOps={example_report['totalSourceOperations']} | "
        f"generated={example_report['generatedCount']} | importedOps={imported_ops} | "
        f"sdkInvocations={len(run_results['generatedInvocations'])}"
    )
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
