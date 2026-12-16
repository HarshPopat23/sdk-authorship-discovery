"""Fail-closed join of client invocation, Microcks span, OpenAPI, and candidate mapping."""
import copy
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
    if (
        s == ''
        or s.lower() in {'true', 'false', 'yes', 'no', 'on', 'off', 'null', '~'}
        or re.fullmatch(r'[+-]?\d+(?:\.\d+)?', s)
        or any(ch in s for ch in ':#{}[]&*!|>\'"%@`\n')
        or s[0] in '-? '
    ):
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


def extract_producer_chain_rules(chains_data: dict, rule_id: str, seen_rules: dict | set) -> tuple[list[dict], str]:
    """Extract deduplicated producer-chain rules from chains_data for rule_id."""
    chain_cases = (chains_data or {}).get('cases', {})
    steps = (chain_cases.get(rule_id) or {}).get('steps', [])
    if len(steps) < 2:
        raise Rejected(f'expected constructor + method steps for {rule_id}')

    producer_rules = []
    parent_surface = None
    for idx, step in enumerate(steps[1:], start=1):
        is_root = idx == 1
        surface = f"{step['funcName'].lower()}-client"
        prod_id = surface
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

        if isinstance(seen_rules, dict):
            existing = seen_rules.get(prod_id)
            if existing is not None:
                if existing != method_obj:
                    raise Rejected(f'producer-chain ID collision on {prod_id!r}')
            else:
                seen_rules[prod_id] = method_obj
                producer_rules.append({
                    'id': prod_id,
                    'match': {'method': method_obj},
                    'produces': {'surface': surface},
                })
        else:
            if prod_id not in seen_rules:
                seen_rules.add(prod_id)
                producer_rules.append({
                    'id': prod_id,
                    'match': {'method': method_obj},
                    'produces': {'surface': surface},
                })
        parent_surface = surface
    return producer_rules, parent_surface


def build_sdk_mapping(manifest: dict, chains_data: dict, observations: list[dict]) -> dict:
    """Build RuntimeConditionsSDKMapping from discovered Go SDK chains and Microcks/OpenAPI observations."""
    obs_by_case = {o['case']: o for o in observations}
    rules = []
    seen_rules: dict[str, dict] = {}

    for case in manifest['cases']:
        rule_id = case['ruleId']
        obs = obs_by_case.get(rule_id)
        if not obs:
            raise Rejected(f'missing correlated observation for {rule_id}')
        producer_rules, parent_surface = extract_producer_chain_rules(chains_data, rule_id, seen_rules)
        rules.extend(producer_rules)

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


def _strip_mock_prefix(path: str) -> str:
    m = re.match(r'^/rest/[^/]+/[^/]+(/.*)$', path or '')
    return m.group(1) if m else (path or '')


def _parameterize_unmatched_k8s_path(path: str, fixture_namespace: str = 'demo', fixture_object_name: str = 'fixture-item') -> str:
    """Parameterize only known Kubernetes namespace/object-name path slots on unmatched routes."""
    rel = _strip_mock_prefix(path)
    parts = [p for p in rel.split('/') if p]
    if len(parts) >= 4 and parts[0] == 'api' and parts[1] == 'v1':
        if parts[2] == 'namespaces' and fixture_namespace and parts[3] == fixture_namespace:
            parts[3] = '{namespace}'
            if len(parts) >= 6 and fixture_object_name and parts[5] == fixture_object_name:
                parts[5] = '{name}'
        elif parts[2] != 'namespaces' and fixture_object_name and parts[3] == fixture_object_name:
            parts[3] = '{name}'
    return '/' + '/'.join(parts) if parts else rel


def _extract_k8s_resource_from_template(template: str) -> tuple[str, str]:
    """Derive (scope, resource[/subresource]) from a Kubernetes OpenAPI path template."""
    parts = [p for p in (template or '').strip('/').split('/') if p]
    scope = 'namespaced' if '{namespace}' in parts else 'cluster'
    if len(parts) >= 3 and parts[0] == 'api' and parts[1] == 'v1':
        if parts[2] == 'namespaces' and len(parts) >= 5 and parts[3] == '{namespace}':
            tail = [p for p in parts[4:] if not re.fullmatch(r'\{[^{}]+\}', p)]
            return scope, '/'.join(tail)
        tail = [p for p in parts[2:] if not re.fullmatch(r'\{[^{}]+\}', p)]
        return scope, '/'.join(tail)
    return scope, ''


