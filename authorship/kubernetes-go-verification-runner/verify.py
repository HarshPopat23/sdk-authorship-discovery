"""Automatically verify generated core-v1 client-go mappings against real Microcks."""
import argparse
import copy
import json
import os
from pathlib import Path
import platform
import re
import secrets
import subprocess
import tempfile
import time
import urllib.error
import urllib.request
from urllib.parse import urlsplit
from evidence import HTTP_METHODS, Rejected, build_sdk_mapping, dump_yaml, event_attributes, match_openapi, verify_observation
from mockspec import build_mock_documents
import prepare

ROOT = Path(__file__).resolve().parent
IMAGE = 'quay.io/microcks/microcks-uber:latest-native'
DEFAULT_HOST = 'http://127.0.0.1:8585'
FIXTURE_SERVICES = ('rc-kubernetes-core', 'rc-kubernetes-sparse', 'rc-kubernetes-malformed')


def validate_go_version(output: str) -> str:
    match = re.search(r'\b(go1\.26(?:\.\d+)?)\b', output)
    if not match:
        raise RuntimeError(f'unsupported Go version {output.strip()!r}; require Go 1.26.x')
    return match.group(1)


def validate_host(host: str) -> str:
    normalized = host.rstrip('/')
    parsed = urlsplit(normalized)
    if (
        parsed.scheme != 'http'
        or parsed.hostname != '127.0.0.1'
        or parsed.port is None
        or parsed.username is not None
        or parsed.password is not None
        or parsed.path
        or parsed.query
        or parsed.fragment
    ):
        raise ValueError(f'host must be http://127.0.0.1:<port>, got {host!r}')
    return normalized


def ensure_clean_services(services) -> None:
    if not isinstance(services, list):
        raise RuntimeError('unexpected /api/services response from Microcks')
    existing = sorted(
        s.get('name', '<unnamed>')
        for s in services
        if isinstance(s, dict) and s.get('name') in FIXTURE_SERVICES
    )
    if existing:
        raise RuntimeError(
            f'fixture services already exist on Microcks ({", ".join(existing)}); '
            'start a fresh disposable container'
        )
    if services:
        raise RuntimeError(
            'Microcks instance already has existing services; '
            'use a dedicated disposable container so unrelated services are untouched'
        )


def build_verified_invoker(go: str, generated: Path, binary: Path) -> None:
    checked_in = ROOT / 'invoke' / 'generated_cases.go'
    if generated.read_bytes().replace(b'\r\n', b'\n') != checked_in.read_bytes().replace(b'\r\n', b'\n'):
        raise RuntimeError('generated_cases.go drifted; regenerate before verification')
    subprocess.run([go, 'build', '-mod=readonly', '-o', str(binary), './invoke'], cwd=ROOT, check=True)


