"""Fail-closed join of client invocation, Microcks span, OpenAPI, and candidate mapping."""
import re
from urllib.parse import urlsplit
from mockspec import classify_top_level_core_path

HTTP_METHODS = {'get', 'post', 'put', 'delete', 'patch', 'head', 'options', 'trace'}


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

    classified = classify_top_level_core_path(template)
    if not classified:
        raise Rejected(f'unsupported OpenAPI path shape {template!r}')
    obs_scope, obs_resource, obs_action = classified
    gvk = operation.get('x-kubernetes-group-version-kind') or {}

    if candidate is not None:
        cond = candidate['condition']
        if operation['operationId'] != candidate['operationId']:
            raise Rejected(f"operationId mismatch: observed {operation['operationId']} != candidate {candidate['operationId']}")
        if operation.get('x-kubernetes-action') != cond['verb'] or obs_action != cond['verb']:
            raise Rejected(f"verb/action mismatch: observed {operation.get('x-kubernetes-action')} != candidate {cond['verb']}")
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
        'serverOperation': attrs['operation.name'],
        'operationId': operation['operationId'],
        'kubernetesAction': operation.get('x-kubernetes-action'),
        'groupVersionKind': gvk,
        'resource': obs_resource,
        'scope': obs_scope,
        'requestMatched': True,
        'sdkSuccess': invocation['sdkSuccess'],
        'responseVerified': invocation['responseVerified'],
    }