def _build_observed_query_record(corr_req: dict, client_req: dict | None = None) -> dict:
    """Build an explicit query-observation record without conflating fixtures with app requirements."""
    q_values = corr_req.get('queryValues')
    if q_values is None and client_req is not None:
        q_values = client_req.get('queryValues')
    q_keys = corr_req.get('queryKeys')
    if q_keys is None and client_req is not None:
        q_keys = client_req.get('queryKeys')
    redacted = bool(corr_req.get('queryValuesRedacted'))

    if redacted:
        return {
            'status': 'redacted_or_truncated',
            'redacted': True,
            'keys': list(q_keys or []),
            'applicationRequirementStatus': 'unresolved',
        }
    if not q_keys and not q_values:
        return {
            'status': 'absent',
            'absent': True,
        }

    preserved_values = {}
    if isinstance(q_values, dict):
        for k in sorted(q_values):
            vals = q_values[k]
            preserved_values[k] = list(vals) if isinstance(vals, list) else [str(vals)]

    return {
        'status': 'observed_fixture_or_sdk_default',
        'keys': list(q_keys or sorted(preserved_values)),
        'values': preserved_values,
        'applicationRequirementStatus': 'unresolved_needs_rest_extension',
    }


def _build_observed_request_entry(
    corr_req: dict,
    client_req: dict | None = None,
    fixture_values: tuple[str, str] = ('demo', 'fixture-item'),
) -> dict:
    method = corr_req.get('requestMethod') or corr_req.get('method') or (client_req or {}).get('method', '')
    template = corr_req.get('openapiTemplate') or ''
    matched = bool(template or corr_req.get('matchedMicrocksOperation'))
    if not template:
        raw_path = corr_req.get('requestPath') or (client_req or {}).get('path', '')
        template = _parameterize_unmatched_k8s_path(raw_path, fixture_values[0], fixture_values[1])

    entry = {
        'method': method,
        'pathTemplate': template,
        'matched': matched,
        'observedQuery': _build_observed_query_record(corr_req, client_req),
    }
    if corr_req.get('operationId'):
        entry['operationId'] = corr_req['operationId']
    if client_req is not None and 'status' in client_req:
        entry['httpStatus'] = client_req['status']
    return entry


def _resolve_openapi_operation(openapi_document: dict | None, method: str, template: str) -> dict | None:
    if not openapi_document or not method or not template:
        return None
    item = (openapi_document.get('paths') or {}).get(template)
    if not isinstance(item, dict):
        return None
    op = item.get(method.lower())
    return op if isinstance(op, dict) else None


def _validate_invocation_evidence(case: dict, chains_data: dict, inv: dict) -> None:
    """Validate bounded evidence invariants before accepting an invocation into mappings."""
    rule_id = case['ruleId']
    if inv.get('sdkMethod') != case.get('sdkMethod'):
        raise Rejected(f"SDK identity mismatch for {rule_id}: {inv.get('sdkMethod')!r} != {case.get('sdkMethod')!r}")

    steps = ((chains_data or {}).get('cases') or {}).get(rule_id, {}).get('steps', [])
    if len(steps) < 2:
        raise Rejected(f'expected constructor + method steps for {rule_id}')
    expected_recv = f"{case.get('interfacePkg')}.{case.get('interface')}"
    last_res = steps[-1].get('resultType', '').lstrip('*')
    if last_res != expected_recv:
        raise Rejected(f'chain receiver mismatch for {rule_id}: {last_res!r} != {expected_recv!r}')

    client_reqs = inv.get('requests') or []
    if 'requestCount' in inv and inv['requestCount'] != len(client_reqs):
        raise Rejected(f"requestCount mismatch for {rule_id}: {inv['requestCount']} != {len(client_reqs)}")

    corr = inv.get('requestCorrelation') or {}
    corr_reqs = corr.get('requests') or []
    if corr.get('errors'):
        raise Rejected(f"requestCorrelation errors present for {rule_id}: {corr['errors']}")
    if len(corr_reqs) != len(client_reqs):
        raise Rejected(f'correlated request count mismatch for {rule_id}: {len(corr_reqs)} != {len(client_reqs)}')

    trace_id = inv.get('traceId', '')
    trace_summary = inv.get('traceSummary') or {}
    if trace_summary.get('validationErrors'):
        raise Rejected(f"traceSummary validationErrors for {rule_id}: {trace_summary['validationErrors']}")
    for span in trace_summary.get('correlatedOperations') or []:
        if span.get('traceId') and trace_id and span['traceId'] != trace_id:
            raise Rejected(f'cross-trace span detected for {rule_id}')

    for idx, (creq, cl_req) in enumerate(zip(corr_reqs, client_reqs)):
        cmethod = creq.get('requestMethod') or creq.get('method')
        if cmethod and cl_req.get('method') and cmethod != cl_req['method']:
            raise Rejected(f'client/server method mismatch on {rule_id}[{idx}]: {cl_req["method"]} != {cmethod}')
        cpath = _strip_mock_prefix(creq.get('requestPath') or '')
        clpath = _strip_mock_prefix(cl_req.get('path') or '')
        if cpath and clpath and cpath != clpath:
            raise Rejected(f'client/server path mismatch on {rule_id}[{idx}]: {clpath} != {cpath}')
        if 'queryKeys' in creq and 'queryKeys' in cl_req and list(creq['queryKeys']) != list(cl_req['queryKeys']):
            raise Rejected(f'client/server queryKeys mismatch on {rule_id}[{idx}]')

    if inv.get('failureCategory') == 'unmatched_route_or_missing_example' and inv.get('sdkSuccess'):
        raise Rejected(f'contradictory unsupported invocation marked sdkSuccess=True for {rule_id}')


