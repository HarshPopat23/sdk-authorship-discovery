"""Two-case experiment comparing generic common-integrations api/http Conditions with kubernetes.api Conditions."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import secrets
import subprocess
import tempfile
import urllib.request
import yaml
from jsonschema import Draft202012Validator, RefResolver

from evidence import ACTION_TO_VERB, Rejected, dump_yaml, match_openapi, verify_observation
from mockspec import build_mock_documents, classify_top_level_core_path
import prepare
import verify

ROOT = Path(__file__).resolve().parent
DEMO_INPUTS = ROOT.parent / 'kubernetes-go-demo' / 'inputs'

TARGET_CASE_IDS = ('pods-list', 'configmaps-create')

COMMON_EXT_ID = 'https://runtimeconditions.io/extensions/rc/common-integrations/v1alpha4/runtimeconditions.extension.yaml'
COMMON_EXT_SHA256 = 'da8ccc4e830251e6c1d0cfdfec2deb7dd816d18c0eb5be50220f687999860b2f'

K8S_EXT_ID = 'https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml'
K8S_EXT_SHA256 = 'a263b42b11a0f209d9c804e1bc98dbb3e23eb2701ba92adbea899b5b725e7e37'

CORE_SCHEMA_SHA256 = '89bcbf13c23d3d75190cc6d9b61e39fc4dc819b8940528815d569f1521387133'


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def load_pinned_schemas(check_only: bool = False) -> tuple[dict, dict, dict]:
    core_path = DEMO_INPUTS / 'core.schema.yaml'
    k8s_path = DEMO_INPUTS / 'extension.yaml'
    core_raw = core_path.read_bytes()
    k8s_raw = k8s_path.read_bytes()
    if sha256_bytes(core_raw) != CORE_SCHEMA_SHA256:
        raise RuntimeError('core.schema.yaml checksum mismatch')
    if sha256_bytes(k8s_raw) != K8S_EXT_SHA256:
        raise RuntimeError('kubernetes extension.yaml checksum mismatch')

    common_path = ROOT / '.cache' / 'common-integrations-v1alpha4.yaml'
    if not common_path.exists():
        if check_only:
            raise RuntimeError('missing cached common-integrations-v1alpha4.yaml')
        common_path.parent.mkdir(parents=True, exist_ok=True)
        req = urllib.request.Request(COMMON_EXT_ID, headers={'User-Agent': 'rc-experiment'})
        with urllib.request.urlopen(req, timeout=30) as resp:
            raw = resp.read()
        if sha256_bytes(raw) != COMMON_EXT_SHA256:
            raise RuntimeError('downloaded common-integrations v1alpha4 checksum mismatch')
        common_path.write_bytes(raw)

    common_raw = common_path.read_bytes()
    if sha256_bytes(common_raw) != COMMON_EXT_SHA256:
        raise RuntimeError('cached common-integrations v1alpha4 checksum mismatch')

    core_schema = yaml.safe_load(core_raw)
    k8s_ext = yaml.safe_load(k8s_raw)
    common_ext = yaml.safe_load(common_raw)
    if common_ext.get('metadata', {}).get('id') != COMMON_EXT_ID:
        raise RuntimeError('common-integrations extension id mismatch')
    if k8s_ext.get('metadata', {}).get('id') != K8S_EXT_ID:
        raise RuntimeError('kubernetes extension id mismatch')
    return core_schema, common_ext, k8s_ext


def _find_ext_schema(ext_doc: dict, kind: str, iface_type: str) -> dict:
    for entry in ext_doc.get('spec', {}).get('schemas', []):
        if entry.get('appliesToKind') == kind and entry.get('appliesToInterfaceType') == iface_type:
            return entry['schema']
    raise RuntimeError(f'missing schema for {kind}/{iface_type}')


def validate_profile(profile: dict, core_schema: dict, ext_doc: dict, expected_ext_id: str, expected_kind: str, expected_iface_type: str) -> None:
    if expected_ext_id not in (profile.get('extensions') or []):
        raise Rejected(f'profile missing expected extension {expected_ext_id}')
    resolver = RefResolver.from_schema(core_schema)
    Draft202012Validator(core_schema, resolver=resolver).validate(profile)
    cond_schema = _find_ext_schema(ext_doc, expected_kind, expected_iface_type)
    cond_validator = Draft202012Validator(cond_schema, resolver=RefResolver.from_schema(cond_schema))
    for cond in profile.get('conditions', []):
        if cond.get('kind') != expected_kind or (cond.get('interface') or {}).get('type') != expected_iface_type:
            raise Rejected(f'unexpected kind/interface.type on condition {cond.get("name")}')
        cond_validator.validate(cond)


def verify_semantic_correlation(profile: dict, observations: list[dict], document: dict, authoritative_uri: str) -> None:
    """Prove every generic Condition matches its live Microcks observation and authoritative OpenAPI."""
    obs_by_case = {o['case']: o for o in observations}
    for cond in profile.get('conditions', []):
        obs = obs_by_case.get(cond['name'])
        if not obs:
            raise Rejected(f'missing observation for condition {cond["name"]}')
        if not obs.get('requestMatched') or not obs.get('sdkSuccess') or not obs.get('responseVerified'):
            raise Rejected(f'unverified SDK observation on {cond["name"]}')
        iface = cond['interface']
        spec = iface.get('spec') or {}
        if spec.get('format') != 'openapi' or spec.get('uri') != authoritative_uri:
            raise Rejected('Condition spec.uri does not match authoritative OpenAPI URI')
        ops = iface.get('operations') or []
        if len(ops) != 1:
            raise Rejected('expected exactly one operation per experimental Condition')
        op = ops[0]
        if op['path'].startswith('/rest/') or '/demo' in op['path'] or '/fixture-item' in op['path']:
            raise Rejected(f'emitted path contains Microcks prefix or concrete fixture: {op["path"]}')
        if op['method'] != obs['request']['method'] or op['path'] != obs['pathTemplate']:
            raise Rejected('Condition method/path disagrees with Microcks observation')
        matched_tpl, matched_op = match_openapi(document, op['method'], obs['request']['path'])
        if matched_tpl != op['path'] or matched_op['operationId'] != obs['operationId']:
            raise Rejected('Condition does not resolve to the Microcks-confirmed OpenAPI operation')


def recover_k8s_semantics_from_openapi(document: dict, method: str, path_template: str) -> dict:
    """Kubernetes-specific helper showing what can be recovered solely from referenced OpenAPI."""
    item = (document.get('paths') or {}).get(path_template) or {}
    op = item.get(method.lower())
    if not op:
        raise Rejected(f'missing OpenAPI operation for {method} {path_template}')
    classified = classify_top_level_core_path(path_template, method)
    if not classified:
        raise Rejected(f'non-top-level core path {path_template}')
    scope, resource, verb = classified
    gvk = op.get('x-kubernetes-group-version-kind') or {}
    action = ACTION_TO_VERB.get(op.get('x-kubernetes-action', ''))
    return {
        'operationId': op['operationId'],
        'verb': action or verb,
        'apiGroup': gvk.get('group', ''),
        'apiVersion': gvk.get('version', ''),
        'resource': resource,
        'scope': scope,
    }


def emit_generic_profile(observations: list[dict], authoritative_uri: str, sdk_version: str) -> dict:
    conditions = []
    for obs in observations:
        conditions.append({
            'name': obs['case'],
            'kind': 'api',
            'interface': {
                'type': 'http',
                'spec': {
                    'format': 'openapi',
                    'uri': authoritative_uri,
                },
                'operations': [{
                    'method': obs['request']['method'],
                    'path': obs['pathTemplate'],
                }],
            },
        })
    return {
        'apiVersion': 'runtimeconditions.io/v1alpha1',
        'kind': 'RuntimeConditionsProfile',
        'metadata': {'name': 'client-go-common-integrations-experiment'},
        'workload': {
            'uri': 'github.com/runtimeconditions/sdk-authorship-discovery/experiment/common-integrations-sdk-api',
            'version': sdk_version,
        },
        'extensions': [COMMON_EXT_ID],
        'conditions': conditions,
    }


def emit_k8s_profile(observations: list[dict], sdk_version: str) -> dict:
    conditions = []
    for obs in observations:
        gvk = obs.get('groupVersionKind') or {}
        conditions.append({
            'name': obs['case'],
            'kind': 'kubernetes.api',
            'interface': {
                'type': 'api',
                'operations': [{
                    'verb': obs['kubernetesAction'],
                    'apiGroup': gvk.get('group', ''),
                    'apiVersion': gvk.get('version', 'v1'),
                    'resource': obs['resource'],
                    'scope': obs['scope'],
                }],
            },
        })
    return {
        'apiVersion': 'runtimeconditions.io/v1alpha1',
        'kind': 'RuntimeConditionsProfile',
        'metadata': {'name': 'client-go-kubernetes-baseline'},
        'workload': {
            'uri': 'github.com/runtimeconditions/sdk-authorship-discovery/experiment/common-integrations-sdk-api',
            'version': sdk_version,
        },
        'extensions': [K8S_EXT_ID],
        'conditions': conditions,
    }


def emit_generic_mapping(manifest: dict, chains_data: dict, observations: list[dict], authoritative_uri: str) -> dict:
    obs_by_case = {o['case']: o for o in observations}
    rules = []
    seen = set()
    chain_cases = (chains_data or {}).get('cases', {})
    for case in manifest['cases']:
        rid = case['ruleId']
        obs = obs_by_case[rid]
        steps = chain_cases[rid]['steps']
        parent_surface = None
        for idx, step in enumerate(steps[1:], start=1):
            surface = f"{step['funcName'].lower()}-client"
            if surface not in seen:
                seen.add(surface)
                recv_type = steps[idx - 1]['resultType'].lstrip('*')
                recv_pkg, _, recv_name = recv_type.rpartition('.')
                method_obj = {
                    'receiver': {'package': recv_pkg, 'name': recv_name},
                    'name': step['funcName'],
                    'argumentCount': len(step.get('args') or []),
                }
                if steps[idx - 1]['resultType'].startswith('*'):
                    method_obj['receiver']['pointer'] = True
                if idx == 1:
                    method_obj['root'] = True
                else:
                    method_obj['receiverSurface'] = parent_surface
                rules.append({'id': surface, 'match': {'method': method_obj}, 'produces': {'surface': surface}})
            parent_surface = surface
        rules.append({
            'id': rid,
            'match': {
                'method': {
                    'receiver': {'package': case['interfacePkg'], 'name': case['interface']},
                    'name': case['methodName'],
                    'receiverSurface': parent_surface,
                    'argumentCount': case.get('argumentCount', 0),
                }
            },
            'condition': {
                'writes': [
                    {'target': 'kind', 'value': 'api'},
                    {'target': 'interface.type', 'value': 'http'},
                    {'target': 'interface.spec.format', 'value': 'openapi'},
                    {'target': 'interface.spec.uri', 'value': authoritative_uri},
                    {'target': 'interface.operations[]', 'value': {'method': obs['request']['method'], 'path': obs['pathTemplate']}},
                ]
            },
        })
    return {
        'apiVersion': 'runtimeconditions.io/sdk-mapping/v1alpha1',
        'kind': 'RuntimeConditionsSDKMapping',
        'metadata': {'name': 'client-go.common-integrations-experiment', 'version': '0.1.0'},
        'sdk': {'ecosystem': 'go', 'package': manifest['sdkModule'], 'language': 'go'},
        'extension': {'id': COMMON_EXT_ID},
        'rules': rules,
    }


def run(host: str, out_dir: Path, timeout: int = 20) -> None:
    base = verify.validate_host(host)
    openapi_path = prepare.prepare(check=True)
    raw_openapi = openapi_path.read_bytes()
    document = json.loads(raw_openapi)
    core_schema, common_ext, k8s_ext = load_pinned_schemas(check_only=False)
    mock_docs, _ = build_mock_documents(raw_openapi)

    go = os.environ.get('GO', 'go')
    go_version = verify.validate_go_version(subprocess.check_output([go, 'version'], text=True))

    with tempfile.TemporaryDirectory(prefix='rc-common-exp-') as tmp:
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
        selected_cases = [c for c in manifest['cases'] if c['ruleId'] in TARGET_CASE_IDS]
        if [c['ruleId'] for c in selected_cases] != sorted(TARGET_CASE_IDS):
            raise RuntimeError(f'unexpected selected cases: {[c["ruleId"] for c in selected_cases]}')
        selected_manifest = {**manifest, 'cases': selected_cases}

        binary = tmp_path / ('invoke.exe' if os.name == 'nt' else 'invoke')
        subprocess.run([go, 'build', '-mod=readonly', '-o', str(binary), './invoke'], cwd=ROOT, check=True)

        verify.wait_for_microcks(base, timeout=timeout)
        microcks_version = verify.detect_microcks_version(base)
        verify.upload(base, 'examples.json', mock_docs['examples.json'])

        observations = []
        seen_traces = set()
        for case in selected_cases:
            rid = case['ruleId']
            inv = json.loads(subprocess.check_output([str(binary), '--host', base, '--service', 'rc-kubernetes-core', '--case', rid], text=True, timeout=20))
            if inv['traceId'] in seen_traces:
                raise RuntimeError('duplicate traceId')
            seen_traces.add(inv['traceId'])
            spans = verify.trace(base, inv['traceId'])
            obs = verify_observation(inv, spans, document, 'rc-kubernetes-core', candidate=None)
            if not inv.get('sdkSuccess') or not inv.get('responseVerified') or obs['request']['status'] != 200:
                raise RuntimeError(f'failed live invocation on {rid}: {inv}')
            obs['spans'] = verify.normalized_spans(spans)
            obs['recoveredK8s'] = recover_k8s_semantics_from_openapi(document, obs['request']['method'], obs['pathTemplate'])
            observations.append(obs)

        generic_profile = emit_generic_profile(observations, prepare.OPENAPI_URL, manifest['sdkVersion'])
        k8s_profile = emit_k8s_profile(observations, manifest['sdkVersion'])
        generic_mapping = emit_generic_mapping(selected_manifest, chains_data, observations, prepare.OPENAPI_URL)

        validate_profile(generic_profile, core_schema, common_ext, COMMON_EXT_ID, 'api', 'http')
        validate_profile(k8s_profile, core_schema, k8s_ext, K8S_EXT_ID, 'kubernetes.api', 'api')
        verify_semantic_correlation(generic_profile, observations, document, prepare.OPENAPI_URL)

        evidence = {
            'goVersion': go_version,
            'platform': {'os': platform.system().lower(), 'arch': platform.machine().lower()},
            'microcks': {'image': verify.IMAGE, 'version': microcks_version},
            'openapi': {'uri': prepare.OPENAPI_URL, 'sha256': prepare.OPENAPI_SHA256},
            'extensions': {
                'commonIntegrations': {'id': COMMON_EXT_ID, 'sha256': COMMON_EXT_SHA256},
                'kubernetesApi': {'id': K8S_EXT_ID, 'sha256': K8S_EXT_SHA256},
            },
            'selectedCases': [c['sdkMethod'] for c in selected_cases],
            'observations': observations,
            'platformRbacEquivalenceTested': False,
        }

        out_dir.mkdir(parents=True, exist_ok=True)
        outputs = {
            'generic-profile.yaml': (dump_yaml(generic_profile) + '\n').encode(),
            'kubernetes-profile.yaml': (dump_yaml(k8s_profile) + '\n').encode(),
            'generic-sdk-mapping.yaml': (dump_yaml(generic_mapping) + '\n').encode(),
            'evidence.json': (json.dumps(evidence, indent=2, sort_keys=True) + '\n').encode(),
        }
        for fname, content in outputs.items():
            tmp_f = out_dir / f'.{fname}.{secrets.token_hex(4)}.tmp'
            tmp_f.write_bytes(content)
            tmp_f.replace(out_dir / fname)

    print(f'COMMON-INTEGRATIONS EXPERIMENT VERIFIED: {len(observations)}/2 cases correlated and validated')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host', default=verify.DEFAULT_HOST)
    parser.add_argument('--out-dir', type=Path, default=ROOT / 'results' / 'common-integrations')
    parser.add_argument('--timeout', type=int, default=20)
    args = parser.parse_args()
    run(args.host, args.out_dir, args.timeout)
