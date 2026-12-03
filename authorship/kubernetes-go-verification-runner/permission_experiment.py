"""Two-operation Pod List vs Pod Watch permission-derivation experiment."""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import subprocess
import sys
from typing import Any

from coverage_study import atomic_write_text
from evidence import dump_yaml, match_openapi
from experiment_common_integrations import (
    COMMON_EXT_ID,
    K8S_EXT_ID,
    emit_generic_profile,
    emit_k8s_profile,
    load_pinned_schemas,
    validate_profile,
)
from permission_consumer import derive_permissions
import prepare

ROOT = Path(__file__).resolve().parent
DEFAULT_OUT_DIR = ROOT / 'results' / 'pod-list-watch-permissions'


def run_consumer_isolated(condition: dict[str, Any], openapi_path: Path) -> dict[str, Any]:
    """Run derive_permissions in an isolated subprocess with ONLY (condition, openapi_document)."""
    payload = {
        'condition': condition,
        'openapiPath': str(openapi_path),
    }
    script = (
        'import json, sys; '
        'from pathlib import Path; '
        'from permission_consumer import derive_permissions; '
        'inp = json.load(sys.stdin); '
        'doc = json.loads(Path(inp["openapiPath"]).read_text(encoding="utf-8")); '
        'print(json.dumps(derive_permissions(inp["condition"], doc), sort_keys=True))'
    )
    proc = subprocess.run(
        [sys.executable, '-c', script],
        cwd=str(ROOT),
        input=json.dumps(payload),
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(proc.stdout)


def run_experiment(namespace: str = 'perm-demo', out_dir: Path = DEFAULT_OUT_DIR) -> dict[str, Any]:
    core_schema, common_ext, k8s_ext = load_pinned_schemas()
    openapi_path = prepare.prepare(check=True)
    k8s_doc = json.loads(openapi_path.read_text(encoding='utf-8'))

    # 1. Capture real client-go Pod List & Pod Watch requests against controlled local server.
    proc = subprocess.run(
        ['go', 'run', './podcapture', '-namespace', namespace],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        check=True,
    )
    captures = json.loads(proc.stdout)
    assert len(captures) == 2

    # 2. Match both against the authoritative pinned OpenAPI spec (path only; query omitted from pathTemplate).
    synthetic_observations: list[dict[str, Any]] = []
    for cap in captures:
        template, op = match_openapi(k8s_doc, cap['method'], cap['path'])
        gvk = op.get('x-kubernetes-group-version-kind') or {}
        verb = 'watch' if cap['operation'] == 'Pod.Watch' else 'list'
        synthetic_observations.append({
            'case': 'pods-list' if cap['operation'] == 'Pod.List' else 'pods-watch',
            'sdkMethod': f'k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.{cap["operation"].split(".")[1]}',
            'request': {'method': cap['method'], 'path': cap['path'], 'status': cap['status']},
            'pathTemplate': template,
            'operationId': op['operationId'],
            'kubernetesAction': verb,
            'groupVersionKind': gvk,
            'resource': 'pods',
            'scope': 'namespaced',
        })

    generic_profile = emit_generic_profile(synthetic_observations, prepare.OPENAPI_URL, 'v0.36.2')
    k8s_profile = emit_k8s_profile(synthetic_observations, 'v0.36.2')
    validate_profile(generic_profile, core_schema, common_ext, COMMON_EXT_ID, 'api', 'http')
    validate_profile(k8s_profile, core_schema, k8s_ext, K8S_EXT_ID, 'kubernetes.api', 'api')

    list_cond, watch_cond = generic_profile['conditions']
    identical_generic_interface = list_cond['interface'] == watch_cond['interface']

    # 3. Run isolated permission consumer using ONLY (condition, openapi_document).
    list_derived = run_consumer_isolated(list_cond, openapi_path)
    watch_derived = run_consumer_isolated(watch_cond, openapi_path)

    report = {
        'scope': 'namespaced Pod List and Pod Watch only',
        'namespaceUsedInCapture': namespace,
        'captures': captures,
        'genericInterfaceComparison': {
            'identicalInterfaceContent': identical_generic_interface,
            'listInterface': list_cond['interface'],
            'watchInterface': watch_cond['interface'],
        },
        'consumerResults': {
            'listConditionDerived': list_derived,
            'watchConditionDerived': watch_derived,
            'identicalConsumerResult': list_derived == watch_derived,
        },
    }

    atomic_write_text(out_dir / 'captures.json', json.dumps(captures, indent=2, sort_keys=True) + '\n')
    atomic_write_text(out_dir / 'generic-profile.yaml', dump_yaml(generic_profile))
    atomic_write_text(out_dir / 'kubernetes-baseline-profile.yaml', dump_yaml(k8s_profile))
    atomic_write_text(out_dir / 'consumer-results.json', json.dumps(report['consumerResults'], indent=2, sort_keys=True) + '\n')
    atomic_write_text(out_dir / 'experiment-summary.json', json.dumps(report, indent=2, sort_keys=True) + '\n')
    return report


def main() -> int:
    parser = argparse.ArgumentParser(description='Run Pod List vs Watch permission-derivation experiment.')
    parser.add_argument('--namespace', default='perm-demo')
    parser.add_argument('--out-dir', type=Path, default=DEFAULT_OUT_DIR)
    args = parser.parse_args()
    report = run_experiment(namespace=args.namespace, out_dir=args.out_dir)
    c_res = report['consumerResults']
    print(
        f"PERMISSION EXPERIMENT COMPLETE: identicalGenericInterface={report['genericInterfaceComparison']['identicalInterfaceContent']} | "
        f"listStatus={c_res['listConditionDerived']['status']} | watchStatus={c_res['watchConditionDerived']['status']}"
    )
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
