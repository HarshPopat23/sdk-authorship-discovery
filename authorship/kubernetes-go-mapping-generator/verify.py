"""End-to-end verification: determinism, consumer static replay, schema validation, and ablation."""
import copy
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import yaml
from jsonschema import Draft202012Validator
import prepare

ROOT = Path(__file__).resolve().parent
DEMO_DIR = ROOT.parent / 'kubernetes-go-demo'
DEMO_INPUTS = DEMO_DIR / 'inputs'

EXPECTED_CONDITIONS = [
    ('list', '', 'v1', 'pods', 'namespaced'),
    ('get', '', 'v1', 'configmaps', 'namespaced'),
    ('list', '', 'v1', 'endpoints', 'namespaced'),
    ('get', '', 'v1', 'endpoints', 'namespaced'),
    ('list', '', 'v1', 'nodes', 'cluster'),
    ('get', '', 'v1', 'nodes', 'cluster'),
    ('list', '', 'v1', 'namespaces', 'cluster'),
    ('get', '', 'v1', 'namespaces', 'cluster'),
]


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def run_consumer(mapping_path: Path, out_dir: Path) -> tuple[dict, dict]:
    subprocess.run(
        [
            'go', 'run', '.',
            '-project', str(ROOT / 'fixture'),
            '-mapping', str(mapping_path),
            '-out', str(out_dir),
        ],
        cwd=DEMO_DIR,
        check=True,
    )
    profile = json.loads((out_dir / 'profile.json').read_text())
    trace = json.loads((out_dir / 'trace.json').read_text())
    return profile, trace


def main() -> None:
    openapi_path = prepare.prepare(check=True)
    extension = yaml.safe_load((DEMO_INPUTS / 'extension.yaml').read_text())
    core_schema = Draft202012Validator(yaml.safe_load((DEMO_INPUTS / 'core.schema.yaml').read_text()))
    ext_schema = Draft202012Validator(extension['spec']['schemas'][0]['schema'])

    with tempfile.TemporaryDirectory(prefix='rc-gen-verify-') as tmp:
        tmp_path = Path(tmp)
        out1 = tmp_path / 'run1'
        out2 = tmp_path / 'run2'
        subprocess.run(['go', 'run', '.', '--openapi', str(openapi_path), '--out', str(out1)], cwd=ROOT, check=True)
        subprocess.run(['go', 'run', '.', '--openapi', str(openapi_path), '--out', str(out2)], cwd=ROOT, check=True)

        artifacts = ('runtimeconditions.sdk-mapping.yaml', 'provenance.json', 'coverage.json')
        for name in artifacts:
            b1 = (out1 / name).read_bytes()
            b2 = (out2 / name).read_bytes()
            assert b1 == b2, f'non-deterministic output: {name}'
            reviewed = ROOT / 'results' / name
            assert reviewed.exists() and reviewed.read_bytes() == b1, f'differs from reviewed snapshot: {name}'

        mapping_path = out1 / 'runtimeconditions.sdk-mapping.yaml'
        mapping = yaml.safe_load(mapping_path.read_text())
        assert mapping['extension']['id'] == extension['metadata']['id']

        # Static replay through the unchanged merged Go consumer
        replay_dir = tmp_path / 'replay'
        profile, trace = run_consumer(mapping_path, replay_dir)
        assert trace['mappingSha256'] == sha256_bytes(mapping_path.read_bytes())
        assert trace['sdkVersion'] == 'v0.36.2'

        core_schema.validate(profile)
        assert len(profile['conditions']) == len(EXPECTED_CONDITIONS), (
            f"expected {len(EXPECTED_CONDITIONS)} conditions (negative fixture calls must emit 0), got {len(profile['conditions'])}"
        )

        observed = []
        for cond in profile['conditions']:
            ext_schema.validate(cond)
            op = cond['interface']['operations'][0]
            observed.append((op['verb'], op['apiGroup'], op['apiVersion'], op['resource'], op['scope']))
        assert observed == EXPECTED_CONDITIONS, f'observed={observed}'

        # Negative fixture values must never leak into the Profile
        dumped = json.dumps(profile)
        assert '"demo"' not in dumped and '"settings"' not in dumped

        # Ablation: remove endpoints-list rule -> only that condition disappears; restore -> it returns
        ablated = copy.deepcopy(mapping)
        ablated['rules'] = [r for r in ablated['rules'] if r['id'] != 'endpoints-list']
        ablated_path = tmp_path / 'ablated.yaml'
        ablated_path.write_text(yaml.safe_dump(ablated, sort_keys=False))
        ablated_profile, _ = run_consumer(ablated_path, tmp_path / 'ablated-out')
        ablated_ops = [
            (
                c['interface']['operations'][0]['verb'],
                c['interface']['operations'][0]['apiGroup'],
                c['interface']['operations'][0]['apiVersion'],
                c['interface']['operations'][0]['resource'],
                c['interface']['operations'][0]['scope'],
            )
            for c in ablated_profile['conditions']
        ]
        assert ablated_ops == [c for c in EXPECTED_CONDITIONS if not (c[0] == 'list' and c[3] == 'endpoints')]

        restored_path = tmp_path / 'restored.yaml'
        shutil.copyfile(mapping_path, restored_path)
        restored_profile, _ = run_consumer(restored_path, tmp_path / 'restored-out')
        assert restored_profile == profile

    print('MAPPING GENERATOR VERIFIED: deterministic artifacts; static consumer replay; core/extension schemas; ablation; negative controls')


if __name__ == '__main__':
    main()
