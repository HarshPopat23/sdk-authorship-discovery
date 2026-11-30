"""Acquire and verify pinned Kubernetes v1.36.2 OpenAPI v3 core-v1 input."""
import argparse
import hashlib
import json
from pathlib import Path
import urllib.request

ROOT = Path(__file__).resolve().parent
CACHE = ROOT / '.cache'
GEN_RESULTS = ROOT.parent / 'kubernetes-go-mapping-generator' / 'results'

REVISION = '24e2b02af5543d7910c2bb074c7264df5a8f0467'
OPENAPI_URL = f'https://raw.githubusercontent.com/kubernetes/kubernetes/{REVISION}/api/openapi-spec/v3/api__v1_openapi.json'
OPENAPI_SHA256 = 'a3cbb14c08e7832e80776e717a5658a178dccb3562cc5c1238193634b6985ff8'


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def verify_generator_inputs() -> None:
    for name in ('runtimeconditions.sdk-mapping.yaml', 'provenance.json', 'coverage.json'):
        path = GEN_RESULTS / name
        if not path.exists():
            raise RuntimeError(f'missing generator artifact: {path}')
    prov = json.loads((GEN_RESULTS / 'provenance.json').read_text())
    if prov.get('openapiSha256') != OPENAPI_SHA256:
        raise RuntimeError('generator provenance openapiSha256 mismatch')


def prepare(check: bool = False) -> Path:
    verify_generator_inputs()
    CACHE.mkdir(exist_ok=True)
    target = CACHE / 'core-v1.json'
    if not target.exists():
        if check:
            raise RuntimeError('missing pinned OpenAPI input; run python prepare.py first')
        with urllib.request.urlopen(OPENAPI_URL, timeout=60) as response:
            raw = response.read()
        if sha256_bytes(raw) != OPENAPI_SHA256:
            raise RuntimeError('downloaded OpenAPI checksum mismatch')
        target.write_bytes(raw)
    raw = target.read_bytes()
    if sha256_bytes(raw) != OPENAPI_SHA256:
        raise RuntimeError('cached OpenAPI checksum mismatch')
    doc = json.loads(raw)
    if not str(doc.get('openapi', '')).startswith('3.'):
        raise RuntimeError('expected OpenAPI v3 document')
    return target


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    prepare(args.check)
    print('PINNED INPUTS VERIFIED')
