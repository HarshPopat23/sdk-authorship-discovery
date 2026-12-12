"""Generate Microcks APIExamples secondary artifacts from authoritative OpenAPI 3.0."""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import tempfile
import yaml
from typing import Any

from evidence import HTTP_METHODS, Rejected
from mockspec import FIXTURE_NAMESPACE, FIXTURE_OBJECT_NAME, build_example_from_schema, validate_against_openapi_schema

SUPPORTED_SUCCESS_STATUSES = ('200', '201', '202', '204')


def atomic_write_text(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f'.{path.name}.', dir=str(path.parent))
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, 'w', encoding='utf-8', newline='\n') as handle:
            handle.write(content)
        os.replace(tmp_path, path)
    finally:
        if tmp_path.exists():
            tmp_path.unlink()


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def _resolve_param_value(param: dict[str, Any]) -> Any:
    name = str(param.get('name', 'param'))
    if name == 'namespace':
        return FIXTURE_NAMESPACE
    if name == 'name':
        return FIXTURE_OBJECT_NAME
    schema = param.get('schema') or {}
    ptype = schema.get('type', 'string')
    if ptype == 'integer':
        return 1
    if ptype == 'boolean':
        return False
    return f'fixture-{name}'


def _select_success_response(responses: dict[str, Any]) -> tuple[str | None, str | None, dict[str, Any] | None]:
    for status in SUPPORTED_SUCCESS_STATUSES:
        resp = responses.get(status)
        if not isinstance(resp, dict):
            continue
        if status == '204':
            return status, None, None
        content = resp.get('content') or {}
        for media_type in ('application/json', 'application/strategic-merge-patch+json', 'application/merge-patch+json'):
            if media_type in content and isinstance(content[media_type], dict):
                return status, media_type, content[media_type].get('schema')
        for media_type, media_obj in content.items():
            if 'json' in media_type and isinstance(media_obj, dict):
                return status, media_type, media_obj.get('schema')
        return status, None, None
    return None, None, None


def validate_apiexamples_structure(doc: dict[str, Any]) -> None:
    if doc.get('apiVersion') != 'mocks.microcks.io/v1alpha1':
        raise Rejected(f"invalid APIExamples apiVersion {doc.get('apiVersion')!r}")
    if doc.get('kind') != 'APIExamples':
        raise Rejected(f"invalid APIExamples kind {doc.get('kind')!r}")
    meta = doc.get('metadata') or {}
    if not isinstance(meta.get('name'), str) or not meta['name']:
        raise Rejected('APIExamples metadata.name must be a non-empty string')
    if not isinstance(meta.get('version'), str) or not meta['version']:
        raise Rejected('APIExamples metadata.version must be a non-empty string')
    ops = doc.get('operations')
    if not isinstance(ops, dict) or not ops:
        raise Rejected('APIExamples operations must be a non-empty mapping')