def build_observed_sdk_mapping(
    manifest: dict,
    chains_data: dict,
    experiment_results: dict,
    openapi_document: dict | None = None,
    fixture_values: tuple[str, str] = ('demo', 'fixture-item'),
) -> tuple[dict, dict]:
    """Build RuntimeConditionsSDKMapping + provenance from verified Microcks observations."""
    manifest_sha = manifest.get('openapiSha256')
    exp_sha = experiment_results.get('openapiSha256')
    if manifest_sha and exp_sha and manifest_sha != exp_sha:
        raise Rejected(f'openapiSha256 mismatch: manifest={manifest_sha} != experiment={exp_sha}')

    run_results = experiment_results.get('runResults') or {}
    invocations = run_results.get('generatedInvocations') or []
    inv_by_id = {}
    for inv in invocations:
        rid = inv.get('ruleId')
        if not rid or rid in inv_by_id:
            raise Rejected(f'missing or duplicate invocation ruleId {rid!r}')
        inv_by_id[rid] = inv

    case_ids = [c['ruleId'] for c in manifest.get('cases', [])]
    if len(case_ids) != len(set(case_ids)):
        raise Rejected('duplicate candidate ruleId in manifest')
    if set(case_ids) != set(inv_by_id):
        missing = sorted(set(case_ids) - set(inv_by_id))
        extra = sorted(set(inv_by_id) - set(case_ids))
        raise Rejected(f'candidate reconciliation mismatch: missing={missing}, extra={extra}')

    rules = []
    seen_rules: dict[str, dict] = {}
    counts = {'totalCandidates': len(case_ids), 'verified': 0, 'incomplete': 0, 'unsupported': 0}

    for case in manifest['cases']:
        rule_id = case['ruleId']
        inv = inv_by_id[rule_id]
        _validate_invocation_evidence(case, chains_data, inv)
        producer_rules, parent_surface = extract_producer_chain_rules(chains_data, rule_id, seen_rules)
        rules.extend(producer_rules)

        corr = inv.get('requestCorrelation') or {}
        corr_reqs = corr.get('requests') or []
        client_reqs = inv.get('requests') or []
        ordered_requests = [
            _build_observed_request_entry(creq, client_reqs[idx] if idx < len(client_reqs) else None, fixture_values)
            for idx, creq in enumerate(corr_reqs)
        ]

        trace_complete = bool(corr.get('complete', False)) and inv.get('sequenceCompleteness') == 'complete'
        all_matched = inv.get('invocationMatchClassification') == 'all_observed_requests_matched'
        sdk_ok = bool(inv.get('sdkSuccess')) and bool(inv.get('responseVerified'))

        if inv.get('failureCategory') == 'unmatched_route_or_missing_example' or (
            ordered_requests and all(not r['matched'] for r in ordered_requests)
        ):
            status = 'unsupported'
            counts['unsupported'] += 1
        elif sdk_ok and all_matched and trace_complete and ordered_requests:
            status = 'verified'
            counts['verified'] += 1
        else:
            status = 'incomplete'
            counts['incomplete'] += 1

        rule_entry = {
            'id': rule_id,
            'status': status,
            'traceStatus': 'complete' if trace_complete else 'incomplete',
            'coverageScope': 'single_fixture_execution_not_exhaustive',
            'match': {
                'method': {
                    'receiver': {'package': case['interfacePkg'], 'name': case['interface']},
                    'name': case['methodName'],
                    'receiverSurface': parent_surface,
                    'argumentCount': case.get('argumentCount', 0),
                }
            },
            'observed': {
                'sdkMethod': inv.get('sdkMethod', case.get('sdkMethod', '')),
                'requests': ordered_requests,
            },
        }
        if not trace_complete:
            rule_entry['incompleteReason'] = inv.get('sequenceCompleteness') or 'trace_incomplete'
        if status == 'unsupported':
            rule_entry['unsupportedReason'] = inv.get('failureCategory') or 'unmatched_route_or_missing_example'

        if status == 'verified' and ordered_requests:
            primary = ordered_requests[0]
            op_obj = _resolve_openapi_operation(openapi_document, primary['method'], primary['pathTemplate'])
            if op_obj is not None:
                verb_map = {**ACTION_TO_VERB, 'deletecollection': 'deletecollection'}
                verb = verb_map.get(op_obj.get('x-kubernetes-action', ''))
                gvk = op_obj.get('x-kubernetes-group-version-kind') or {}
                scope, resource = _extract_k8s_resource_from_template(primary['pathTemplate'])
                if verb and gvk.get('version') and resource:
                    rule_entry['condition'] = {
                        'writes': [
                            {'target': 'kind', 'value': 'kubernetes.api'},
                            {'target': 'interface.type', 'value': 'api'},
                            {
                                'target': 'interface.operations[]',
                                'value': {
                                    'verb': verb,
                                    'apiGroup': gvk.get('group', ''),
                                    'apiVersion': gvk['version'],
                                    'resource': resource,
                                    'scope': scope,
                                },
                            },
                        ]
                    }

        rules.append(rule_entry)

    sequences = []
    for seq_key in ('handwrittenGetUpdate', 'handwrittenRetryGetUpdate'):
        seq = run_results.get(seq_key)
        if not isinstance(seq, dict):
            continue
        seq_inv = seq.get('invocation') or seq
        seq_corr = (seq.get('sequenceVerification') or {}).get('correlation') or seq.get('requestCorrelation') or {}
        seq_corr_reqs = seq_corr.get('requests') or []
        seq_client_reqs = seq_inv.get('requests') or []
        seq_reqs = [
            _build_observed_request_entry(creq, seq_client_reqs[idx] if idx < len(seq_client_reqs) else None, fixture_values)
            for idx, creq in enumerate(seq_corr_reqs)
        ]
        if not seq_reqs and seq_client_reqs:
            seq_reqs = [_build_observed_request_entry({}, cl_req, fixture_values) for cl_req in seq_client_reqs]
        seq_complete = bool((seq.get('sequenceVerification') or {}).get('complete', seq_corr.get('complete', False)))
        conflict_observed = bool(seq.get('conflictObserved', False))
        retry_observed = conflict_observed or (len(seq_reqs) > len({(r['method'], r['pathTemplate']) for r in seq_reqs}))
        sequences.append({
            'id': seq_key,
            'origin': seq.get('origin', 'handwritten_orchestration_control'),
            'traceStatus': 'complete' if seq_complete else 'incomplete',
            'sdkSuccess': bool(seq_inv.get('sdkSuccess', seq.get('sdkSuccess', False))),
            'responseVerified': bool(seq_inv.get('responseVerified', seq.get('responseVerified', False))),
            'conflictObserved': conflict_observed,
            'retryObserved': retry_observed,
            'observedSequence': [r['method'] for r in seq_reqs],
            'requests': seq_reqs,
        })

    mapping_doc = {
        'apiVersion': 'runtimeconditions.io/sdk-mapping/v1alpha1',
        'kind': 'RuntimeConditionsSDKMapping',
        'metadata': {'name': 'client-go.kubernetes-api', 'version': '0.1.0'},
        'sdk': {'ecosystem': 'go', 'package': manifest['sdkModule'], 'language': 'go'},
        'extension': {'id': manifest['extensionId']},
        'rules': rules,
    }
    if sequences:
        mapping_doc['sequences'] = sequences

    provenance_doc = {
        'sdkModule': manifest.get('sdkModule', ''),
        'sdkVersion': manifest.get('sdkVersion', ''),
        'openapiSha256': exp_sha or manifest_sha or '',
        'extensionId': manifest.get('extensionId', ''),
        'fixturePolicy': {
            'namespace': fixture_values[0],
            'objectName': fixture_values[1],
            'note': 'Fixture values are parameterized in mapping pathTemplates and excluded from required application values.',
        },
        'reconciliation': counts,
    }
    return mapping_doc, provenance_doc