def request(base: str, path: str, data=None, headers=None, *, timeout=20):
    req = urllib.request.Request(base + path, data=data, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as response:
            return response.status, response.read()
    except urllib.error.HTTPError as error:
        return error.code, error.read()


def wait_for_microcks(base: str, timeout: int = 20) -> None:
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        try:
            status, raw = request(base, '/api/services')
            if status == 200:
                ensure_clean_services(json.loads(raw))
                return
            last_error = f'HTTP {status}'
        except urllib.error.URLError as error:
            last_error = str(error.reason)
        time.sleep(0.2)
    raise RuntimeError(f'Microcks not reachable at {base} ({last_error})')


def detect_microcks_version(base: str) -> str:
    for path in ('/api/features/config', '/actuator/info'):
        try:
            status, raw = request(base, path)
        except urllib.error.URLError:
            continue
        if status != 200:
            continue
        try:
            data = json.loads(raw)
        except json.JSONDecodeError:
            continue
        if isinstance(data, dict):
            version = data.get('version') or (data.get('build') or {}).get('version')
            if isinstance(version, str) and version:
                return version
    return 'unknown'


def upload(base: str, name: str, content: bytes) -> None:
    boundary = 'rc-' + secrets.token_hex(16)
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{name}"\r\nContent-Type: application/json\r\n\r\n').encode()
    body += content + f'\r\n--{boundary}--\r\n'.encode()
    status, _ = request(base, '/api/artifact/upload', body, {'Content-Type': f'multipart/form-data; boundary={boundary}'})
    assert status == 201, f'import failed: {name}, HTTP {status}'


def trace(base: str, trace_id: str):
    deadline = time.monotonic() + 5
    while time.monotonic() < deadline:
        status, raw = request(base, f'/api/traces/{trace_id}/spans')
        assert status in (200, 404), f'trace API HTTP {status}'
        if status == 200:
            spans = json.loads(raw)
            if any(any(e.get('name') == 'invocation_received' for e in s.get('events', [])) for s in spans):
                return spans
        time.sleep(0.05)
    raise AssertionError(f'missing completed invocation trace for {trace_id}')


def rejected(call) -> str:
    try:
        call()
    except Rejected as error:
        return str(error)
    raise AssertionError('unsupported evidence accepted')


def normalized_spans(spans):
    keep = {'service.name', 'service.version', 'operation.name', 'operation.method'}
    result = []
    for span in spans:
        invocations = [e for e in span.get('events', []) if e.get('name') == 'invocation_received']
        if not invocations:
            continue
        if len(invocations) != 1:
            raise Rejected('ambiguous invocation events')
        event = event_attributes(invocations[0]['attributes'])
        uri = urlsplit(event['uri.full'])
        result.append({
            'traceId': span['traceId'],
            'spanId': span['spanId'],
            'attributes': {k: v for k, v in span.get('attributes', {}).items() if k in keep},
            'invocation': {'method': event['http.method'], 'path': uri.path, 'hasQuery': bool(uri.query)},
            'events': [e['name'] for e in span.get('events', [])],
        })
    return result


def reconcile_coverage(candidate_ids: list[str], outcomes: list[dict]) -> dict:
    reported_ids = [o['ruleId'] for o in outcomes]
    if len(reported_ids) != len(set(reported_ids)):
        raise AssertionError('duplicate candidate outcomes')
    if set(candidate_ids) != set(reported_ids):
        missing = sorted(set(candidate_ids) - set(reported_ids))
        extra = sorted(set(reported_ids) - set(candidate_ids))
        raise AssertionError(f'coverage reconciliation failed: missing={missing}, extra={extra}')
    counts = {}
    for o in outcomes:
        counts[o['status']] = counts.get(o['status'], 0) + 1
    return {
        'candidateCount': len(candidate_ids),
        'reportedCount': len(reported_ids),
        'countsByStatus': dict(sorted(counts.items())),
        'outcomes': outcomes,
    }


def run(
    host: str,
    out_path: Path,
    coverage_out: Path,
    mapping_out: Path = ROOT / 'results' / 'runtimeconditions.sdk-mapping.yaml',
    timeout: int = 20,
) -> None:
    try:
        _run_inner(host, out_path, coverage_out, mapping_out, timeout)
    except Exception:
        for target in (out_path, coverage_out, mapping_out):
            if target.exists() and target.resolve().parent != (ROOT / 'results').resolve():
                target.unlink(missing_ok=True)
        raise


def _run_inner(host: str, out_path: Path, coverage_out: Path, mapping_out: Path, timeout: int = 20) -> None:
    base = validate_host(host)
    openapi_path = prepare.prepare(check=True)
    raw_openapi = openapi_path.read_bytes()
    document = json.loads(raw_openapi)
    mock_docs, enriched_routes = build_mock_documents(raw_openapi)

    go = os.environ.get('GO', 'go')
    go_version = validate_go_version(subprocess.check_output([go, 'version'], text=True))

    with tempfile.TemporaryDirectory(prefix='rc-runner-') as tmp:
        tmp_path = Path(tmp)
        gen_go = tmp_path / 'generated_cases.go'
        gen_manifest = tmp_path / 'cases.json'
        gen_chains = tmp_path / 'chains.json'
        subprocess.run(
            [go, 'run', '.', '--openapi', str(openapi_path), '--out-go', str(gen_go), '--out-manifest', str(gen_manifest), '--out-chains', str(gen_chains)],
            cwd=ROOT,
            check=True,
        )
        manifest = json.loads(gen_manifest.read_bytes())
        chains_data = json.loads(gen_chains.read_bytes())

        binary_name = 'invoke.exe' if os.name == 'nt' else 'invoke'
        binary = tmp_path / binary_name
        build_verified_invoker(go, gen_go, binary)

        wait_for_microcks(base, timeout=timeout)
        microcks_version = detect_microcks_version(base)

        for name in ('sparse.json', 'examples.json', 'malformed.json'):
            upload(base, name, mock_docs[name])
        status, raw = request(base, '/api/services')
        assert status == 200
        services = json.loads(raw)
        expected_ops = {m.upper() + ' ' + p for p, item in document['paths'].items() for m in item if m in HTTP_METHODS}
        assert len(services) == 3
        for svc in services:
            assert svc['version'] == 'v1.36.2'
            imported = [op['name'] for op in svc['operations']]
            assert len(imported) == len(expected_ops) and set(imported) == expected_ops

        observations = []
        matched_cases = []
        outcomes = []
        seen_traces = set()
        first_positive = None

        for candidate in manifest['cases']:
            rule_id = candidate['ruleId']
            expected_cand = candidate if candidate.get('condition') else None
            proc = subprocess.run(
                [str(binary), '--host', base, '--service', 'rc-kubernetes-core', '--case', rule_id],
                capture_output=True,
                text=True,
                timeout=20,
            )
            if proc.returncode != 0:
                if expected_cand is None:
                    outcomes.append({
                        'ruleId': rule_id,
                        'sdkMethod': candidate['sdkMethod'],
                        'routingVerified': False,
                        'sdkDecoded': False,
                        'responseVerified': False,
                        'status': 'local_invocation_error',
                    })
                    continue
                raise RuntimeError(f'invoke failed on {rule_id}: {proc.stderr.strip()}')
            invocation = json.loads(proc.stdout)
            assert invocation['traceId'] not in seen_traces
            seen_traces.add(invocation['traceId'])
            if expected_cand is None and not invocation.get('requests'):
                outcomes.append({
                    'ruleId': rule_id,
                    'sdkMethod': candidate['sdkMethod'],
                    'routingVerified': False,
                    'sdkDecoded': invocation['sdkSuccess'],
                    'responseVerified': invocation['responseVerified'],
                    'status': 'local_invocation_error',
                })
                continue
            req0 = (invocation.get('requests') or [{}])[0]
            prefix = '/rest/rc-kubernetes-core/v1.36.2'
            req_path = req0.get('path', '')
            if expected_cand is None and req0.get('status') != 200 and req_path.startswith(prefix + '/'):
                try:
                    match_openapi(document, req0['method'], req_path[len(prefix):])
                    status_label = 'unverified_mock_route'
                except Rejected:
                    status_label = 'no_openapi_operation'
                outcomes.append({
                    'ruleId': rule_id,
                    'sdkMethod': candidate['sdkMethod'],
                    'httpStatus': req0.get('status'),
                    'routingVerified': False,
                    'sdkDecoded': invocation['sdkSuccess'],
                    'responseVerified': invocation['responseVerified'],
                    'status': status_label,
                })
                continue

            spans = trace(base, invocation['traceId'])

            result = verify_observation(invocation, spans, document, 'rc-kubernetes-core', candidate=expected_cand)
            assert not invocation.get('constructionError'), f"unexpected constructionError on {rule_id}"
            assert result['request']['status'] == 200
            assert invocation['sdkSuccess'] and invocation['responseVerified']
            result['service'] = 'rc-kubernetes-core'
            result['spans'] = normalized_spans(spans)
            observations.append(result)
            matched_cases.append(candidate)
            outcomes.append({
                'ruleId': rule_id,
                'sdkMethod': candidate['sdkMethod'],
                'observedOperationId': result['operationId'],
                'httpStatus': result['request']['status'],
                'routingVerified': True,
                'sdkDecoded': invocation['sdkSuccess'],
                'responseVerified': invocation['responseVerified'],
                'status': 'routing_and_response_verified',
            })
            if first_positive is None:
                correlated_cand = copy.deepcopy(candidate)
                correlated_cand['operationId'] = result['operationId']
                correlated_cand['condition'] = {
                    'verb': result['kubernetesAction'],
                    'apiGroup': (result.get('groupVersionKind') or {}).get('group', ''),
                    'apiVersion': (result.get('groupVersionKind') or {}).get('version', 'v1'),
                    'resource': result['resource'],
                    'scope': result['scope'],
                }
                first_positive = (correlated_cand, invocation, spans)

        # Negative controls: malformed HTTP 200, sparse 404, missing trace, unmatched request, ambiguous span, wrong mapping
        rejected_controls = []
        for rule_id in ('pods-list', 'configmaps-get'):
            cand = next(c for c in manifest['cases'] if c['ruleId'] == rule_id)
            expected_cand = cand if cand.get('condition') else None
            inv = json.loads(subprocess.check_output([str(binary), '--host', base, '--service', 'rc-kubernetes-malformed', '--case', rule_id], text=True, timeout=20))
            spans = trace(base, inv['traceId'])
            res = verify_observation(inv, spans, document, 'rc-kubernetes-malformed', candidate=expected_cand)
            assert res['requestMatched'] and not inv['sdkSuccess'] and not inv['responseVerified']
            rejected_controls.append({'control': f'malformed-{rule_id}', 'requestMatched': True, 'sdkSuccess': False, 'httpStatus': res['request']['status']})

            inv_sparse = json.loads(subprocess.check_output([str(binary), '--host', base, '--service', 'rc-kubernetes-sparse', '--case', rule_id], text=True, timeout=20))
            spans_sparse = trace(base, inv_sparse['traceId'])
            reason = rejected(lambda: verify_observation(inv_sparse, spans_sparse, document, 'rc-kubernetes-sparse', candidate=expected_cand))
            assert inv_sparse['requests'][0]['status'] == 404
            rejected_controls.append({'control': f'sparse-{rule_id}', 'httpStatus': 404, 'reason': reason})

        missing = secrets.token_hex(16)
        assert request(base, f'/api/traces/{missing}/spans')[0] == 404
        rejected_controls.append({'control': 'missing-trace', 'httpStatus': 404, 'reason': rejected(lambda: verify_observation(first_positive[1], [], document, 'rc-kubernetes-core', candidate=first_positive[0]))})

        unknown = '/rest/rc-kubernetes-core/v1.36.2/api/v1/namespaces/demo/not-a-resource'
        tid = secrets.token_hex(16)
        st, _ = request(base, unknown, headers={'X-Trace-Id': tid, 'traceparent': f'00-{tid}-{secrets.token_hex(8)}-01'})
        assert st == 404
        sp = trace(base, tid)
        raw_inv = {'case': 'unmatched-control', 'sdkMethod': 'raw HTTP control', 'traceId': tid, 'requests': [{'method': 'GET', 'path': unknown, 'status': st, 'transportError': False, 'hasQuery': False}], 'sdkSuccess': False, 'responseVerified': False}
        rejected_controls.append({'control': 'unmatched-request', 'httpStatus': 404, 'reason': rejected(lambda: verify_observation(raw_inv, sp, document, 'rc-kubernetes-core'))})

        dup_spans = first_positive[2] + [s for s in first_positive[2] if 'operation.name' in s.get('attributes', {})]
        rejected_controls.append({'control': 'ambiguous-operation-span', 'reason': rejected(lambda: verify_observation(first_positive[1], dup_spans, document, 'rc-kubernetes-core', candidate=first_positive[0]))})

        # Non-circular wrong-mapping mutations against real live SDK evidence
        for label, field, bad_val in [
            ('wrong-operationId', ('operationId',), 'readCoreV1NamespacedConfigMap'),
            ('wrong-resource', ('condition', 'resource'), 'configmaps'),
            ('wrong-scope', ('condition', 'scope'), 'namespaced' if first_positive[0]['condition']['scope'] == 'cluster' else 'cluster'),
            ('wrong-verb', ('condition', 'verb'), 'get' if first_positive[0]['condition']['verb'] == 'list' else 'list'),
        ]:
            mutated = copy.deepcopy(first_positive[0])
            if len(field) == 1:
                mutated[field[0]] = bad_val
            else:
                mutated[field[0]][field[1]] = bad_val
            rejected_controls.append({
                'control': f'mutated-mapping-{label}',
                'reason': rejected(lambda m=mutated: verify_observation(first_positive[1], first_positive[2], document, 'rc-kubernetes-core', candidate=m)),
            })

        reconciled = reconcile_coverage([c['ruleId'] for c in manifest['cases']], outcomes)
        assert reconciled['countsByStatus'].get('routing_and_response_verified', 0) == len(observations)
        assert sum(reconciled['countsByStatus'].values()) == len(manifest['cases'])

        evidence_report = {
            'goVersion': go_version,
            'platform': {'os': platform.system().lower(), 'arch': platform.machine().lower()},
            'microcks': {'image': IMAGE, 'version': microcks_version},
            'sdkVersion': manifest['sdkVersion'],
            'openapi': {'url': prepare.OPENAPI_URL, 'sha256': prepare.OPENAPI_SHA256, 'enrichedRouteCount': len(enriched_routes)},
            'observations': observations,
            'rejectedControls': rejected_controls,
        }

        emitted_mapping = build_sdk_mapping({**manifest, 'cases': matched_cases}, chains_data, observations)
        mapping_yaml = dump_yaml(emitted_mapping) + '\n'
        mapping_out.parent.mkdir(parents=True, exist_ok=True)
        mapping_out.write_bytes(mapping_yaml.encode())

        for target, payload in ((out_path, evidence_report), (coverage_out, reconciled)):
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes((json.dumps(payload, indent=2, sort_keys=True) + '\n').encode())

    print(f'GENERATED RUNNER VERIFIED: {len(observations)}/{len(manifest["cases"])} candidates verified')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host', default=DEFAULT_HOST)
    parser.add_argument('--out', type=Path, default=ROOT / 'results' / 'evidence.json')
    parser.add_argument('--coverage-out', type=Path, default=ROOT / 'results' / 'coverage.json')
    parser.add_argument('--mapping-out', type=Path, default=ROOT / 'results' / 'runtimeconditions.sdk-mapping.yaml')
    parser.add_argument('--timeout', type=int, default=20)
    args = parser.parse_args()
    run(args.host, args.out, args.coverage_out, args.mapping_out, args.timeout)
