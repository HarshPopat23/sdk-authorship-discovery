"""Build authoritative OpenAPI v3 mock inputs independently of candidate mappings."""
import copy
import json
import re
from jsonschema import Draft202012Validator, RefResolver

VERSION = 'v1.36.2'
FIXTURE_NAMESPACE = 'demo'
FIXTURE_OBJECT_NAME = 'fixture-item'


def classify_top_level_core_path(path: str, method: str = 'get'):
    if not path.startswith('/api/v1/'):
        return None
    parts = path[len('/api/v1/'):].split('/')
    if any(not p for p in parts):
        return None
    m = method.lower()
    is_param = lambda seg: len(seg) >= 3 and seg[0] == '{' and seg[-1] == '}'
    collection_verbs = {'get': 'list', 'post': 'create'}
    item_verbs = {'get': 'get', 'put': 'update', 'patch': 'patch', 'delete': 'delete'}
    if len(parts) == 1 and not is_param(parts[0]) and m in collection_verbs:
        return ('cluster', parts[0], collection_verbs[m])
    if len(parts) == 2 and not is_param(parts[0]) and is_param(parts[1]) and m in item_verbs:
        return ('cluster', parts[0], item_verbs[m])
    if len(parts) == 3 and parts[0] == 'namespaces' and is_param(parts[1]) and not is_param(parts[2]) and m in collection_verbs:
        if parts[2] in ('status', 'finalize'):
            return None
        return ('namespaced', parts[2], collection_verbs[m])
    if len(parts) == 4 and parts[0] == 'namespaces' and is_param(parts[1]) and not is_param(parts[2]) and is_param(parts[3]) and m in item_verbs:
        return ('namespaced', parts[2], item_verbs[m])
    return None


def resolve_schema(doc: dict, schema: dict) -> dict:
    if '$ref' in schema:
        ref = schema['$ref']
        prefix = '#/components/schemas/'
        if not ref.startswith(prefix):
            raise ValueError(f'unsupported schema ref: {ref}')
        return doc['components']['schemas'][ref[len(prefix):]]
    return schema


def build_example_from_schema(doc: dict, schema: dict, scope: str, action: str, kind: str, depth: int = 0):
    if depth > 4:
        return {}
    resolved = resolve_schema(doc, schema)
    if 'enum' in resolved and resolved['enum']:
        return resolved['enum'][0]
    typ = resolved.get('type')
    if typ == 'string':
        return 'v1'
    if typ == 'integer':
        return 0
    if typ == 'number':
        return 0
    if typ == 'boolean':
        return False
    if typ == 'array':
        return []

    props = resolved.get('properties', {})
    if action == 'list' and 'items' in props:
        list_kind = kind if kind.endswith('List') else f'{kind}List'
        return {
            'apiVersion': 'v1',
            'kind': list_kind,
            'metadata': {},
            'items': [],
        }

    obj = {}
    if 'apiVersion' in props:
        obj['apiVersion'] = 'v1'
    if 'kind' in props:
        obj['kind'] = kind
    if 'metadata' in props:
        meta = {'name': FIXTURE_OBJECT_NAME}
        if scope == 'namespaced':
            meta['namespace'] = FIXTURE_NAMESPACE
        obj['metadata'] = meta

    for req in resolved.get('required', []):
        if req in obj:
            continue
        if req not in props:
            raise ValueError(f'required property {req!r} missing from schema properties')
        obj[req] = build_example_from_schema(doc, props[req], scope, 'nested', kind, depth + 1)
    return obj


def validate_against_openapi_schema(doc: dict, schema_ref: dict, instance) -> None:
    # Validate instance against the authoritative OpenAPI 3.0 schema without altering it.
    resolver = RefResolver.from_schema(doc)
    validator = Draft202012Validator(schema_ref, resolver=resolver)
    validator.validate(instance)


def build_mock_documents(raw_openapi: bytes) -> tuple[dict[str, bytes], list[dict]]:
    source = json.loads(raw_openapi)
    sparse = copy.deepcopy(source)
    sparse['info'].update(title='rc-kubernetes-sparse', version=VERSION)
    examples = copy.deepcopy(sparse)
    examples['info']['title'] = 'rc-kubernetes-core'

    enriched = []
    for path, item in sorted(examples['paths'].items()):
        for http_method in ('get', 'post', 'put', 'patch', 'delete'):
            if http_method not in item:
                continue
            classified = classify_top_level_core_path(path, http_method)
            if not classified:
                continue
            scope, resource, action = classified
            op = item[http_method]
            gvk = op.get('x-kubernetes-group-version-kind') or {}
            if gvk.get('group') != '' or gvk.get('version') != 'v1' or not gvk.get('kind'):
                continue
            resp_200 = op.get('responses', {}).get('200', {}).get('content', {}).get('application/json')
            if not resp_200 or 'schema' not in resp_200:
                continue

            for param in item.get('parameters', []):
                if param.get('in') == 'path':
                    val = {'namespace': FIXTURE_NAMESPACE, 'name': FIXTURE_OBJECT_NAME}.get(param['name'])
                    if val is not None:
                        param['examples'] = {'fixture': {'value': val}}

            value = build_example_from_schema(source, resp_200['schema'], scope, action, gvk['kind'])
            validate_against_openapi_schema(source, resp_200['schema'], value)
            resp_200['examples'] = {'fixture': {'value': value}}
            enriched.append({
                'path': path,
                'method': http_method.upper(),
                'operationId': op['operationId'],
                'scope': scope,
                'resource': resource,
                'action': action,
            })

    malformed = copy.deepcopy(examples)
    malformed['info']['title'] = 'rc-kubernetes-malformed'
    for path in ('/api/v1/namespaces/{namespace}/pods', '/api/v1/namespaces/{namespace}/configmaps/{name}'):
        malformed['paths'][path]['get']['responses']['200']['content']['application/json']['examples']['fixture']['value'] = 'not-json'

    encode = lambda v: (json.dumps(v, indent=2, sort_keys=True) + '\n').encode()
    return (
        {
            'sparse.json': encode(sparse),
            'examples.json': encode(examples),
            'malformed.json': encode(malformed),
        },
        enriched,
    )