def _validate_producer_chain(rules: list[dict], start_surface: str) -> list[str]:
    producers = {}
    for r in rules:
        if 'produces' in r:
            surf = (r.get('produces') or {}).get('surface')
            if not surf or surf in producers:
                raise Rejected(f'invalid or duplicate producer surface {surf!r}')
            producers[surf] = r
    chain = []
    cur = start_surface
    seen = set()
    while cur:
        if cur in seen or cur not in producers:
            raise Rejected(f'broken or cyclic producer chain at {cur!r}')
        seen.add(cur)
        chain.append(cur)
        m = (producers[cur].get('match') or {}).get('method') or {}
        if m.get('root'):
            return list(reversed(chain))
        cur = m.get('receiverSurface', '')
    raise Rejected('producer chain did not reach a root constructor')


def consume_sdk_mapping(
    mapping_doc: dict,
    receiver_pkg: str,
    receiver_name: str,
    method_name: str,
    arg_count: int | None = None,
    sdk_package: str | None = None,
) -> dict:
    """Consume an emitted RuntimeConditionsSDKMapping for a static SDK method lookup."""
    if not isinstance(mapping_doc, dict):
        raise Rejected('malformed mapping document')
    if mapping_doc.get('apiVersion') != 'runtimeconditions.io/sdk-mapping/v1alpha1':
        raise Rejected(f"unsupported mapping apiVersion: {mapping_doc.get('apiVersion')!r}")
    if mapping_doc.get('kind') != 'RuntimeConditionsSDKMapping':
        raise Rejected(f"unsupported mapping kind: {mapping_doc.get('kind')!r}")
    if sdk_package and (mapping_doc.get('sdk') or {}).get('package') != sdk_package:
        raise Rejected(f"SDK package mismatch: {(mapping_doc.get('sdk') or {}).get('package')!r} != {sdk_package!r}")
    rules = mapping_doc.get('rules')
    if not isinstance(rules, list):
        raise Rejected('malformed mapping rules')
    if not receiver_pkg or not receiver_name or not method_name:
        raise Rejected('receiver package, receiver name, and method name are required')

    matches = []
    for r in rules:
        if not isinstance(r, dict) or 'produces' in r:
            continue
        m = (r.get('match') or {}).get('method') or {}
        recv = m.get('receiver') or {}
        if recv.get('package') == receiver_pkg and recv.get('name') == receiver_name and m.get('name') == method_name:
            if arg_count is not None and m.get('argumentCount') != arg_count:
                continue
            matches.append(r)
    if len(matches) != 1:
        raise Rejected(f'expected 1 mapping rule for {receiver_pkg}.{receiver_name}.{method_name}, found {len(matches)}')
    rule = matches[0]
    status = rule.get('status', 'verified')
    trace_status = rule.get('traceStatus', 'complete')
    if status == 'unsupported':
        if 'condition' in rule:
            raise Rejected(f"unsupported rule {rule['id']} carries forbidden condition")
        raise Rejected(f"unsupported SDK method {rule['id']}: {rule.get('unsupportedReason', 'unsupported')}")
    if trace_status != 'complete' or status == 'incomplete':
        if 'condition' in rule:
            raise Rejected(f"incomplete rule {rule['id']} carries forbidden condition")
        raise Rejected(f"incomplete trace for SDK method {rule['id']}: {rule.get('incompleteReason', 'incomplete')}")

    surface = ((rule.get('match') or {}).get('method') or {}).get('receiverSurface', '')
    chain = _validate_producer_chain(rules, surface)
    return {
        'ruleId': rule['id'],
        'status': status,
        'traceStatus': trace_status,
        'producerChain': chain,
        'requests': list((rule.get('observed') or {}).get('requests') or []),
        'condition': rule.get('condition'),
    }