def generate_api_examples(raw_openapi: bytes, optional_query_values: dict[str, Any] | None = None) -> tuple[bytes, dict[str, Any]]:
    """Generate a separate Microcks APIExamples YAML artifact without modifying raw_openapi."""
    # Explicit fixture policy, not a claim that OpenAPI defaults select workload values.
    if optional_query_values is None:
        optional_query_values = {"force": False}
    before_sha = sha256_bytes(raw_openapi)
    doc = json.loads(raw_openapi)
    info = doc.get('info') or {}
    service_name = str(info.get('title') or '')
    service_version = str(info.get('version') or '')
    if not service_name or not service_version:
        raise Rejected('OpenAPI info.title and info.version are required for APIExamples metadata')

    operations_map: dict[str, dict[str, Any]] = {}
    records: list[dict[str, Any]] = []

    for path_template, path_item in (doc.get('paths') or {}).items():
        if not isinstance(path_item, dict):
            continue
        path_params = [p for p in (path_item.get('parameters') or []) if isinstance(p, dict)]
        for method, op in path_item.items():
            if method.lower() not in HTTP_METHODS or not isinstance(op, dict):
                continue
            op_key = f'{method.upper()} {path_template}'
            op_id = op.get('operationId')
            op_params = [p for p in (op.get('parameters') or []) if isinstance(p, dict)]
            merged_params: dict[tuple[str, str], dict[str, Any]] = {}
            for p in path_params + op_params:
                merged_params[(str(p.get('in', '')), str(p.get('name', '')))] = p

            req_params: dict[str, Any] = {}
            for (pin, pname), p in merged_params.items():
                if pin == 'path' or (pin == 'query' and p.get('required')):
                    req_params[pname] = _resolve_param_value(p)

            base_req_params = dict(req_params)
            for (pin, pname), param in merged_params.items():
                if pin == 'query' and not param.get('required') and pname in optional_query_values:
                    value = optional_query_values[pname]
                    if not isinstance(value, (str, bool, int, float)):
                        raise Rejected(f'optional query fixture {pname!r} must be a scalar')
                    schema = param.get('schema') or {}
                    validate_against_openapi_schema(doc, schema, value)
                    # Microcks QUERY_ARGS compares wire strings, including lowercase booleans.
                    req_params[pname] = str(value).lower() if isinstance(value, bool) else str(value)

            status, media_type, schema = _select_success_response(op.get('responses') or {})
            if status is None:
                records.append({
                    'method': method.upper(),
                    'pathTemplate': path_template,
                    'operationId': op_id,
                    'status': 'unsupported',
                    'chosenResponseStatus': None,
                    'chosenMediaType': None,
                    'validationOutcome': 'not_applicable',
                    'unsupportedReason': 'no_supported_success_response',
                })
                continue

            if status == '204':
                resp_obj: dict[str, Any] = {'status': '204'}
                val_outcome = 'valid_empty_204'
            else:
                if not isinstance(schema, dict) or not media_type:
                    records.append({
                        'method': method.upper(),
                        'pathTemplate': path_template,
                        'operationId': op_id,
                        'status': 'unsupported',
                        'chosenResponseStatus': status,
                        'chosenMediaType': media_type,
                        'validationOutcome': 'not_applicable',
                        'unsupportedReason': 'missing_json_schema_or_media_type',
                    })
                    continue
                scope = 'namespaced' if '{namespace}' in path_template else 'cluster'
                action = str(op.get('x-kubernetes-action') or method.lower())
                gvk = op.get('x-kubernetes-group-version-kind') or {}
                ref_name = schema.get('$ref', '').rsplit('.', 1)[-1] if isinstance(schema.get('$ref'), str) else ''
                kind = ref_name or str(gvk.get('kind') or 'Resource')
                try:
                    example_payload = build_example_from_schema(doc, schema, scope, action, kind)
                    if isinstance(example_payload, dict):
                        if 'apiVersion' in example_payload:
                            if gvk.get('group') and gvk.get('version'):
                                example_payload['apiVersion'] = f"{gvk['group']}/{gvk['version']}"
                            elif gvk.get('version'):
                                example_payload['apiVersion'] = str(gvk['version'])
                        if isinstance(example_payload.get('metadata'), dict):
                            example_payload['metadata'].setdefault('resourceVersion', '1')
                    validate_against_openapi_schema(doc, schema, example_payload)
                except Exception as exc:
                    reason = 'unresolved_reference' if 'missing $ref' in str(exc) or 'KeyError' in type(exc).__name__ else f'schema_construction_or_validation_failed: {exc}'
                    records.append({
                        'method': method.upper(),
                        'pathTemplate': path_template,
                        'operationId': op_id,
                        'status': 'unsupported',
                        'chosenResponseStatus': status,
                        'chosenMediaType': media_type,
                        'validationOutcome': 'failed',
                        'unsupportedReason': reason,
                    })
                    continue
                resp_obj = {
                    'status': status,
                    'mediaType': media_type,
                    'body': json.dumps(example_payload, separators=(',', ':'), sort_keys=True),
                }
                val_outcome = 'validated_openapi_schema'

            ex_entry: dict[str, Any] = {
                'request': {'parameters': req_params} if req_params else {},
                # Microcks' secondary-artifact importer does not expand YAML response aliases.
                'response': dict(resp_obj),
            }
            operations_map[op_key] = {'generated-fixture': {
                'request': {'parameters': base_req_params} if base_req_params else {},
                'response': resp_obj,
            }}
            if req_params != base_req_params:
                operations_map[op_key]['generated-optional-query-fixture'] = ex_entry
            records.append({
                'method': method.upper(),
                'pathTemplate': path_template,
                'operationId': op_id,
                'status': 'generated',
                'chosenResponseStatus': status,
                'chosenMediaType': media_type,
                'validationOutcome': val_outcome,
                'unsupportedReason': None,
            })

    api_examples_doc = {
        'apiVersion': 'mocks.microcks.io/v1alpha1',
        'kind': 'APIExamples',
        'metadata': {
            'name': service_name,
            'version': service_version,
        },
        'operations': operations_map,
    }
    validate_apiexamples_structure(api_examples_doc)
    after_sha = sha256_bytes(raw_openapi)
    if before_sha != after_sha:
        raise RuntimeError('original OpenAPI bytes mutated during APIExamples generation')

    report = {
        'openapiSha256': before_sha,
        'serviceName': service_name,
        'serviceVersion': service_version,
        'totalSourceOperations': len(records),
        'generatedCount': sum(1 for r in records if r['status'] == 'generated'),
        'unsupportedCount': sum(1 for r in records if r['status'] == 'unsupported'),
        'operations': records,
    }
    return yaml.safe_dump(api_examples_doc, sort_keys=False).encode('utf-8'), report
