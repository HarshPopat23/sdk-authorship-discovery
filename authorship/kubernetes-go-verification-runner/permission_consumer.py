"""Isolated permission-derivation prototype consuming only a generic api/http Condition and OpenAPI doc."""
from __future__ import annotations

import re
from typing import Any

_HTTP_METHODS = frozenset({'get', 'post', 'put', 'delete', 'patch', 'head', 'options', 'trace'})


def _lookup_openapi_operation(
    openapi_document: dict[str, Any],
    method: str,
    path_template: str,
) -> tuple[dict[str, Any] | None, dict[str, Any] | None]:
    paths = openapi_document.get('paths')
    if not isinstance(paths, dict):
        return None, None
    path_item = paths.get(path_template)
    if not isinstance(path_item, dict):
        return None, None
    op = path_item.get(method.lower())
    if not isinstance(op, dict):
        return path_item, None
    return path_item, op


def _collect_parameters(path_item: dict[str, Any], operation: dict[str, Any]) -> list[dict[str, Any]]:
    params: list[dict[str, Any]] = []
    for source in (path_item.get('parameters'), operation.get('parameters')):
        if isinstance(source, list):
            for entry in source:
                if isinstance(entry, dict):
                    params.append(entry)
    return params


def derive_permissions(condition: dict[str, Any], openapi_document: dict[str, Any]) -> dict[str, Any]:
    """Derive Kubernetes permission diagnosis from ONLY (condition, openapi_document).

    Deliberately ignores condition['name'] and any external runtime/capture files.
    Never defaults an unresolved List/Watch distinction to 'list', never grants both,
    and never emits an actionable Role or RoleBinding when required parameters are missing.
    """
    if not isinstance(condition, dict) or not isinstance(openapi_document, dict):
        return {
            'status': 'invalid_input',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': ['condition and openapi_document must be JSON/YAML objects'],
            'explanation': 'Invalid input types.',
            'evidenceReferences': [],
        }

    if condition.get('kind') != 'api':
        return {
            'status': 'unsupported',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': [],
            'explanation': f"Unsupported condition kind {condition.get('kind')!r}; expected 'api'.",
            'evidenceReferences': [],
        }

    iface = condition.get('interface')
    if not isinstance(iface, dict) or iface.get('type') != 'http':
        return {
            'status': 'unsupported',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': [],
            'explanation': 'Unsupported interface type; expected http.',
            'evidenceReferences': [],
        }

    spec = iface.get('spec')
    if not isinstance(spec, dict) or spec.get('format') != 'openapi' or not isinstance(spec.get('uri'), str) or not spec['uri']:
        return {
            'status': 'invalid_input',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': ['interface.spec.format=openapi and non-empty interface.spec.uri are required'],
            'explanation': 'Missing or invalid OpenAPI spec reference on Condition.',
            'evidenceReferences': [],
        }

    operations = iface.get('operations')
    if not isinstance(operations, list) or len(operations) != 1:
        return {
            'status': 'invalid_input' if not isinstance(operations, list) or not operations else 'unsupported',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': ['Expected exactly one operation in interface.operations for this prototype'],
            'explanation': 'Prototype evaluates single-operation generic api/http Conditions.',
            'evidenceReferences': [],
        }

    op_entry = operations[0]
    if not isinstance(op_entry, dict):
        return {
            'status': 'invalid_input',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': ['Operation entry must be an object with method and path'],
            'explanation': 'Malformed operation entry.',
            'evidenceReferences': [],
        }

    method = str(op_entry.get('method', '')).upper()
    path_template = op_entry.get('path')
    if method.lower() not in _HTTP_METHODS or not isinstance(path_template, str) or not path_template.startswith('/'):
        return {
            'status': 'invalid_input',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': ['Valid HTTP method and path template starting with "/" are required'],
            'explanation': 'Malformed operation method or path.',
            'evidenceReferences': [],
        }

    path_item, openapi_op = _lookup_openapi_operation(openapi_document, method, path_template)
    if path_item is None or openapi_op is None:
        return {
            'status': 'unsupported',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': [],
            'explanation': f'Operation {method} {path_template} not found in referenced OpenAPI document.',
            'evidenceReferences': [],
        }

    gvk = openapi_op.get('x-kubernetes-group-version-kind')
    core_collection_match = re.fullmatch(r'/api/v1/namespaces/\{([^{}]+)\}/([a-z0-9-]+)', path_template)
    if not isinstance(gvk, dict) or core_collection_match is None or method != 'GET':
        return {
            'status': 'unsupported',
            'k8sInterpretation': False,
            'candidateVerbs': [],
            'actionablePolicy': None,
            'missingInformation': [],
            'explanation': (
                f'Prototype only interprets Kubernetes namespaced core/v1 collection GET operations '
                f'with x-kubernetes-group-version-kind; {method} {path_template} is outside scope.'
            ),
            'evidenceReferences': [f'openapi:paths.{path_template}.{method.lower()}'],
        }

    ns_param_name, resource = core_collection_match.group(1), core_collection_match.group(2)
    api_group = str(gvk.get('group', ''))
    api_version = str(gvk.get('version', 'v1'))
    params = _collect_parameters(path_item, openapi_op)
    watch_param = next(
        (p for p in params if p.get('in') == 'query' and p.get('name') == 'watch'),
        None,
    )

    # Even if OpenAPI defines x-kubernetes-action="list" and an optional query param "watch",
    # the generic api/http Condition does not carry which query parameter values the workload selected.
    if watch_param is not None:
        return {
            'status': 'ambiguous',
            'k8sInterpretation': True,
            'apiGroup': api_group,
            'apiVersion': api_version,
            'resource': resource,
            'scope': 'namespaced',
            'candidateVerbs': ['list', 'watch'],
            'actionablePolicy': None,
            'missingInformation': [
                'Selected runtime value of query parameter "watch" (optional in OpenAPI; determines Kubernetes verb "list" vs "watch")',
                f'Concrete target namespace (path carries template "{{{ns_param_name}}}" only)',
            ],
            'explanation': (
                f'Kubernetes-specific interpretation: {method} {path_template} maps to resource "{resource}" '
                f'(group="{api_group}", version="{api_version}"), but the referenced OpenAPI operation declares '
                f'an optional "watch" query parameter (required={bool(watch_param.get("required", False))}) and the '
                f'generic api/http Condition does not record whether the workload sent watch=true or omitted watch. '
                f'An x-kubernetes-action marker ("{openapi_op.get("x-kubernetes-action", "")}") cannot resolve this '
                f'because k8s.io/apiserver RequestInfo changes Verb from "list" to "watch" based on the live query.'
            ),
            'evidenceReferences': [
                f'openapi:paths.{path_template}.{method.lower()}',
                f'openapi:paths.{path_template}.{method.lower()}.parameters[name=watch]',
                'k8s.io/apiserver/pkg/endpoints/request/requestinfo.go:NewRequestInfo',
            ],
        }

    return {
        'status': 'unsupported',
        'k8sInterpretation': True,
        'apiGroup': api_group,
        'apiVersion': api_version,
        'resource': resource,
        'scope': 'namespaced',
        'candidateVerbs': [],
        'actionablePolicy': None,
        'missingInformation': ['Expected watch query parameter definition missing from OpenAPI operation'],
        'explanation': f'OpenAPI operation {method} {path_template} lacks watch parameter metadata.',
        'evidenceReferences': [f'openapi:paths.{path_template}.{method.lower()}'],
    }