DEFAULT_STATIC_COMPACT_RULES = ('pods-list', 'configmaps-list', 'configmaps-get')

AUTHORED_K8S_WATCH_RULES = {
    'pods-watch': {
        'id': 'pods-watch',
        'match': {
            'method': {
                'receiver': {'package': 'k8s.io/client-go/kubernetes/typed/core/v1', 'name': 'PodInterface'},
                'name': 'Watch',
                'receiverSurface': 'pods-client',
                'argumentCount': 2,
                'arguments': [
                    {
                        'position': 1,
                        'kind': 'emptyOrOverriddenBoolFields',
                        'type': {'package': 'k8s.io/apimachinery/pkg/apis/meta/v1', 'name': 'ListOptions'},
                        'fields': ['Watch'],
                    }
                ],
            }
        },
        'condition': {
            'writes': [
                {'target': 'kind', 'value': 'kubernetes.api'},
                {'target': 'interface.type', 'value': 'api'},
                {
                    'target': 'interface.operations[]',
                    'value': {
                        'verb': 'watch',
                        'apiGroup': '',
                        'apiVersion': 'v1',
                        'resource': 'pods',
                        'scope': 'namespaced',
                    },
                },
            ]
        },
    }
}

K8S_STATIC_TERMINAL_GUARDS = {
    ('List', 2): [
        {
            'position': 1,
            'kind': 'emptyOrFalseBoolFields',
            'type': {'package': 'k8s.io/apimachinery/pkg/apis/meta/v1', 'name': 'ListOptions'},
            'fields': ['Watch'],
        }
    ],
    ('Get', 3): [
        {'position': 1, 'kind': 'nonEmptyString'},
        {
            'position': 2,
            'kind': 'emptyComposite',
            'type': {'package': 'k8s.io/apimachinery/pkg/apis/meta/v1', 'name': 'GetOptions'},
        },
    ],
}


