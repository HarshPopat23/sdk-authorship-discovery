"""Fail-closed join of client invocation, Microcks span, OpenAPI, and candidate mapping."""
import re
from urllib.parse import urlsplit
from mockspec import classify_top_level_core_path

HTTP_METHODS = {'get', 'post', 'put', 'delete', 'patch', 'head', 'options', 'trace'}
ACTION_TO_VERB = {
    'list': 'list',
    'get': 'get',
    'post': 'create',
    'create': 'create',
    'put': 'update',
    'update': 'update',
    'patch': 'patch',
    'delete': 'delete',
}


class Rejected(ValueError):
    pass


def match_openapi(document, method, concrete_path):
    matches = []
    for template, item in document['paths'].items():
        parts = template.split('/')
        pattern = '/'.join('[^/]+' if re.fullmatch(r'\{[^{}]+\}', part) else re.escape(part) for part in parts)
        if method.lower() in item and re.fullmatch(pattern, concrete_path):
            operation = item[method.lower()]
            if not operation.get('operationId'):
                raise Rejected('missing operationId')
            matches.append((template, operation))
    if len(matches) != 1:
        raise Rejected(f'expected one OpenAPI operation, found {len(matches)}')
    return matches[0]


def event_attributes(attributes):
    if not isinstance(attributes, dict) or not isinstance(attributes.get('data'), list):
        raise Rejected('unsupported event attributes')
    data = attributes['data']
    if len(data) % 2:
        raise Rejected('malformed event attributes')
    result = {}
    for index in range(0, len(data), 2):
        key = data[index].get('key') if isinstance(data[index], dict) else None
        if not isinstance(key, str) or key in result:
            raise Rejected('malformed or duplicate event attribute')
        result[key] = data[index + 1]
    return result


def verify_observation(invocation, spans, document, service, candidate=None):
    trace = invocation.get('traceId', '')
    if not re.fullmatch('[0-9a-f]{32}', trace) or int(trace, 16) == 0:
        raise Rejected('invalid trace ID')
    requests = invocation.get('requests', [])
    if len(requests) != 1:
        raise Rejected('expected one SDK request; retries/fan-out unsupported')
    request = requests[0]
    if not 100 <= request.get('status', 0) <= 599:
        raise Rejected('invalid HTTP status')
    if request.get('transportError') or request.get('hasQuery'):
        raise Rejected('transport error or nonempty options/query')
    prefix = f'/rest/{service}/v1.36.2'
    path = request['path']
    if not path.startswith(prefix + '/'):
        raise Rejected('unexpected mock prefix')
    path = path[len(prefix):]
    if not spans or any(span.get('traceId') != trace for span in spans):
        raise Rejected('missing or cross-trace evidence')
    matched = [span for span in spans if 'operation.name' in span.get('attributes', {})]
    if len(matched) != 1:
        raise Rejected(f'expected one operation span, found {len(matched)}')
    span = matched[0]
    invocations = [c for c in spans if any(e.get('name') == 'invocation_received' for e in c.get('events', []))]
    if len(invocations) != 1 or invocations[0] is not span:
        raise Rejected('ambiguous invocation evidence')
    if not span.get('spanId'):
        raise Rejected('missing span ID')
    attrs = span['attributes']
    template, operation = match_openapi(document, request['method'], path)
    if attrs.get('service.name') != service or attrs.get('service.version') != 'v1.36.2':
        raise Rejected('wrong service/version')
    if attrs.get('operation.method') != request['method'] or attrs.get('operation.name') != request['method'] + ' ' + template:
        raise Rejected('server operation disagrees with observed request/OpenAPI')
    events = [event for event in span.get('events', []) if event.get('name') == 'invocation_received']
    if len(events) != 1:
        raise Rejected('expected one invocation event')
    event = event_attributes(events[0]['attributes'])
    uri = urlsplit(event.get('uri.full', ''))
    if uri.path != request['path'] or uri.query or uri.fragment or event.get('http.method') != request['method'] or event.get('query.string') != 'empty':
        raise Rejected('server request disagrees with client request')

    classified = classify_top_level_core_path(template, request['method'])
    if not classified:
        raise Rejected(f'unsupported OpenAPI path shape {template!r}')
    obs_scope, obs_resource, obs_action = classified
    norm_k8s_action = ACTION_TO_VERB.get(operation.get('x-kubernetes-action', ''))
    if not norm_k8s_action or norm_k8s_action != obs_action:
        raise Rejected(f"OpenAPI action {operation.get('x-kubernetes-action')!r} disagrees with {obs_action!r}")
    gvk = operation.get('x-kubernetes-group-version-kind') or {}

    if candidate is not None:
        cond = candidate['condition']
        if operation['operationId'] != candidate['operationId']:
            raise Rejected(f"operationId mismatch: observed {operation['operationId']} != candidate {candidate['operationId']}")
        if norm_k8s_action != cond['verb']:
            raise Rejected(f"verb/action mismatch: observed {norm_k8s_action} != candidate {cond['verb']}")
        if gvk.get('group', '') != cond['apiGroup'] or gvk.get('version') != cond['apiVersion']:
            raise Rejected('GVK disagrees with candidate Condition')
        if obs_resource != cond['resource']:
            raise Rejected(f"resource mismatch: observed {obs_resource} != candidate {cond['resource']}")
        if obs_scope != cond['scope']:
            raise Rejected(f"scope mismatch: observed {obs_scope} != candidate {cond['scope']}")

    return {
        'case': invocation['case'],
        'sdkMethod': invocation['sdkMethod'],
        'traceId': trace,
        'spanId': span['spanId'],
        'request': {'method': request['method'], 'path': path, 'status': request['status']},
        'pathTemplate': template,
        'serverOperation': attrs['operation.name'],
        'operationId': operation['operationId'],
        'kubernetesAction': norm_k8s_action,
        'groupVersionKind': gvk,
        'resource': obs_resource,
        'scope': obs_scope,
        'requestMatched': True,
        'sdkSuccess': invocation['sdkSuccess'],
        'responseVerified': invocation['responseVerified'],
    }