def _compact_method_block(method_obj: dict, arguments: list[dict] | None = None) -> dict:
    recv = method_obj.get('receiver') or {}
    recv_out = {'package': recv.get('package', ''), 'name': recv.get('name', '')}
    if recv.get('pointer'):
        recv_out['pointer'] = True
    out = {
        'receiver': recv_out,
        'name': method_obj.get('name', ''),
        'argumentCount': method_obj.get('argumentCount', 0),
    }
    if method_obj.get('receiverSurface'):
        out['receiverSurface'] = method_obj['receiverSurface']
    if method_obj.get('root'):
        out['root'] = True
    if arguments:
        out['arguments'] = arguments
    return out


def _resolve_producer_static_guards(prod_rule: dict, chains_data: dict | None = None) -> list[dict]:
    method_obj = (prod_rule.get('match') or {}).get('method') or {}
    arg_count = method_obj.get('argumentCount', 0)
    if arg_count == 0:
        return []
    if arg_count == 1:
        if chains_data:
            surf = (prod_rule.get('produces') or {}).get('surface', '')
            func_name = method_obj.get('name', '')
            matched_string_arg = False
            for cplan in ((chains_data.get('cases') or {}).values()):
                for step in cplan.get('steps') or []:
                    if step.get('funcName') == func_name and len(step.get('args') or []) == 1:
                        kind = step['args'][0].get('kind', '')
                        if kind not in ('stringLiteral', 'fixtureNamespace'):
                            raise Rejected(f'unsupported producer argument kind {kind!r} on {surf}')
                        matched_string_arg = True
            if not matched_string_arg:
                raise Rejected(f'missing chain-discovery argument proof for producer {surf}')
        return [{'position': 0, 'kind': 'nonEmptyString'}]
    raise Rejected(f"unsupported producer argumentCount={arg_count} on {prod_rule.get('id')!r}")


def _resolve_terminal_static_guards(term_rule: dict) -> list[dict]:
    if term_rule.get('status') != 'verified' or term_rule.get('traceStatus') != 'complete':
        raise Rejected(f"cannot project non-verified or incomplete rule {term_rule.get('id')!r}")
    if not term_rule.get('condition') or not (term_rule['condition'] or {}).get('writes'):
        raise Rejected(f"cannot project rule {term_rule.get('id')!r} without condition.writes")
    reqs = (term_rule.get('observed') or {}).get('requests') or []
    if len(reqs) != 1:
        raise Rejected(f"cannot project multi-request or empty-request rule {term_rule.get('id')!r}")
    oq = reqs[0].get('observedQuery') or {}
    if oq.get('status') != 'absent':
        raise Rejected(
            f"cannot project rule {term_rule.get('id')!r} with non-absent observedQuery status {oq.get('status')!r}"
        )
    method_obj = (term_rule.get('match') or {}).get('method') or {}
    key = (method_obj.get('name', ''), method_obj.get('argumentCount', -1))
    guards = K8S_STATIC_TERMINAL_GUARDS.get(key)
    if guards is None:
        raise Rejected(f"no safe static argument guard policy for {term_rule.get('id')!r} ({key})")
    return [dict(g) for g in guards]


def project_compact_sdk_mapping(
    observed_mapping: dict,
    chains_data: dict | None = None,
    include_rule_ids: tuple[str, ...] | list[str] = DEFAULT_STATIC_COMPACT_RULES,
    include_authored_rules: tuple[str, ...] | list[str] = (),
) -> tuple[dict, dict]:
    """Project verified #23 discovery records into a compact KnownFields-compatible mapping."""
    if not isinstance(observed_mapping, dict):
        raise Rejected('malformed observed mapping document')
    if observed_mapping.get('apiVersion') != 'runtimeconditions.io/sdk-mapping/v1alpha1':
        raise Rejected(f"unsupported mapping apiVersion: {observed_mapping.get('apiVersion')!r}")
    if observed_mapping.get('kind') != 'RuntimeConditionsSDKMapping':
        raise Rejected(f"unsupported mapping kind: {observed_mapping.get('kind')!r}")
    rules = observed_mapping.get('rules')
    if not isinstance(rules, list):
        raise Rejected('malformed observed mapping rules')

    producers_by_surface: dict[str, dict] = {}
    terminals_by_id: dict[str, dict] = {}
    seen_ids: set[str] = set()
    seen_selectors: set[tuple] = set()
    for r in rules:
        rid = r.get('id')
        if not rid or rid in seen_ids:
            raise Rejected(f'invalid or duplicate rule id {rid!r}')
        seen_ids.add(rid)
        m = (r.get('match') or {}).get('method') or {}
        recv = m.get('receiver') or {}
        sel_key = (
            recv.get('package', ''),
            recv.get('name', ''),
            bool(recv.get('pointer', False)),
            m.get('name', ''),
            m.get('receiverSurface', ''),
        )
        if sel_key in seen_selectors:
            raise Rejected(f'ambiguous selector on rule {rid!r}')
        seen_selectors.add(sel_key)
        if 'produces' in r:
            surf = (r.get('produces') or {}).get('surface', '')
            if not surf or surf in producers_by_surface:
                raise Rejected(f'invalid or duplicate producer surface {surf!r}')
            producers_by_surface[surf] = r
        else:
            terminals_by_id[rid] = r

    selected_ids = list(include_rule_ids)
    if not selected_ids or len(selected_ids) != len(set(selected_ids)):
        raise Rejected('include_rule_ids must be non-empty and unique')

    compact_rules: list[dict] = []
    emitted_producers: set[str] = set()
    included_diag: list[str] = []

    for rid in selected_ids:
        term = terminals_by_id.get(rid)
        if term is None:
            raise Rejected(f'requested terminal rule {rid!r} not found in observed mapping')
        term_guards = _resolve_terminal_static_guards(term)
        start_surface = ((term.get('match') or {}).get('method') or {}).get('receiverSurface', '')
        chain_surfaces = _validate_producer_chain(rules, start_surface)
        for surf in chain_surfaces:
            if surf in emitted_producers:
                continue
            emitted_producers.add(surf)
            prod = producers_by_surface[surf]
            prod_guards = _resolve_producer_static_guards(prod, chains_data)
            compact_rules.append({
                'id': prod['id'],
                'match': {'method': _compact_method_block((prod.get('match') or {}).get('method') or {}, prod_guards)},
                'produces': {'surface': surf},
            })
        compact_rules.append({
            'id': rid,
            'match': {'method': _compact_method_block((term.get('match') or {}).get('method') or {}, term_guards)},
            'condition': {'writes': list((term.get('condition') or {}).get('writes') or [])},
        })
        included_diag.append(rid)

    authored_diag: list[str] = []
    for aid in list(include_authored_rules):
        if aid in seen_ids or aid in included_diag or aid in authored_diag:
            raise Rejected(f'duplicate authored rule id {aid!r}')
        arule = AUTHORED_K8S_WATCH_RULES.get(aid)
        if arule is None:
            raise Rejected(f'unknown authored rule {aid!r}')
        start_surface = ((arule.get('match') or {}).get('method') or {}).get('receiverSurface', '')
        chain_surfaces = _validate_producer_chain(rules, start_surface)
        for surf in chain_surfaces:
            if surf in emitted_producers:
                continue
            emitted_producers.add(surf)
            prod = producers_by_surface[surf]
            prod_guards = _resolve_producer_static_guards(prod, chains_data)
            compact_rules.append({
                'id': prod['id'],
                'match': {'method': _compact_method_block((prod.get('match') or {}).get('method') or {}, prod_guards)},
                'produces': {'surface': surf},
            })
        compact_rules.append(copy.deepcopy(arule))
        authored_diag.append(aid)

    excluded_diag = []
    included_set = set(included_diag)
    for rid, term in terminals_by_id.items():
        if rid in included_set:
            continue
        reason = term.get('unsupportedReason') or term.get('incompleteReason')
        if not reason:
            try:
                _resolve_terminal_static_guards(term)
                reason = 'not_selected_in_bounded_static_slice'
            except Rejected as exc:
                reason = str(exc)
        excluded_diag.append({'id': rid, 'status': term.get('status', ''), 'reason': reason})

    compact_doc = {
        'apiVersion': 'runtimeconditions.io/sdk-mapping/v1alpha1',
        'kind': 'RuntimeConditionsSDKMapping',
        'metadata': dict(observed_mapping.get('metadata') or {'name': 'client-go.kubernetes-api', 'version': '0.1.0'}),
        'sdk': dict(observed_mapping.get('sdk') or {}),
        'extension': dict(observed_mapping.get('extension') or {}),
        'rules': compact_rules,
    }
    diag_doc = {
        'sourceTerminalRulesTotal': len(terminals_by_id),
        'includedRules': included_diag,
        'authoredRules': authored_diag,
        'excludedRules': excluded_diag,
    }
    return compact_doc, diag_doc