def _yaml_scalar(v) -> str:
    if isinstance(v, bool):
        return 'true' if v else 'false'
    if isinstance(v, int):
        return str(v)
    s = str(v)
    if s == '' or any(ch in s for ch in ':#{}[]&*!|>\'"%@`\n') or s[0] in '-? ':
        return '"' + s.replace('\\', '\\\\').replace('"', '\\"') + '"'
    return s


def dump_yaml(value, indent: int = 0) -> str:
    pad = '  ' * indent
    if isinstance(value, dict):
        lines = []
        for k, v in value.items():
            if isinstance(v, (dict, list)) and v:
                lines.append(f'{pad}{k}:')
                lines.append(dump_yaml(v, indent + 1))
            elif isinstance(v, list):
                lines.append(f'{pad}{k}: []')
            elif isinstance(v, dict):
                lines.append(f'{pad}{k}: {{}}')
            else:
                lines.append(f'{pad}{k}: {_yaml_scalar(v)}')
        return '\n'.join(lines)
    if isinstance(value, list):
        lines = []
        for item in value:
            if isinstance(item, dict) and item:
                first, *rest = list(item.items())
                fk, fv = first
                if isinstance(fv, (dict, list)) and fv:
                    lines.append(f'{pad}- {fk}:')
                    lines.append(dump_yaml(fv, indent + 2))
                else:
                    lines.append(f'{pad}- {fk}: {_yaml_scalar(fv)}')
                for rk, rv in rest:
                    if isinstance(rv, (dict, list)) and rv:
                        lines.append(f'{pad}  {rk}:')
                        lines.append(dump_yaml(rv, indent + 2))
                    else:
                        lines.append(f'{pad}  {rk}: {_yaml_scalar(rv)}')
            else:
                lines.append(f'{pad}- {_yaml_scalar(item)}')
        return '\n'.join(lines)
    return f'{pad}{_yaml_scalar(value)}'


def build_sdk_mapping(manifest: dict, chains_data: dict, observations: list[dict]) -> dict:
    """Build RuntimeConditionsSDKMapping from discovered Go SDK chains and Microcks/OpenAPI observations."""
    obs_by_case = {o['case']: o for o in observations}
    rules = []
    seen_rules = set()
    chain_cases = (chains_data or {}).get('cases', {})

    for case in manifest['cases']:
        rule_id = case['ruleId']
        obs = obs_by_case.get(rule_id)
        if not obs:
            raise Rejected(f'missing correlated observation for {rule_id}')
        steps = (chain_cases.get(rule_id) or {}).get('steps', [])
        if len(steps) < 2:
            raise Rejected(f'expected constructor + method steps for {rule_id}')

        parent_surface = None
        for idx, step in enumerate(steps[1:], start=1):
            is_root = idx == 1
            surface = f"{step['funcName'].lower()}-client"
            prod_id = surface
            if prod_id not in seen_rules:
                seen_rules.add(prod_id)
                recv_type = steps[idx - 1]['resultType'].lstrip('*')
                recv_pkg, _, recv_name = recv_type.rpartition('.')
                method_obj = {
                    'receiver': {'package': recv_pkg, 'name': recv_name},
                    'name': step['funcName'],
                    'argumentCount': len(step.get('args') or []),
                }
                if steps[idx - 1]['resultType'].startswith('*'):
                    method_obj['receiver']['pointer'] = True
                if is_root:
                    method_obj['root'] = True
                else:
                    method_obj['receiverSurface'] = parent_surface
                rules.append({
                    'id': prod_id,
                    'match': {'method': method_obj},
                    'produces': {'surface': surface},
                })
            parent_surface = surface

        gvk = obs.get('groupVersionKind') or {}
        arg_count = case.get('argumentCount', 0)
        rules.append({
            'id': rule_id,
            'match': {
                'method': {
                    'receiver': {'package': case['interfacePkg'], 'name': case['interface']},
                    'name': case['methodName'],
                    'receiverSurface': parent_surface,
                    'argumentCount': arg_count,
                }
            },
            'condition': {
                'writes': [
                    {'target': 'kind', 'value': 'kubernetes.api'},
                    {'target': 'interface.type', 'value': 'api'},
                    {
                        'target': 'interface.operations[]',
                        'value': {
                            'verb': obs['kubernetesAction'],
                            'apiGroup': gvk.get('group', ''),
                            'apiVersion': gvk.get('version', 'v1'),
                            'resource': obs['resource'],
                            'scope': obs['scope'],
                        },
                    },
                ]
            },
        })

    return {
        'apiVersion': 'runtimeconditions.io/sdk-mapping/v1alpha1',
        'kind': 'RuntimeConditionsSDKMapping',
        'metadata': {'name': 'client-go.kubernetes-api', 'version': '0.1.0'},
        'sdk': {'ecosystem': 'go', 'package': manifest['sdkModule'], 'language': 'go'},
        'extension': {'id': manifest['extensionId']},
        'rules': rules,
    }