def _atomic_write_text(path, content: str) -> None:
    import os
    import tempfile

    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(dir=path.parent, prefix='.tmp-', suffix=path.suffix)
    try:
        with os.fdopen(fd, 'w', encoding='utf-8', newline='\n') as handle:
            handle.write(content)
        os.replace(tmp_name, path)
    except Exception:
        if os.path.exists(tmp_name):
            os.unlink(tmp_name)
        raise


def main(argv: list[str] | None = None) -> int:
    import argparse
    import json
    from pathlib import Path
    import yaml

    root = Path(__file__).resolve().parent
    parser = argparse.ArgumentParser(description='Emit RuntimeConditionsSDKMapping from verified SDK observations.')
    parser.add_argument('--cases', type=Path, default=root / 'results' / 'cases.json')
    parser.add_argument('--chains', type=Path, default=root / 'results' / 'chains.json')
    parser.add_argument(
        '--experiment-results',
        type=Path,
        default=root / 'results' / 'optional-query-verification' / 'full' / 'experiment-results.json',
    )
    parser.add_argument('--openapi', type=Path, default=root / '.cache' / 'core-v1.json')
    parser.add_argument('--out-mapping', type=Path, default=root / 'results' / 'observed-sdk-mapping.yaml')
    parser.add_argument('--out-provenance', type=Path, default=root / 'results' / 'observed-sdk-provenance.json')
    parser.add_argument('--out-compact', type=Path, default=None)
    parser.add_argument('--out-projection-diag', type=Path, default=None)
    parser.add_argument('--include-rule', action='append', dest='include_rules', default=None)
    parser.add_argument('--include-authored-watch', action='store_true', default=False)
    args = parser.parse_args(argv)

    stale_targets = [args.out_mapping, args.out_provenance]
    if args.out_compact is not None:
        stale_targets = [args.out_compact] + ([args.out_projection_diag] if args.out_projection_diag else [])

    try:
        chains = json.loads(args.chains.read_text(encoding='utf-8'))
        if args.out_compact is not None:
            observed_mapping = yaml.safe_load(args.out_mapping.read_text(encoding='utf-8'))
            selected = tuple(args.include_rules) if args.include_rules else DEFAULT_STATIC_COMPACT_RULES
            authored = ('pods-watch',) if args.include_authored_watch else ()
            compact_doc, diag_doc = project_compact_sdk_mapping(
                observed_mapping,
                chains_data=chains,
                include_rule_ids=selected,
                include_authored_rules=authored,
            )
            _atomic_write_text(args.out_compact, dump_yaml(compact_doc) + '\n')
            if args.out_projection_diag is not None:
                _atomic_write_text(args.out_projection_diag, json.dumps(diag_doc, indent=2) + '\n')
        else:
            manifest = json.loads(args.cases.read_text(encoding='utf-8'))
            experiment_results = json.loads(args.experiment_results.read_text(encoding='utf-8'))
            openapi_doc = json.loads(args.openapi.read_text(encoding='utf-8')) if args.openapi.exists() else None
            mapping, provenance = build_observed_sdk_mapping(manifest, chains, experiment_results, openapi_document=openapi_doc)
            _atomic_write_text(args.out_mapping, dump_yaml(mapping) + '\n')
            _atomic_write_text(args.out_provenance, json.dumps(provenance, indent=2) + '\n')
    except Exception:
        for stale in stale_targets:
            if stale is not None and stale.exists():
                stale.unlink()
        raise
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
