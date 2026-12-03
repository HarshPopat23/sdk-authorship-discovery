"""Bounded coverage study for common-integrations api/http Conditions."""
from __future__ import annotations

import argparse
from contextlib import contextmanager
import copy
from dataclasses import dataclass
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import tempfile
from typing import Any, Callable
import urllib.error
import urllib.parse
import urllib.request

from jsonschema import Draft202012Validator, ValidationError
import yaml

from evidence import HTTP_METHODS, Rejected, dump_yaml, match_openapi, verify_observation
from experiment_common_integrations import (
    COMMON_EXT_ID,
    K8S_EXT_ID,
    emit_generic_profile,
    emit_k8s_profile,
    load_pinned_schemas,
    recover_k8s_semantics_from_openapi,
    validate_profile,
)
from mockspec import build_mock_documents, validate_against_openapi_schema
import prepare
import verify

ROOT = Path(__file__).resolve().parent
DEFAULT_OUT_DIR = ROOT / 'results' / 'coverage-study'

A_STATUSES = frozenset({
    'generated_and_correlated',
    'handwritten_and_correlated',
    'raw_http_correlated',
    'static_spec_validated',
    'generation_unsupported',
    'expected_rejection',
    'unexpected_failure',
    'environment_blocked',
    'not_run',
})
B_STATUSES = frozenset({
    'represented_directly',
    'represented_via_referenced_spec',
    'partially_represented',
    'representation_collision',
    'rejected_input',
    'not_assessed',
    'inconclusive',
})
C_STATUSES = frozenset({
    'demonstrated_by_adapter',
    'adapter_not_exercised',
    'inconclusive',
})
INVOCATION_ORIGINS = frozenset({
    'generated_real_sdk',
    'handwritten_real_sdk',
    'generated_synthetic_sdk',
    'raw_http_synthetic',
})
BACKENDS = frozenset({
    'microcks',
    'controlled_local_server',
    'none_discovery_only',
    'none_openapi_only',
    'not_run',
})
CONTROL_KINDS = frozenset({
    'positive_or_gap_probe',
    'expected_negative_control',
})

SYNTHETIC_OPENAPI_URI = 'https://example.invalid/specs/bounded-coverage/v1/openapi.json'
PINNED_EXTERNAL_ITEM_URI = 'https://example.com/pinned/item.json'


@dataclass(frozen=True)
class MatrixCase:
    id: str
    category: str
    sdk_spec_source: str
    operation: str
    variation: str
    workload_requirement: str
    expected_observations: str
    expected_representation_limits: str
    expected_a: str
    expected_b: str
    expected_c: str
    collision_group: str = ''

    def to_manifest_dict(self) -> dict[str, Any]:
        return {
            'id': self.id,
            'category': self.category,
            'sdkSpecSource': self.sdk_spec_source,
            'operation': self.operation,
            'variation': self.variation,
            'workloadRequirement': self.workload_requirement,
            'expectedObservations': self.expected_observations,
            'expectedRepresentationLimits': self.expected_representation_limits,
            'expectedA': self.expected_a,
            'expectedB': self.expected_b,
            'expectedC': self.expected_c,
            'collisionGroup': self.collision_group or None,
        }


MATRIX_CASES: tuple[MatrixCase, ...] = (
    # 1. HTTP Operations
    MatrixCase(
        id='http-get-pods-list',
        category='http_operations',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='GET /api/v1/namespaces/{namespace}/pods',
        variation='CoreV1().Pods(ns).List via Microcks',
        workload_requirement='List namespaced Pods',
        expected_observations='1 HTTP GET span correlated to OpenAPI template',
        expected_representation_limits='HTTP method+path preserved; K8s verb/scope/GVK absent from Condition',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-post-configmaps-create',
        category='http_operations',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='POST /api/v1/namespaces/{namespace}/configmaps',
        variation='CoreV1().ConfigMaps(ns).Create via Microcks',
        workload_requirement='Create namespaced ConfigMap',
        expected_observations='1 HTTP POST span correlated to OpenAPI template',
        expected_representation_limits='HTTP method+path preserved; K8s verb/scope/GVK absent from Condition',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-put-configmaps-replace',
        category='http_operations',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='PUT /api/v1/namespaces/{namespace}/configmaps/{name}',
        variation='CoreV1().ConfigMaps(ns).Update via Microcks',
        workload_requirement='Replace namespaced ConfigMap',
        expected_observations='1 HTTP PUT span correlated to OpenAPI template',
        expected_representation_limits='HTTP method+path preserved; K8s update verb absent from Condition',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-patch-configmaps-patch',
        category='http_operations',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='PATCH /api/v1/namespaces/{namespace}/configmaps/{name}',
        variation='CoreV1().ConfigMaps(ns).Patch via Microcks',
        workload_requirement='Patch namespaced ConfigMap with strategic-merge-patch Content-Type',
        expected_observations='1 HTTP PATCH span correlated to OpenAPI template',
        expected_representation_limits='Content-Type patch media type requirement is not in Condition',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-delete-configmaps-delete',
        category='http_operations',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='DELETE /api/v1/namespaces/{namespace}/configmaps/{name}',
        variation='CoreV1().ConfigMaps(ns).Delete via Microcks',
        workload_requirement='Delete namespaced ConfigMap',
        expected_observations='1 HTTP DELETE span correlated to OpenAPI template',
        expected_representation_limits='HTTP method+path preserved; K8s delete verb absent from Condition',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-head-item-exists',
        category='http_operations',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='HEAD /items/{itemId}',
        variation='HEAD existence probe with empty response body',
        workload_requirement='Verify item existence without downloading payload',
        expected_observations='1 HTTP HEAD span with 200 and 0-byte body',
        expected_representation_limits='HEAD is accepted by common-integrations v1alpha4 enum',
        expected_a='raw_http_correlated',
        expected_b='represented_directly',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-options-cors-preflight',
        category='http_operations',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='OPTIONS /items/{itemId}',
        variation='OPTIONS preflight/capability discovery returning Allow header',
        workload_requirement='Query allowed HTTP methods for item resource',
        expected_observations='1 HTTP OPTIONS span with 204 and Allow header',
        expected_representation_limits='OPTIONS is accepted by common-integrations v1alpha4 enum',
        expected_a='raw_http_correlated',
        expected_b='represented_directly',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='http-trace-synthetic',
        category='http_operations',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3 (synthetic local-only)',
        operation='TRACE /items/{itemId}',
        variation='Local-only synthetic HTTP TRACE request',
        workload_requirement='Echo diagnostic TRACE request against local mock',
        expected_observations='1 HTTP TRACE span with 200 message/http; schema check tests v1alpha4 enum',
        expected_representation_limits='TRACE is supported in OpenAPI 3.0.3 and v1alpha4 enum only if listed',
        expected_a='raw_http_correlated',
        expected_b='represented_directly',
        expected_c='adapter_not_exercised',
    ),

    # 2. Parameters & Workload Constraints (+ paired collision tests)
    MatrixCase(
        id='param-path-required',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /tenants/{tenantId}/items/{itemId}',
        variation='Multiple required path parameters',
        workload_requirement='Require tenantId and itemId path segments',
        expected_observations='GET /tenants/acme/items/42 correlated to /tenants/{tenantId}/items/{itemId}',
        expected_representation_limits='Path template is preserved; concrete tenantId constraint is not',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='param-query-required-limit',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /items',
        variation='Required query parameter limit=25',
        workload_requirement='Workload requires query param limit=25',
        expected_observations='GET /items?limit=25 correlated to /items',
        expected_representation_limits='Query param requirement dropped in api/http Condition',
        expected_a='raw_http_correlated',
        expected_b='representation_collision',
        expected_c='adapter_not_exercised',
        collision_group='query-items-collision',
    ),
    MatrixCase(
        id='param-query-collision-filter',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /items',
        variation='Different query constraint filter=active&sort=desc on same method+path',
        workload_requirement='Workload requires query params filter=active&sort=desc',
        expected_observations='GET /items?filter=active&sort=desc emits identical Condition to limit=25',
        expected_representation_limits='Two distinct query requirements collapse to identical {GET, /items}',
        expected_a='raw_http_correlated',
        expected_b='representation_collision',
        expected_c='adapter_not_exercised',
        collision_group='query-items-collision',
    ),
    MatrixCase(
        id='param-query-repeated-tags',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /search',
        variation='Repeated query param tag=a&tag=b (style=form, explode=true)',
        workload_requirement='Send multi-value array query parameter with explode=true',
        expected_observations='GET /search?tag=a&tag=b correlated to /search',
        expected_representation_limits='Query serialization style=form, explode=true is defined in referenced OpenAPI spec',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='param-header-required-idempotency',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='POST /orders',
        variation='Required headers Idempotency-Key + X-Tenant=alpha',
        workload_requirement='Workload requires Idempotency-Key and X-Tenant=alpha headers',
        expected_observations='POST /orders with headers correlated to /orders',
        expected_representation_limits='Header requirements dropped in api/http Condition',
        expected_a='raw_http_correlated',
        expected_b='representation_collision',
        expected_c='adapter_not_exercised',
        collision_group='header-orders-collision',
    ),
    MatrixCase(
        id='param-header-collision-audit',
        category='parameters_constraints',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='POST /orders',
        variation='Different required headers X-Tenant=beta + X-Audit-Mode=strict',
        workload_requirement='Workload requires X-Tenant=beta and X-Audit-Mode=strict',
        expected_observations='POST /orders with audit headers emits identical Condition to idempotency case',
        expected_representation_limits='Distinct header contracts collapse to identical {POST, /orders}',
        expected_a='raw_http_correlated',
        expected_b='representation_collision',
        expected_c='adapter_not_exercised',
        collision_group='header-orders-collision',
    ),

    # 3. Bodies & Responses
    MatrixCase(
        id='body-json-required-props',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='POST /orders',
        variation='JSON request body + 201 JSON response validated against OpenAPI schema',
        workload_requirement='Send required orderItem/quantity fields and decode orderId/status',
        expected_observations='POST /orders returns 201 JSON passing schema validation',
        expected_representation_limits='Schema properties live in referenced OpenAPI spec, not inline Condition',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='body-empty-204',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='DELETE /orders/{orderId}',
        variation='204 No Content empty response body',
        workload_requirement='Delete order and accept empty 204 body',
        expected_observations='DELETE /orders/ord-1 returns 204 with 0 bytes',
        expected_representation_limits='Status code 204 expectation lives in OpenAPI spec, not Condition',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='body-documented-404',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /orders/{orderId}',
        variation='Documented 404 JSON error response',
        workload_requirement='Handle documented 404 error schema cleanly',
        expected_observations='GET /orders/missing returns 404 matching OpenAPI 404 schema',
        expected_representation_limits='Condition does not distinguish required vs tolerated status codes',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='body-malformed-200',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /items-malformed',
        variation='HTTP 200 transport success with invalid JSON body',
        workload_requirement='Detect malformed 200 JSON payload separately from transport status',
        expected_observations='Transport HTTP 200 succeeded and matched /items-malformed, while JSON decode failed',
        expected_representation_limits='Condition only records operation, not payload validity failure',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='body-multipart-upload',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='POST /uploads',
        variation='multipart/form-data upload with boundary and file+metadata parts',
        workload_requirement='Upload binary part and metadata via multipart/form-data',
        expected_observations='POST /uploads with multipart boundary returns 201 JSON',
        expected_representation_limits='Media-type/multipart boundary requirement lives only in OpenAPI spec',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='body-binary-download',
        category='bodies_responses',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /artifacts/{artifactId}/bundle',
        variation='application/octet-stream binary response',
        workload_requirement='Download exact binary artifact bytes without JSON decoding',
        expected_observations='GET /artifacts/art-1/bundle returns 200 octet-stream with exact bytes',
        expected_representation_limits='Content-Type octet-stream requirement lives only in OpenAPI spec',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),

    # 4. Behaviour (Multi-request, Async, Streaming)
    MatrixCase(
        id='behavior-pagination-multirequest',
        category='behavior_patterns',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /events (2 paginated requests in 1 call)',
        variation='Cursor pagination across 2 sequential GET requests in single invocation',
        workload_requirement='Fetch all pages using nextCursor until null',
        expected_observations='2 HTTP GET spans captured for 1 SDK call, deduplicated to 1 operation',
        expected_representation_limits='Pagination cursor loop & multi-page expectation lost in Condition',
        expected_a='raw_http_correlated',
        expected_b='partially_represented',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='behavior-async-202-poll',
        category='behavior_patterns',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='POST /jobs + GET /jobs/{jobId}',
        variation='202 Accepted with Location header followed by polling GET',
        workload_requirement='Start async job and poll until status=succeeded',
        expected_observations='2 spans captured (POST /jobs -> 202, GET /jobs/{jobId} -> 200)',
        expected_representation_limits='Ordering/dependency between POST 202 and poll GET is lost',
        expected_a='raw_http_correlated',
        expected_b='partially_represented',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='behavior-sse-stream-bounded',
        category='behavior_patterns',
        sdk_spec_source='Controlled local HTTP mock + OpenAPI 3.0.3',
        operation='GET /events/stream',
        variation='Bounded text/event-stream (2 SSE frames + clean close)',
        workload_requirement='Consume SSE stream with bounded read and close',
        expected_observations='1 GET span receiving 2 SSE events and closing cleanly',
        expected_representation_limits='Long-lived streaming/SSE semantics absent from api/http Condition',
        expected_a='raw_http_correlated',
        expected_b='partially_represented',
        expected_c='adapter_not_exercised',
    ),

    # 5. Kubernetes Semantic Distinctions
    MatrixCase(
        id='k8s-list-vs-watch-pair',
        category='k8s_semantics',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='GET /api/v1/namespaces/{namespace}/pods (?watch=true vs list)',
        variation='Paired List vs Watch query parameter on identical HTTP method+path',
        workload_requirement='Distinguish RBAC verb list vs RBAC verb watch',
        expected_observations='Both produce identical generic api/http {GET, /api/v1/namespaces/{namespace}/pods}',
        expected_representation_limits='RBAC verb watch vs list collides completely in api/http Condition',
        expected_a='generated_and_correlated',
        expected_b='representation_collision',
        expected_c='adapter_not_exercised',
        collision_group='k8s-list-watch-collision',
    ),
    MatrixCase(
        id='k8s-namespaced-vs-all-namespaces',
        category='k8s_semantics',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='GET /api/v1/namespaces/{namespace}/pods vs GET /api/v1/pods',
        variation='Namespaced path vs cluster-wide all_namespaces path',
        workload_requirement='Distinguish Role (namespaced) vs ClusterRole (all_namespaces)',
        expected_observations='Distinct HTTP paths preserved in generic Condition',
        expected_representation_limits='Path differs, but explicit scope/namespace binding is absent',
        expected_a='generated_and_correlated',
        expected_b='partially_represented',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='k8s-cluster-scoped-namespaces',
        category='k8s_semantics',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='GET /api/v1/namespaces',
        variation='Cluster-scoped Namespaces().List via Microcks',
        workload_requirement='List cluster-scoped Namespace resources',
        expected_observations='1 GET /api/v1/namespaces span correlated',
        expected_representation_limits='Cluster scope requires OpenAPI x-k8s/path interpretation',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='k8s-subresource-pods-status',
        category='k8s_semantics',
        sdk_spec_source='k8s.io/client-go + pinned k8s OpenAPI',
        operation='PUT /api/v1/namespaces/{namespace}/pods/{name}/status',
        variation='Pods(ns).UpdateStatus subresource call via Microcks',
        workload_requirement='Grant RBAC permission on pods/status subresource only',
        expected_observations='1 PUT /api/v1/namespaces/{namespace}/pods/{name}/status span correlated',
        expected_representation_limits='Path preserves /status and referenced OpenAPI spec defines the subresource operation',
        expected_a='generated_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),

    # 6. OpenAPI Variations
    MatrixCase(
        id='openapi-missing-operationid',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3',
        operation='GET /ping',
        variation='Valid OpenAPI 3.0.3 operation without operationId',
        workload_requirement='Match {method, path} even when operationId is omitted',
        expected_observations='match_openapi resolves /ping with operationId=None',
        expected_representation_limits='api/http Condition does not require operationId',
        expected_a='raw_http_correlated',
        expected_b='represented_directly',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-duplicate-operationid-reject',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3 (negative test)',
        operation='GET /a + GET /b (duplicate operationId=dupOp)',
        variation='Duplicate operationId across two operations',
        workload_requirement='Reject invalid OpenAPI specs with duplicate operationIds',
        expected_observations='Strict OpenAPI validator raises Rejected on duplicate operationId',
        expected_representation_limits='Rejected invalid OpenAPI input; no Condition emitted',
        expected_a='expected_rejection',
        expected_b='rejected_input',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-local-ref',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3',
        operation='GET /ref-local',
        variation='Local #/components/schemas/Item $ref resolution',
        workload_requirement='Resolve local JSON Pointer $ref during response validation',
        expected_observations='Local $ref resolves and validates 200 response',
        expected_representation_limits='Resolved schema lives in OpenAPI spec',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-pinned-relative-ref',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3 + pinned relative file',
        operation='GET /ref-relative',
        variation='Pinned relative ./schemas/item.json#/Item $ref (no network)',
        workload_requirement='Resolve relative $ref strictly from pinned local registry',
        expected_observations='Pinned relative $ref resolves deterministically offline',
        expected_representation_limits='External relative $ref must stay pinned for reproducibility',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-pinned-absolute-ref',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3 + pinned SHA-256 registry',
        operation='GET /ref-absolute',
        variation='Pinned https://example.com/pinned/item.json#/Item $ref (offline cache only)',
        workload_requirement='Resolve absolute HTTPS $ref from pinned local cache without network',
        expected_observations='Pinned absolute $ref resolves offline; unpinned HTTPS URLs rejected',
        expected_representation_limits='Unpinned remote $ref violates immutable spec URI requirement',
        expected_a='raw_http_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-cyclic-missing-ref-reject',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3 (negative test)',
        operation='GET /ref-invalid',
        variation='Cyclic $ref (A->B->A) and missing $ref (#/components/schemas/Missing)',
        workload_requirement='Reject cyclic and dangling $ref cleanly without infinite recursion',
        expected_observations='Both cyclic and missing $ref raise Rejected cleanly',
        expected_representation_limits='Rejected invalid OpenAPI input; no Condition emitted',
        expected_a='expected_rejection',
        expected_b='rejected_input',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='openapi-303-vs-310-dialect',
        category='openapi_variations',
        sdk_spec_source='Local synthetic OpenAPI 3.0.3 + OpenAPI 3.1.0',
        operation='GET /dialect-303 vs GET /dialect-310',
        variation='OpenAPI 3.0.3 nullable:true vs OpenAPI 3.1.0 type:[string,null] (Draft 2020-12)',
        workload_requirement='Validate 3.0.3 and 3.1.0 payloads with dialect-appropriate rules',
        expected_observations='Both dialects validate {"value": null} accurately under their own rules',
        expected_representation_limits='Condition spec.format=openapi does not distinguish 3.0 vs 3.1',
        expected_a='static_spec_validated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),

    # 7. Real Non-Kubernetes Go SDK Probe
    MatrixCase(
        id='nonk8s-gogithub-discovery-probe',
        category='non_k8s_sdk',
        sdk_spec_source='github.com/google/go-github/v69/github@v69.2.0',
        operation='DiscoverPlanFromSDK(github.com/google/go-github/v69/github)',
        variation='Run automatic Go SDK discovery against real go-github',
        workload_requirement='Test whether existing Go SDK discovery/generator works beyond client-go',
        expected_observations='DiscoverPlanFromSDK fails with no HTTP transport config struct found (Host+WrapTransport)',
        expected_representation_limits='Not assessed for Condition representation because automatic generator emitted no call',
        expected_a='generation_unsupported',
        expected_b='not_assessed',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='nonk8s-gogithub-handwritten-get',
        category='non_k8s_sdk',
        sdk_spec_source='github.com/google/go-github/v69/github@v69.2.0 + local httptest.Server',
        operation='GET /repos/{owner}/{repo} (RepositoriesService.Get)',
        variation='Handwritten real go-github Repositories.Get call against controlled local httptest.Server',
        workload_requirement='Verify api/http Condition can represent a non-Kubernetes SDK operation once invoked',
        expected_observations='Handwritten go-github call returns 200 and correlates to GET /repos/{owner}/{repo}',
        expected_representation_limits='api/http Condition represents the operation, though discovery/generation is manual',
        expected_a='handwritten_and_correlated',
        expected_b='represented_via_referenced_spec',
        expected_c='adapter_not_exercised',
    ),
    MatrixCase(
        id='nonk8s-synthetic-sdk-discovery-reject',
        category='non_k8s_sdk',
        sdk_spec_source='Synthetic Go *http.Client SDK fixture (TestNonK8sSDKDiscoveryUnsupported)',
        operation='DiscoverPlanFromSDK(example.com/nonk8ssdk)',
        variation='Offline synthetic *http.Client + 3-result (*Repo, *Response, error) fixture',
        workload_requirement='Verify offline regression guard for non-client-go SDK discovery rejection',
        expected_observations='DiscoverPlanFromSDK rejects synthetic fixture with no HTTP transport config struct found',
        expected_representation_limits='Not assessed for Condition representation because discovery rejected synthetic fixture',
        expected_a='generation_unsupported',
        expected_b='not_assessed',
        expected_c='adapter_not_exercised',
    ),
)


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


def resolve_json_pointer(doc: dict[str, Any], pointer: str) -> Any:
    if pointer in ('', '#'):
        return doc
    if not pointer.startswith('#/'):
        raise Rejected(f'unsupported JSON pointer {pointer!r}')
    cur: Any = doc
    for raw_part in pointer[2:].split('/'):
        part = raw_part.replace('~1', '/').replace('~0', '~')
        if not isinstance(cur, dict) or part not in cur:
            raise Rejected(f'missing $ref target {pointer!r}')
        cur = cur[part]
    return cur


def resolve_schema_refs(
    schema: Any,
    root_doc: dict[str, Any],
    *,
    pinned_registry: dict[str, dict[str, Any]] | None = None,
    _seen: frozenset[str] = frozenset(),
) -> Any:
    if isinstance(schema, list):
        return [resolve_schema_refs(item, root_doc, pinned_registry=pinned_registry, _seen=_seen) for item in schema]
    if not isinstance(schema, dict):
        return schema
    if '$ref' in schema:
        ref = schema['$ref']
        if not isinstance(ref, str) or not ref:
            raise Rejected(f'invalid $ref {ref!r}')
        if ref in _seen:
            raise Rejected(f'cyclic $ref detected: {ref}')
        next_seen = _seen | {ref}
        if ref.startswith('#/'):
            target = resolve_json_pointer(root_doc, ref)
            return resolve_schema_refs(target, root_doc, pinned_registry=pinned_registry, _seen=next_seen)
        if '#' in ref:
            doc_uri, pointer = ref.split('#', 1)
            pointer = '#' + pointer
        else:
            doc_uri, pointer = ref, '#'
        if pinned_registry is None or doc_uri not in pinned_registry:
            raise Rejected(f'unpinned or missing external $ref {ref!r}')
        ext_doc = pinned_registry[doc_uri]
        target = resolve_json_pointer(ext_doc, pointer)
        return resolve_schema_refs(target, ext_doc, pinned_registry=pinned_registry, _seen=next_seen)
    return {
        k: resolve_schema_refs(v, root_doc, pinned_registry=pinned_registry, _seen=_seen)
        for k, v in schema.items()
    }


def validate_openapi_document(doc: dict[str, Any]) -> None:
    seen_op_ids: dict[str, str] = {}
    for path, path_item in (doc.get('paths') or {}).items():
        if not isinstance(path_item, dict):
            continue
        for method, operation in path_item.items():
            if method.lower() not in HTTP_METHODS or not isinstance(operation, dict):
                continue
            op_id = operation.get('operationId')
            if op_id is not None:
                if op_id in seen_op_ids:
                    raise Rejected(f'duplicate operationId {op_id!r} on {method.upper()} {path} (already on {seen_op_ids[op_id]})')
                seen_op_ids[op_id] = f'{method.upper()} {path}'


def _normalize_openapi30_nullable(node: Any) -> Any:
    if isinstance(node, list):
        return [_normalize_openapi30_nullable(x) for x in node]
    if not isinstance(node, dict):
        return node
    out = {k: _normalize_openapi30_nullable(v) for k, v in node.items() if k != 'nullable'}
    if node.get('nullable') is True and isinstance(out.get('type'), str):
        out['type'] = [out['type'], 'null']
    return out


def validate_payload_for_dialect(
    payload: Any,
    schema: dict[str, Any],
    doc: dict[str, Any],
    *,
    pinned_registry: dict[str, dict[str, Any]] | None = None,
) -> None:
    resolved = resolve_schema_refs(schema, doc, pinned_registry=pinned_registry)
    openapi_version = str(doc.get('openapi', '3.0.3'))
    if openapi_version.startswith('3.1'):
        try:
            Draft202012Validator(resolved).validate(payload)
        except ValidationError as exc:
            raise Rejected(f'OpenAPI 3.1 schema mismatch: {exc.message}') from exc
        return
    normalized = _normalize_openapi30_nullable(resolved)
    validate_against_openapi_schema(doc, normalized, payload)


def build_synthetic_openapi_doc() -> tuple[dict[str, Any], dict[str, dict[str, Any]]]:
    pinned_registry: dict[str, dict[str, Any]] = {
        './schemas/item.json': {
            'Item': {
                'type': 'object',
                'required': ['id', 'name'],
                'properties': {'id': {'type': 'string'}, 'name': {'type': 'string'}},
            }
        },
        PINNED_EXTERNAL_ITEM_URI: {
            'Item': {
                'type': 'object',
                'required': ['id', 'source'],
                'properties': {'id': {'type': 'string'}, 'source': {'type': 'string'}},
            }
        },
    }
    doc: dict[str, Any] = {
        'openapi': '3.0.3',
        'info': {'title': 'Bounded Coverage Mock API', 'version': '1.0.0'},
        'components': {
            'schemas': {
                'Item': {
                    'type': 'object',
                    'required': ['id', 'name'],
                    'properties': {'id': {'type': 'string'}, 'name': {'type': 'string'}},
                },
                'OrderRequest': {
                    'type': 'object',
                    'required': ['orderItem', 'quantity'],
                    'properties': {
                        'orderItem': {'type': 'string'},
                        'quantity': {'type': 'integer', 'minimum': 1},
                    },
                },
                'OrderResponse': {
                    'type': 'object',
                    'required': ['orderId', 'status'],
                    'properties': {
                        'orderId': {'type': 'string'},
                        'status': {'type': 'string'},
                    },
                },
                'ErrorResponse': {
                    'type': 'object',
                    'required': ['code', 'message'],
                    'properties': {
                        'code': {'type': 'string'},
                        'message': {'type': 'string'},
                    },
                },
            }
        },
        'paths': {
            '/items/{itemId}': {
                'head': {'operationId': 'headItem', 'responses': {'200': {'description': 'ok'}}},
                'options': {'operationId': 'optionsItem', 'responses': {'204': {'description': 'ok'}}},
                'trace': {'operationId': 'traceItem', 'responses': {'200': {'description': 'ok'}}},
            },
            '/tenants/{tenantId}/items/{itemId}': {
                'get': {
                    'operationId': 'getTenantItem',
                    'responses': {
                        '200': {
                            'description': 'ok',
                            'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Item'}}},
                        }
                    },
                }
            },
            '/items': {
                'get': {
                    'operationId': 'listItems',
                    'responses': {'200': {'description': 'ok'}},
                }
            },
            '/search': {
                'get': {
                    'operationId': 'searchItems',
                    'parameters': [{
                        'name': 'tag',
                        'in': 'query',
                        'style': 'form',
                        'explode': True,
                        'schema': {'type': 'array', 'items': {'type': 'string'}},
                    }],
                    'responses': {'200': {'description': 'ok'}},
                }
            },
            '/orders': {
                'post': {
                    'operationId': 'createOrder',
                    'requestBody': {
                        'required': True,
                        'content': {'application/json': {'schema': {'$ref': '#/components/schemas/OrderRequest'}}},
                    },
                    'responses': {
                        '201': {
                            'description': 'created',
                            'content': {'application/json': {'schema': {'$ref': '#/components/schemas/OrderResponse'}}},
                        }
                    },
                }
            },
            '/orders/{orderId}': {
                'delete': {'operationId': 'deleteOrder', 'responses': {'204': {'description': 'deleted'}}},
                'get': {
                    'operationId': 'getOrder',
                    'responses': {
                        '404': {
                            'description': 'missing',
                            'content': {'application/json': {'schema': {'$ref': '#/components/schemas/ErrorResponse'}}},
                        }
                    },
                },
            },
            '/items-malformed': {
                'get': {
                    'operationId': 'listMalformedItems',
                    'responses': {
                        '200': {
                            'description': 'ok',
                            'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Item'}}},
                        }
                    },
                }
            },
            '/uploads': {
                'post': {
                    'operationId': 'uploadMultipart',
                    'responses': {'201': {'description': 'uploaded'}},
                }
            },
            '/artifacts/{artifactId}/bundle': {
                'get': {
                    'operationId': 'downloadBundle',
                    'responses': {'200': {'description': 'binary'}},
                }
            },
            '/events': {
                'get': {'operationId': 'listEvents', 'responses': {'200': {'description': 'page'}}},
            },
            '/jobs': {
                'post': {'operationId': 'startJob', 'responses': {'202': {'description': 'accepted'}}},
            },
            '/jobs/{jobId}': {
                'get': {'operationId': 'getJob', 'responses': {'200': {'description': 'done'}}},
            },
            '/events/stream': {
                'get': {'operationId': 'streamEvents', 'responses': {'200': {'description': 'sse'}}},
            },
            '/ping': {
                'get': {'responses': {'200': {'description': 'ok'}}},
            },
            '/ref-local': {
                'get': {
                    'operationId': 'getRefLocal',
                    'responses': {
                        '200': {
                            'description': 'ok',
                            'content': {'application/json': {'schema': {'$ref': '#/components/schemas/Item'}}},
                        }
                    },
                }
            },
            '/ref-relative': {
                'get': {
                    'operationId': 'getRefRelative',
                    'responses': {
                        '200': {
                            'description': 'ok',
                            'content': {'application/json': {'schema': {'$ref': './schemas/item.json#/Item'}}},
                        }
                    },
                }
            },
            '/ref-absolute': {
                'get': {
                    'operationId': 'getRefAbsolute',
                    'responses': {
                        '200': {
                            'description': 'ok',
                            'content': {'application/json': {'schema': {'$ref': f'{PINNED_EXTERNAL_ITEM_URI}#/Item'}}},
                        }
                    },
                }
            },
            '/repos/{owner}/{repo}': {
                'get': {'operationId': 'getRepository', 'responses': {'200': {'description': 'ok'}}},
            },
        },
    }
    return doc, pinned_registry


@contextmanager
def run_mock_http_server():
    spans: list[dict[str, Any]] = []

    class Handler(BaseHTTPRequestHandler):
        protocol_version = 'HTTP/1.1'

        def log_message(self, format: str, *args: Any) -> None:
            return

        def _handle(self) -> None:
            length = int(self.headers.get('Content-Length') or '0')
            body = self.rfile.read(length) if length > 0 else b''
            parsed = urllib.parse.urlsplit(self.path)
            query = urllib.parse.parse_qs(parsed.query, keep_blank_values=True)
            spans.append({
                'method': self.command.upper(),
                'path': parsed.path,
                'rawQuery': parsed.query,
                'query': query,
                'headers': {k.lower(): v for k, v in self.headers.items()},
                'bodyLen': len(body),
            })

            def send_bytes(status: int, content_type: str | None, payload: bytes, extra: dict[str, str] | None = None) -> None:
                self.send_response(status)
                if content_type:
                    self.send_header('Content-Type', content_type)
                self.send_header('Content-Length', str(len(payload)))
                for k, v in (extra or {}).items():
                    self.send_header(k, v)
                self.end_headers()
                if self.command.upper() != 'HEAD' and payload:
                    self.wfile.write(payload)

            p = parsed.path
            m = self.command.upper()
            if m == 'HEAD' and p == '/items/item-1':
                send_bytes(200, 'application/json', b'')
            elif m == 'OPTIONS' and p == '/items/item-1':
                send_bytes(204, None, b'', {'Allow': 'GET, HEAD, OPTIONS'})
            elif m == 'TRACE' and p == '/items/item-1':
                send_bytes(200, 'message/http', b'TRACE /items/item-1 HTTP/1.1\r\n')
            elif m == 'GET' and p == '/tenants/acme/items/42':
                send_bytes(200, 'application/json', json.dumps({'id': '42', 'name': 'widget'}).encode())
            elif m == 'GET' and p == '/items':
                send_bytes(200, 'application/json', json.dumps({'items': [], 'query': query}).encode())
            elif m == 'GET' and p == '/search':
                send_bytes(200, 'application/json', json.dumps({'tags': query.get('tag', [])}).encode())
            elif m == 'POST' and p == '/orders':
                send_bytes(201, 'application/json', json.dumps({'orderId': 'ord-1', 'status': 'created'}).encode())
            elif m == 'DELETE' and p == '/orders/ord-1':
                send_bytes(204, None, b'')
            elif m == 'GET' and p == '/orders/missing':
                send_bytes(404, 'application/json', json.dumps({'code': 'NOT_FOUND', 'message': 'order missing'}).encode())
            elif m == 'GET' and p == '/items-malformed':
                send_bytes(200, 'application/json', b'{not-json')
            elif m == 'POST' and p == '/uploads':
                ctype = self.headers.get('Content-Type', '')
                if not ctype.startswith('multipart/form-data; boundary=') or b'hello.txt' not in body:
                    send_bytes(400, 'application/json', json.dumps({'code': 'BAD_MULTIPART', 'message': 'invalid'}).encode())
                    return
                send_bytes(201, 'application/json', json.dumps({'uploaded': True}).encode())
            elif m == 'GET' and p == '/artifacts/art-1/bundle':
                send_bytes(200, 'application/octet-stream', b'\x89PNG\r\n\x1a\nRC_BINARY_BUNDLE')
            elif m == 'GET' and p == '/events':
                cursor = (query.get('cursor') or ['p1'])[0]
                if cursor == 'p1':
                    send_bytes(200, 'application/json', json.dumps({'items': [{'id': 'e1'}], 'nextCursor': 'p2'}).encode())
                else:
                    send_bytes(200, 'application/json', json.dumps({'items': [{'id': 'e2'}], 'nextCursor': None}).encode())
            elif m == 'POST' and p == '/jobs':
                send_bytes(202, 'application/json', json.dumps({'jobId': 'job-1', 'status': 'pending'}).encode(), {'Location': '/jobs/job-1'})
            elif m == 'GET' and p == '/jobs/job-1':
                send_bytes(200, 'application/json', json.dumps({'jobId': 'job-1', 'status': 'succeeded'}).encode())
            elif m == 'GET' and p == '/events/stream':
                sse = b'data: {"seq":1}\n\ndata: {"seq":2}\n\n'
                send_bytes(200, 'text/event-stream', sse)
            elif m in ('GET',) and p in ('/ping', '/ref-local', '/ref-relative', '/ref-absolute'):
                if p == '/ref-absolute':
                    send_bytes(200, 'application/json', json.dumps({'id': 'ext-1', 'source': 'pinned'}).encode())
                else:
                    send_bytes(200, 'application/json', json.dumps({'id': 'loc-1', 'name': 'ok'}).encode())
            elif m == 'GET' and p == '/repos/octocat/Hello-World':
                send_bytes(200, 'application/json', json.dumps({'id': 1296269, 'name': 'Hello-World'}).encode())
            elif m == 'PUT' and p == '/rest/rc-kubernetes-core/v1.36.2/api/v1/namespaces/demo/pods/fixture-item/status':
                send_bytes(200, 'application/json', json.dumps({'apiVersion': 'v1', 'kind': 'Pod', 'metadata': {'name': 'fixture-item', 'namespace': 'demo'}}).encode())
            else:
                send_bytes(404, 'application/json', json.dumps({'code': 'UNMATCHED', 'message': p}).encode())

        def do_GET(self) -> None: self._handle()
        def do_POST(self) -> None: self._handle()
        def do_PUT(self) -> None: self._handle()
        def do_PATCH(self) -> None: self._handle()
        def do_DELETE(self) -> None: self._handle()
        def do_HEAD(self) -> None: self._handle()
        def do_OPTIONS(self) -> None: self._handle()
        def do_TRACE(self) -> None: self._handle()

    server = None
    for attempt in range(8):
        try:
            server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
            break
        except PermissionError:
            if attempt == 7:
                raise
    assert server is not None
    import threading
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        host, port = server.server_address
        yield f'http://{host}:{port}', spans
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=2)


def _http_call(
    base_url: str,
    method: str,
    path: str,
    *,
    headers: dict[str, str] | None = None,
    body: bytes | None = None,
) -> tuple[int, dict[str, str], bytes]:
    req = urllib.request.Request(f'{base_url}{path}', data=body, headers=headers or {}, method=method.upper())
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            return resp.status, {k.lower(): v for k, v in resp.headers.items()}, resp.read()
    except urllib.error.HTTPError as exc:
        return exc.code, {k.lower(): v for k, v in exc.headers.items()}, exc.read()


def _generic_condition(spec_uri: str, operations: list[dict[str, str]], schemas: dict[str, dict[str, Any]], cid: str) -> tuple[dict[str, Any], bool, str | None]:
    # Deduplicate (method, path) cleanly while preserving order.
    deduped: list[dict[str, str]] = []
    seen: set[tuple[str, str]] = set()
    for op in operations:
        key = (op['method'], op['path'])
        if key not in seen:
            seen.add(key)
            deduped.append({'method': op['method'], 'path': op['path']})
    profile = {
        'apiVersion': 'runtimeconditions.io/v1alpha1',
        'kind': 'RuntimeConditionsProfile',
        'metadata': {'name': cid},
        'workload': {
            'uri': 'github.com/runtimeconditions/sdk-authorship-discovery/coverage-study',
            'version': 'v0.0.0-study',
        },
        'extensions': [COMMON_EXT_ID],
        'conditions': [
            {
                'name': cid,
                'kind': 'api',
                'interface': {
                    'type': 'http',
                    'spec': {'format': 'openapi', 'uri': spec_uri},
                    'operations': deduped,
                },
            }
        ],
    }
    try:
        validate_profile(profile, schemas['core'], schemas['common'], COMMON_EXT_ID, 'api', 'http')
        return profile, True, None
    except Exception as exc:
        return profile, False, str(exc)


def _record(
    case: MatrixCase,
    *,
    a_status: str,
    b_status: str,
    c_status: str,
    operations: list[dict[str, str]],
    schemas: dict[str, dict[str, Any]],
    spec_uri: str,
    details: dict[str, Any],
    invocation_origin: str = 'raw_http_synthetic',
    backend: str = 'controlled_local_server',
    control_kind: str = 'positive_or_gap_probe',
    request_correlation: str = 'matched',
    http_status: int | None = 200,
    sdk_decode_outcome: str = 'not_applicable_raw_http',
    response_verification: str = 'verified',
) -> dict[str, Any]:
    profile, schema_valid, schema_err = _generic_condition(spec_uri, operations, schemas, case.id) if operations else (None, False, 'no operations emitted')
    if a_status not in A_STATUSES or b_status not in B_STATUSES or c_status not in C_STATUSES:
        raise ValueError(f'invalid status for {case.id}: {a_status}, {b_status}, {c_status}')
    if invocation_origin not in INVOCATION_ORIGINS:
        raise ValueError(f'invalid invocationOrigin for {case.id}: {invocation_origin}')
    if backend not in BACKENDS:
        raise ValueError(f'invalid backend for {case.id}: {backend}')
    if control_kind not in CONTROL_KINDS:
        raise ValueError(f'invalid controlKind for {case.id}: {control_kind}')
    return {
        'id': case.id,
        'category': case.category,
        'invocationOrigin': invocation_origin,
        'backend': backend,
        'controlKind': control_kind,
        'requestCorrelation': request_correlation,
        'httpStatus': http_status,
        'sdkDecodeOutcome': sdk_decode_outcome,
        'responseVerification': response_verification,
        'a_status': a_status,
        'b_status': b_status,
        'c_status': c_status,
        'schemaValid': schema_valid,
        'schemaError': schema_err,
        'collisionGroup': case.collision_group or None,
        'operations': profile['conditions'][0]['interface']['operations'] if profile else [],
        'profile': profile,
        'details': details,
    }


def _match_template(doc: dict[str, Any], method: str, path: str, *, require_operation_id: bool = True) -> str:
    concrete_path = path.split('?', 1)[0]
    if require_operation_id:
        template, _ = match_openapi(doc, method, concrete_path)
        return template
    matches: list[str] = []
    for template, item in doc['paths'].items():
        parts = template.split('/')
        pattern = '/'.join('[^/]+' if re.fullmatch(r'\{[^{}]+\}', part) else re.escape(part) for part in parts)
        if method.lower() in item and re.fullmatch(pattern, concrete_path):
            matches.append(template)
    if len(matches) != 1:
        raise Rejected(f'expected one OpenAPI operation, found {len(matches)}')
    return matches[0]


def _run_microcks_client_go_case(
    case: MatrixCase,
    *,
    runner_bin: Path,
    host: str,
    k8s_doc: dict[str, Any],
    schemas: dict[str, dict[str, Any]],
    rule_id: str,
    extra_watch_check: bool = False,
) -> dict[str, Any]:
    proc = subprocess.run(
        [str(runner_bin), '--host', host, '--service', 'rc-kubernetes-core', '--case', rule_id],
        cwd=str(ROOT),
        capture_output=True,
        text=True,
        timeout=20,
        check=True,
    )
    invocation = json.loads(proc.stdout)
    raw_spans = verify.trace(host, invocation['traceId'])
    spans = verify.normalized_spans(raw_spans)
    obs = verify_observation(invocation, raw_spans, k8s_doc, 'rc-kubernetes-core')
    op = {'method': obs['request']['method'], 'path': obs['pathTemplate']}
    try:
        recovered: dict[str, Any] = recover_k8s_semantics_from_openapi(k8s_doc, op['method'], op['path'])
    except Rejected as exc:
        recovered = {'rejected': str(exc)}
    b_status = case.expected_b
    c_status = case.expected_c
    details: dict[str, Any] = {
        'ruleId': rule_id,
        'sdkMethod': obs['sdkMethod'],
        'spanCount': len(spans),
        'observed': obs,
        'recoveredFromOpenAPI': recovered,
    }
    if extra_watch_check:
        # Compare List (no watch param) vs Watch (?watch=true) against the same OpenAPI matcher.
        watch_template = _match_template(k8s_doc, 'GET', f'{obs["request"]["path"]}?watch=true')
        details['watchPairedComparison'] = {
            'listOperation': op,
            'watchOperation': {'method': 'GET', 'path': watch_template},
            'identicalGenericCondition': op == {'method': 'GET', 'path': watch_template},
            'k8sRbacDifference': 'list vs watch',
        }
    return _record(
        case,
        invocation_origin='generated_real_sdk',
        backend='microcks',
        request_correlation='matched',
        http_status=obs['request']['status'],
        sdk_decode_outcome='succeeded' if obs['sdkSuccess'] else 'failed',
        response_verification='verified' if obs['responseVerified'] else 'failed',
        a_status='generated_and_correlated',
        b_status=b_status,
        c_status=c_status,
        operations=[op],
        schemas=schemas,
        spec_uri=prepare.OPENAPI_URL,
        details=details,
    )


def run_study(host: str | None = None, out_dir: Path = DEFAULT_OUT_DIR) -> dict[str, Any]:
    core_schema, common_ext, k8s_ext = load_pinned_schemas()
    schemas = {'core': core_schema, 'common': common_ext, 'k8s': k8s_ext}
    openapi_path = prepare.prepare(check=True)
    raw_openapi = openapi_path.read_bytes()
    k8s_doc = json.loads(raw_openapi)
    syn_doc, pinned_registry = build_synthetic_openapi_doc()
    validate_openapi_document(syn_doc)

    k8s_prefix = 'k8s.io/client-go/kubernetes/typed/core/v1.'
    k8s_sdk_method_map = {
        'http-get-pods-list': f'{k8s_prefix}PodInterface.List',
        'http-post-configmaps-create': f'{k8s_prefix}ConfigMapInterface.Create',
        'http-put-configmaps-replace': f'{k8s_prefix}ConfigMapInterface.Update',
        'http-patch-configmaps-patch': f'{k8s_prefix}ConfigMapInterface.Patch',
        'http-delete-configmaps-delete': f'{k8s_prefix}ConfigMapInterface.Delete',
        'k8s-list-vs-watch-pair': f'{k8s_prefix}PodInterface.List',
        'k8s-namespaced-vs-all-namespaces': f'{k8s_prefix}PodInterface.List',
        'k8s-cluster-scoped-namespaces': f'{k8s_prefix}NamespaceInterface.List',
        'k8s-subresource-pods-status': f'{k8s_prefix}PodInterface.UpdateStatus',
    }

    runner_bin: Path | None = None
    tmp_runner_dir: tempfile.TemporaryDirectory[str] | None = None
    normalized_host: str | None = None
    rule_by_sdk_method: dict[str, str] = {}
    if host is not None:
        normalized_host = verify.validate_host(host)
        verify.wait_for_microcks(normalized_host)
        mock_docs, _ = build_mock_documents(raw_openapi)
        for name in ('sparse.json', 'examples.json', 'malformed.json'):
            verify.upload(normalized_host, name, mock_docs[name])
        tmp_runner_dir = tempfile.TemporaryDirectory(prefix='rc-coverage-runner-')
        tmp_path = Path(tmp_runner_dir.name)
        gen_go = tmp_path / 'generated_cases.go'
        gen_manifest = tmp_path / 'cases.json'
        gen_chains = tmp_path / 'chains.json'
        go_bin = os.environ.get('GO', 'go')
        subprocess.run(
            [go_bin, 'run', '.', '--openapi', str(openapi_path), '--out-go', str(gen_go), '--out-manifest', str(gen_manifest), '--out-chains', str(gen_chains)],
            cwd=ROOT,
            check=True,
        )
        manifest = json.loads(gen_manifest.read_bytes())
        rule_by_sdk_method = {c['sdkMethod']: c['ruleId'] for c in manifest['cases']}
        binary_name = 'invoke.exe' if os.name == 'nt' else 'invoke'
        runner_bin = tmp_path / binary_name
        subprocess.run([go_bin, 'build', '-mod=readonly', '-o', str(runner_bin), './invoke'], cwd=ROOT, check=True)

    results: list[dict[str, Any]] = []
    try:
        with run_mock_http_server() as (mock_url, spans):
            for case in MATRIX_CASES:
                cid = case.id
                if cid in k8s_sdk_method_map:
                    if normalized_host is None or runner_bin is None:
                        results.append(_record(
                            case,
                            invocation_origin='generated_real_sdk',
                            backend='not_run',
                            request_correlation='not_run',
                            http_status=None,
                            sdk_decode_outcome='not_run',
                            response_verification='not_run',
                            a_status='not_run',
                            b_status='inconclusive',
                            c_status='inconclusive',
                            operations=[],
                            schemas=schemas,
                            spec_uri=prepare.OPENAPI_URL,
                            details={'reason': 'Microcks --host not provided'},
                        ))
                        continue
                    try:
                        target_sdk = k8s_sdk_method_map[cid]
                        rule_id = rule_by_sdk_method[target_sdk]
                        if cid == 'k8s-subresource-pods-status':
                            proc = subprocess.run(
                                [str(runner_bin), '--host', mock_url, '--service', 'rc-kubernetes-core', '--case', rule_id],
                                cwd=str(ROOT),
                                capture_output=True,
                                text=True,
                                timeout=20,
                                check=True,
                            )
                            inv = json.loads(proc.stdout)
                            req0 = inv['requests'][0]
                            concrete = req0['path'].removeprefix('/rest/rc-kubernetes-core/v1.36.2')
                            template = _match_template(k8s_doc, req0['method'], concrete)
                            op = {'method': req0['method'], 'path': template}
                            try:
                                recovered: dict[str, Any] = recover_k8s_semantics_from_openapi(k8s_doc, op['method'], op['path'])
                            except Rejected as exc:
                                recovered = {'rejected': str(exc)}
                            results.append(_record(
                                case,
                                invocation_origin='generated_real_sdk',
                                backend='controlled_local_server',
                                request_correlation='matched',
                                http_status=req0['status'],
                                sdk_decode_outcome='succeeded' if inv.get('sdkSuccess') else 'failed',
                                response_verification='verified' if inv.get('responseVerified') else 'failed',
                                a_status='generated_and_correlated',
                                b_status=case.expected_b,
                                c_status=case.expected_c,
                                operations=[op],
                                schemas=schemas,
                                spec_uri=prepare.OPENAPI_URL,
                                details={'ruleId': rule_id, 'sdkMethod': inv['sdkMethod'], 'httpStatus': req0['status'], 'recoveredFromOpenAPI': recovered, 'note': 'mockspec.py skips subresources on Microcks; exercised via real client-go against local controlled mock'},
                            ))
                            continue
                        rec = _run_microcks_client_go_case(
                            case,
                            runner_bin=runner_bin,
                            host=normalized_host,
                            k8s_doc=k8s_doc,
                            schemas=schemas,
                            rule_id=rule_id,
                            extra_watch_check=(cid == 'k8s-list-vs-watch-pair'),
                        )
                        if cid == 'k8s-namespaced-vs-all-namespaces':
                            all_ns_template = _match_template(k8s_doc, 'GET', '/api/v1/pods')
                            all_ns_op = {'method': 'GET', 'path': all_ns_template}
                            rec = _record(
                                case,
                                invocation_origin='generated_real_sdk',
                                backend='microcks',
                                request_correlation='matched',
                                http_status=rec['httpStatus'],
                                sdk_decode_outcome=rec['sdkDecodeOutcome'],
                                response_verification=rec['responseVerification'],
                                a_status='generated_and_correlated',
                                b_status=case.expected_b,
                                c_status=case.expected_c,
                                operations=rec['operations'] + [all_ns_op],
                                schemas=schemas,
                                spec_uri=prepare.OPENAPI_URL,
                                details={'namespaced': rec['details'], 'allNamespacesOpenAPIOp': all_ns_op},
                            )
                        results.append(rec)
                    except Exception as exc:
                        results.append(_record(
                            case,
                            invocation_origin='generated_real_sdk',
                            backend='microcks',
                            request_correlation='failed',
                            http_status=None,
                            sdk_decode_outcome='failed',
                            response_verification='failed',
                            a_status='unexpected_failure',
                            b_status='inconclusive',
                            c_status='inconclusive',
                            operations=[],
                            schemas=schemas,
                            spec_uri=prepare.OPENAPI_URL,
                            details={'error': str(exc)},
                        ))
                    continue

                start_idx = len(spans)
                if cid == 'http-head-item-exists':
                    st, hdrs, body = _http_call(mock_url, 'HEAD', '/items/item-1')
                    template = _match_template(syn_doc, 'HEAD', '/items/item-1')
                    assert st == 200 and body == b''
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_directly',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'HEAD', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'bodyLen': len(body)},
                    ))
                elif cid == 'http-options-cors-preflight':
                    st, hdrs, body = _http_call(mock_url, 'OPTIONS', '/items/item-1')
                    template = _match_template(syn_doc, 'OPTIONS', '/items/item-1')
                    assert st == 204 and 'GET' in hdrs.get('allow', '')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_directly',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'OPTIONS', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'allow': hdrs.get('allow')},
                    ))
                elif cid == 'http-trace-synthetic':
                    st, hdrs, body = _http_call(mock_url, 'TRACE', '/items/item-1')
                    template = _match_template(syn_doc, 'TRACE', '/items/item-1')
                    assert st == 200
                    # Check whether pinned common-integrations schema accepts TRACE!
                    _, valid, err = _generic_condition(SYNTHETIC_OPENAPI_URI, [{'method': 'TRACE', 'path': template}], schemas, cid)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_directly' if valid else 'not_representable',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'TRACE', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'syntheticLocalOnly': True, 'v1alpha4EnumAccepted': valid, 'schemaErr': err},
                    ))
                elif cid == 'param-path-required':
                    st, _, body = _http_call(mock_url, 'GET', '/tenants/acme/items/42')
                    template = _match_template(syn_doc, 'GET', '/tenants/acme/items/42')
                    validate_payload_for_dialect(json.loads(body), syn_doc['paths'][template]['get']['responses']['200']['content']['application/json']['schema'], syn_doc)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'concretePath': '/tenants/acme/items/42'},
                    ))
                elif cid == 'param-query-required-limit':
                    st, _, _ = _http_call(mock_url, 'GET', '/items?limit=25')
                    template = _match_template(syn_doc, 'GET', '/items?limit=25')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='representation_collision',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'query': 'limit=25'},
                    ))
                elif cid == 'param-query-collision-filter':
                    st, _, _ = _http_call(mock_url, 'GET', '/items?filter=active&sort=desc')
                    template = _match_template(syn_doc, 'GET', '/items?filter=active&sort=desc')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='representation_collision',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'query': 'filter=active&sort=desc'},
                    ))
                elif cid == 'param-query-repeated-tags':
                    st, _, body = _http_call(mock_url, 'GET', '/search?tag=a&tag=b')
                    template = _match_template(syn_doc, 'GET', '/search?tag=a&tag=b')
                    assert json.loads(body)['tags'] == ['a', 'b']
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'observedTags': ['a', 'b'], 'openapiSerialization': 'style=form, explode=true'},
                    ))
                elif cid == 'param-header-required-idempotency':
                    req_body = json.dumps({'orderItem': 'widget', 'quantity': 2}).encode()
                    st, _, _ = _http_call(mock_url, 'POST', '/orders', headers={'Content-Type': 'application/json', 'Idempotency-Key': 'key-123', 'X-Tenant': 'alpha'}, body=req_body)
                    template = _match_template(syn_doc, 'POST', '/orders')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='representation_collision',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'POST', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'headers': {'idempotency-key': 'key-123', 'x-tenant': 'alpha'}},
                    ))
                elif cid == 'param-header-collision-audit':
                    req_body = json.dumps({'orderItem': 'widget', 'quantity': 2}).encode()
                    st, _, _ = _http_call(mock_url, 'POST', '/orders', headers={'Content-Type': 'application/json', 'X-Tenant': 'beta', 'X-Audit-Mode': 'strict'}, body=req_body)
                    template = _match_template(syn_doc, 'POST', '/orders')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='representation_collision',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'POST', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'headers': {'x-tenant': 'beta', 'x-audit-mode': 'strict'}},
                    ))
                elif cid == 'body-json-required-props':
                    req_obj = {'orderItem': 'book', 'quantity': 3}
                    validate_payload_for_dialect(req_obj, syn_doc['paths']['/orders']['post']['requestBody']['content']['application/json']['schema'], syn_doc)
                    st, _, body = _http_call(mock_url, 'POST', '/orders', headers={'Content-Type': 'application/json'}, body=json.dumps(req_obj).encode())
                    resp_obj = json.loads(body)
                    validate_payload_for_dialect(resp_obj, syn_doc['paths']['/orders']['post']['responses']['201']['content']['application/json']['schema'], syn_doc)
                    template = _match_template(syn_doc, 'POST', '/orders')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'POST', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'response': resp_obj},
                    ))
                elif cid == 'body-empty-204':
                    st, _, body = _http_call(mock_url, 'DELETE', '/orders/ord-1')
                    assert st == 204 and body == b''
                    template = _match_template(syn_doc, 'DELETE', '/orders/ord-1')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'DELETE', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'bodyLen': 0},
                    ))
                elif cid == 'body-documented-404':
                    st, _, body = _http_call(mock_url, 'GET', '/orders/missing')
                    err_obj = json.loads(body)
                    template = _match_template(syn_doc, 'GET', '/orders/missing')
                    validate_payload_for_dialect(err_obj, syn_doc['paths'][template]['get']['responses']['404']['content']['application/json']['schema'], syn_doc)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'errorBody': err_obj},
                    ))
                elif cid == 'body-malformed-200':
                    st, _, body = _http_call(mock_url, 'GET', '/items-malformed')
                    template = _match_template(syn_doc, 'GET', '/items-malformed')
                    decode_err = ''
                    try:
                        json.loads(body)
                    except json.JSONDecodeError as exc:
                        decode_err = str(exc)
                    assert st == 200 and decode_err
                    results.append(_record(
                        case,
                        invocation_origin='raw_http_synthetic',
                        backend='controlled_local_server',
                        control_kind='expected_negative_control',
                        request_correlation='matched',
                        http_status=st,
                        sdk_decode_outcome='not_applicable_raw_http',
                        response_verification='failed',
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'transportSuccess': True, 'httpStatus': st, 'responseParsingOutcome': 'failed', 'decodeError': decode_err},
                    ))
                elif cid == 'body-multipart-upload':
                    boundary = 'rc-boundary-1234'
                    mp_body = (
                        f'--{boundary}\r\n'
                        'Content-Disposition: form-data; name="meta"\r\n\r\n'
                        '{"kind":"test"}\r\n'
                        f'--{boundary}\r\n'
                        'Content-Disposition: form-data; name="file"; filename="hello.txt"\r\n'
                        'Content-Type: text/plain\r\n\r\n'
                        'hello multipart\r\n'
                        f'--{boundary}--\r\n'
                    ).encode()
                    st, _, _ = _http_call(mock_url, 'POST', '/uploads', headers={'Content-Type': f'multipart/form-data; boundary={boundary}'}, body=mp_body)
                    assert st == 201
                    template = _match_template(syn_doc, 'POST', '/uploads')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'POST', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st},
                    ))
                elif cid == 'body-binary-download':
                    st, hdrs, body = _http_call(mock_url, 'GET', '/artifacts/art-1/bundle')
                    assert st == 200 and hdrs.get('content-type') == 'application/octet-stream' and body == b'\x89PNG\r\n\x1a\nRC_BINARY_BUNDLE'
                    template = _match_template(syn_doc, 'GET', '/artifacts/art-1/bundle')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        http_status=st, details={'status': st, 'bytesLen': len(body)},
                    ))
                elif cid == 'behavior-pagination-multirequest':
                    pages: list[Any] = []
                    cursor: str | None = 'p1'
                    while cursor is not None:
                        st, _, body = _http_call(mock_url, 'GET', f'/events?cursor={cursor}')
                        assert st == 200
                        obj = json.loads(body)
                        pages.extend(obj['items'])
                        cursor = obj['nextCursor']
                    call_spans = spans[start_idx:]
                    assert len(call_spans) == 2 and [i['id'] for i in pages] == ['e1', 'e2']
                    matched_ops = [{'method': s['method'], 'path': _match_template(syn_doc, s['method'], s['path'])} for s in call_spans]
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='partially_represented',
                        c_status='adapter_not_exercised',
                        operations=matched_ops,
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'spanCount': len(call_spans), 'items': pages},
                    ))
                elif cid == 'behavior-async-202-poll':
                    st1, hdrs1, _ = _http_call(mock_url, 'POST', '/jobs', headers={'Content-Type': 'application/json'}, body=b'{}')
                    assert st1 == 202 and hdrs1.get('location') == '/jobs/job-1'
                    st2, _, body2 = _http_call(mock_url, 'GET', hdrs1['location'])
                    assert st2 == 200 and json.loads(body2)['status'] == 'succeeded'
                    call_spans = spans[start_idx:]
                    assert len(call_spans) == 2
                    matched_ops = [{'method': s['method'], 'path': _match_template(syn_doc, s['method'], s['path'])} for s in call_spans]
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='partially_represented',
                        c_status='adapter_not_exercised',
                        operations=matched_ops,
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'spanCount': len(call_spans), 'pollPath': hdrs1['location']},
                    ))
                elif cid == 'behavior-sse-stream-bounded':
                    req = urllib.request.Request(f'{mock_url}/events/stream', method='GET')
                    events: list[str] = []
                    with urllib.request.urlopen(req, timeout=5) as resp:
                        assert resp.status == 200 and resp.headers.get('Content-Type') == 'text/event-stream'
                        for raw_line in resp:
                            line = raw_line.decode('utf-8').strip()
                            if line.startswith('data:'):
                                events.append(line[5:].strip())
                            if len(events) >= 2:
                                break
                    template = _match_template(syn_doc, 'GET', '/events/stream')
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='partially_represented',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'eventsReceived': len(events)},
                    ))
                elif cid == 'openapi-missing-operationid':
                    st, _, _ = _http_call(mock_url, 'GET', '/ping')
                    strict_err = ''
                    try:
                        match_openapi(syn_doc, 'GET', '/ping')
                    except Rejected as exc:
                        strict_err = str(exc)
                    template = _match_template(syn_doc, 'GET', '/ping', require_operation_id=False)
                    assert st == 200 and strict_err == 'missing operationId'
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_directly',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'operationId': None, 'evidenceMatchOpenapiRejected': strict_err},
                    ))
                elif cid == 'openapi-duplicate-operationid-reject':
                    dup_doc = {
                        'openapi': '3.0.3',
                        'info': {'title': 'dup', 'version': '1.0'},
                        'paths': {
                            '/a': {'get': {'operationId': 'dupOp', 'responses': {'200': {'description': 'ok'}}}},
                            '/b': {'get': {'operationId': 'dupOp', 'responses': {'200': {'description': 'ok'}}}},
                        },
                    }
                    rejected_msg = ''
                    try:
                        validate_openapi_document(dup_doc)
                    except Rejected as exc:
                        rejected_msg = str(exc)
                    assert 'duplicate operationId' in rejected_msg
                    results.append(_record(
                        case,
                        invocation_origin='raw_http_synthetic',
                        backend='none_openapi_only',
                        control_kind='expected_negative_control',
                        request_correlation='rejected_before_http',
                        http_status=None,
                        sdk_decode_outcome='not_applicable_static_spec',
                        response_verification='expected_rejection',
                        a_status='expected_rejection',
                        b_status='rejected_input',
                        c_status='adapter_not_exercised',
                        operations=[],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'rejected': rejected_msg},
                    ))
                elif cid == 'openapi-local-ref':
                    st, _, body = _http_call(mock_url, 'GET', '/ref-local')
                    template = _match_template(syn_doc, 'GET', '/ref-local')
                    validate_payload_for_dialect(json.loads(body), syn_doc['paths']['/ref-local']['get']['responses']['200']['content']['application/json']['schema'], syn_doc)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'ref': '#/components/schemas/Item', 'status': st},
                    ))
                elif cid == 'openapi-pinned-relative-ref':
                    st, _, body = _http_call(mock_url, 'GET', '/ref-relative')
                    template = _match_template(syn_doc, 'GET', '/ref-relative')
                    validate_payload_for_dialect(json.loads(body), syn_doc['paths']['/ref-relative']['get']['responses']['200']['content']['application/json']['schema'], syn_doc, pinned_registry=pinned_registry)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'ref': './schemas/item.json#/Item', 'status': st},
                    ))
                elif cid == 'openapi-pinned-absolute-ref':
                    st, _, body = _http_call(mock_url, 'GET', '/ref-absolute')
                    template = _match_template(syn_doc, 'GET', '/ref-absolute')
                    validate_payload_for_dialect(json.loads(body), syn_doc['paths']['/ref-absolute']['get']['responses']['200']['content']['application/json']['schema'], syn_doc, pinned_registry=pinned_registry)
                    results.append(_record(
                        case,
                        a_status='raw_http_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'ref': f'{PINNED_EXTERNAL_ITEM_URI}#/Item', 'status': st},
                    ))
                elif cid == 'openapi-cyclic-missing-ref-reject':
                    bad_doc = {
                        'openapi': '3.0.3',
                        'info': {'title': 'badref', 'version': '1.0'},
                        'components': {
                            'schemas': {
                                'A': {'$ref': '#/components/schemas/B'},
                                'B': {'$ref': '#/components/schemas/A'},
                            }
                        },
                    }
                    cyclic_msg = ''
                    missing_msg = ''
                    try:
                        resolve_schema_refs({'$ref': '#/components/schemas/A'}, bad_doc)
                    except Rejected as exc:
                        cyclic_msg = str(exc)
                    try:
                        resolve_schema_refs({'$ref': '#/components/schemas/Missing'}, bad_doc)
                    except Rejected as exc:
                        missing_msg = str(exc)
                    assert 'cyclic $ref' in cyclic_msg and 'missing $ref' in missing_msg
                    results.append(_record(
                        case,
                        invocation_origin='raw_http_synthetic',
                        backend='none_openapi_only',
                        control_kind='expected_negative_control',
                        request_correlation='rejected_before_http',
                        http_status=None,
                        sdk_decode_outcome='not_applicable_static_spec',
                        response_verification='expected_rejection',
                        a_status='expected_rejection',
                        b_status='rejected_input',
                        c_status='adapter_not_exercised',
                        operations=[],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'cyclicRejected': cyclic_msg, 'missingRejected': missing_msg},
                    ))
                elif cid == 'openapi-303-vs-310-dialect':
                    doc303 = {
                        'openapi': '3.0.3',
                        'info': {'title': 'd303', 'version': '1.0'},
                        'paths': {'/dialect': {'get': {'responses': {'200': {'description': 'ok'}}}}},
                    }
                    doc310 = {
                        'openapi': '3.1.0',
                        'info': {'title': 'd310', 'version': '1.0'},
                        'paths': {'/dialect': {'get': {'responses': {'200': {'description': 'ok'}}}}},
                    }
                    s303 = {'type': 'object', 'required': ['value'], 'properties': {'value': {'type': 'string', 'nullable': True}}}
                    s310 = {'type': 'object', 'required': ['value'], 'properties': {'value': {'type': ['string', 'null']}}}
                    validate_payload_for_dialect({'value': None}, s303, doc303)
                    validate_payload_for_dialect({'value': None}, s310, doc310)
                    results.append(_record(
                        case,
                        invocation_origin='raw_http_synthetic',
                        backend='none_openapi_only',
                        control_kind='positive_or_gap_probe',
                        request_correlation='static_spec_matched',
                        http_status=None,
                        sdk_decode_outcome='not_applicable_static_spec',
                        response_verification='verified',
                        a_status='static_spec_validated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': '/dialect'}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'validated303': True, 'validated310': True},
                    ))
                elif cid == 'nonk8s-gogithub-discovery-probe':
                    probe_dir = Path(os.environ.get('RC_GOGITHUB_PROBE_DIR') or (Path(tempfile.gettempdir()) / 'rc-gogithub-probe'))
                    if not (probe_dir / 'go.mod').is_file():
                        results.append(_record(
                            case,
                            invocation_origin='generated_real_sdk',
                            backend='not_run',
                            request_correlation='not_run',
                            http_status=None,
                            sdk_decode_outcome='not_run',
                            response_verification='not_run',
                            a_status='not_run',
                            b_status='inconclusive',
                            c_status='adapter_not_exercised',
                            operations=[],
                            schemas=schemas,
                            spec_uri=SYNTHETIC_OPENAPI_URI,
                            details={'reason': 'RC_GOGITHUB_PROBE_DIR not present'},
                        ))
                        continue
                    env = os.environ.copy()
                    env['RC_GOGITHUB_PROBE_DIR'] = str(probe_dir)
                    proc = subprocess.run(
                        ['go', 'test', '-v', '-run', 'TestNonK8sSDKDiscoveryUnsupported', '.'],
                        cwd=str(ROOT),
                        env=env,
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    assert proc.returncode == 0 and 'real go-github v69.2.0 rejected as expected' in proc.stdout
                    results.append(_record(
                        case,
                        invocation_origin='generated_real_sdk',
                        backend='none_discovery_only',
                        control_kind='positive_or_gap_probe',
                        request_correlation='not_applicable_generation_unsupported',
                        http_status=None,
                        sdk_decode_outcome='not_applicable_generation_unsupported',
                        response_verification='not_applicable_generation_unsupported',
                        a_status='generation_unsupported',
                        b_status='not_assessed',
                        c_status='adapter_not_exercised',
                        operations=[],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={
                            'sdk': 'github.com/google/go-github/v69/github@v69.2.0',
                            'discoveryFailureReason': 'no HTTP transport config struct found in github.com/google/go-github/v69 import graph',
                        },
                    ))
                elif cid == 'nonk8s-gogithub-handwritten-get':
                    probe_dir = Path(os.environ.get('RC_GOGITHUB_PROBE_DIR') or (Path(tempfile.gettempdir()) / 'rc-gogithub-probe'))
                    if not (probe_dir / 'main.go').is_file():
                        results.append(_record(
                            case,
                            invocation_origin='handwritten_real_sdk',
                            backend='not_run',
                            request_correlation='not_run',
                            http_status=None,
                            sdk_decode_outcome='not_run',
                            response_verification='not_run',
                            a_status='not_run',
                            b_status='inconclusive',
                            c_status='adapter_not_exercised',
                            operations=[],
                            schemas=schemas,
                            spec_uri=SYNTHETIC_OPENAPI_URI,
                            details={'reason': 'rc-gogithub-probe/main.go not present'},
                        ))
                        continue
                    proc = subprocess.run(
                        ['go', 'run', 'main.go'],
                        cwd=str(probe_dir),
                        capture_output=True,
                        text=True,
                        check=True,
                    )
                    out = proc.stdout.strip()
                    assert 'method=GET path=/repos/octocat/Hello-World status=200 repo=octocat/Hello-World' in out
                    template = _match_template(syn_doc, 'GET', '/repos/octocat/Hello-World')
                    results.append(_record(
                        case,
                        invocation_origin='handwritten_real_sdk',
                        backend='controlled_local_server',
                        control_kind='positive_or_gap_probe',
                        request_correlation='matched',
                        http_status=200,
                        sdk_decode_outcome='succeeded',
                        response_verification='verified',
                        a_status='handwritten_and_correlated',
                        b_status='represented_via_referenced_spec',
                        c_status='adapter_not_exercised',
                        operations=[{'method': 'GET', 'path': template}],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'sdk': 'github.com/google/go-github/v69/github@v69.2.0', 'stdout': out},
                    ))
                elif cid == 'nonk8s-synthetic-sdk-discovery-reject':
                    env = os.environ.copy()
                    env.pop('RC_GOGITHUB_PROBE_DIR', None)
                    proc = subprocess.run(
                        ['go', 'test', '-v', '-run', 'TestNonK8sSDKDiscoveryUnsupported', '.'],
                        cwd=str(ROOT),
                        env=env,
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    assert proc.returncode == 0
                    results.append(_record(
                        case,
                        invocation_origin='generated_synthetic_sdk',
                        backend='none_discovery_only',
                        control_kind='expected_negative_control',
                        request_correlation='not_applicable_generation_unsupported',
                        http_status=None,
                        sdk_decode_outcome='not_applicable_generation_unsupported',
                        response_verification='expected_rejection',
                        a_status='generation_unsupported',
                        b_status='not_assessed',
                        c_status='adapter_not_exercised',
                        operations=[],
                        schemas=schemas,
                        spec_uri=SYNTHETIC_OPENAPI_URI,
                        details={'discoveryFailureReason': 'no HTTP transport config struct found in example.com/nonk8ssdk import graph'},
                    ))
                else:
                    raise RuntimeError(f'unhandled matrix case {cid}')
    finally:
        if tmp_runner_dir is not None:
            tmp_runner_dir.cleanup()

    # Exact 1:1 reconciliation checks.
    if len(results) != len(MATRIX_CASES):
        raise RuntimeError(f'matrix reconciliation mismatch: {len(results)} != {len(MATRIX_CASES)}')
    if [r['id'] for r in results] != [c.id for c in MATRIX_CASES]:
        raise RuntimeError('matrix case ordering/ID reconciliation failed')

    # Verify paired collision groups emit identical generic Conditions despite distinct requirements.
    collisions: dict[str, list[dict[str, Any]]] = {}
    for row in results:
        if row['collisionGroup']:
            collisions.setdefault(row['collisionGroup'], []).append(row)

    collision_rationales = {
        'query-items-collision': (
            'When a workload requires specific query parameters (e.g., bounded pagination limit=25 vs '
            'filtered/sorted mode filter=active&sort=desc) for correctness, authorization scope, or SLA safety, '
            'collapsing both to {method: GET, path: /items} prevents downstream policy or validation from '
            'enforcing the required query parameters. (If query parameters are merely incidental runtime values, '
            'this collapse is not a schema gap.)'
        ),
        'header-orders-collision': (
            'Required headers such as Idempotency-Key (exactly-once mutation safety) and X-Tenant/X-Audit-Mode '
            '(tenant isolation and audit enforcement) alter the operational contract of POST /orders; collapsing '
            'both to {method: POST, path: /orders} drops header-level runtime requirements.'
        ),
        'k8s-list-watch-collision': (
            'In Kubernetes RBAC, list and watch are separate authorization verbs with distinct privilege and '
            'long-lived streaming implications; collapsing ?watch=true and plain List to identical '
            '{method: GET, path: /api/v1/namespaces/{namespace}/pods} loses the verb distinction.'
        ),
    }

    collision_summary: dict[str, Any] = {}
    for group, rows in collisions.items():
        if group == 'k8s-list-watch-collision':
            watch_info = rows[0]['details'].get('watchPairedComparison')
            if watch_info:
                watch_info = dict(watch_info)
                watch_info['whyItMattersToWorkload'] = collision_rationales[group]
                collision_summary[group] = watch_info
        elif len(rows) >= 2:
            ops0 = rows[0]['operations']
            identical = all(r['operations'] == ops0 for r in rows[1:])
            collision_summary[group] = {
                'caseIds': [r['id'] for r in rows],
                'identicalGenericOperations': identical,
                'operations': ops0,
                'whyItMattersToWorkload': collision_rationales[group],
            }

    counts = {
        'total': len(results),
        'invocationOrigin': {s: sum(1 for r in results if r['invocationOrigin'] == s) for s in sorted(INVOCATION_ORIGINS)},
        'backend': {s: sum(1 for r in results if r['backend'] == s) for s in sorted(BACKENDS)},
        'controlKind': {s: sum(1 for r in results if r['controlKind'] == s) for s in sorted(CONTROL_KINDS)},
        'expectedRejectionControls': sum(1 for r in results if r['controlKind'] == 'expected_negative_control'),
        'unexpectedFailures': sum(1 for r in results if r['a_status'] == 'unexpected_failure'),
        'a': {s: sum(1 for r in results if r['a_status'] == s) for s in sorted(A_STATUSES)},
        'b': {s: sum(1 for r in results if r['b_status'] == s) for s in sorted(B_STATUSES)},
        'c': {s: sum(1 for r in results if r['c_status'] == s) for s in sorted(C_STATUSES)},
    }

    report = {
        'commonExtensionId': COMMON_EXT_ID,
        'k8sExtensionId': K8S_EXT_ID,
        'counts': counts,
        'collisions': collision_summary,
        'results': results,
    }

    atomic_write_text(
        out_dir / 'matrix.json',
        json.dumps([c.to_manifest_dict() for c in MATRIX_CASES], indent=2, sort_keys=True) + '\n',
    )
    atomic_write_text(
        out_dir / 'results.json',
        json.dumps(report, indent=2, sort_keys=True) + '\n',
    )
    rep_profiles = [
        {'caseId': r['id'], 'profile': r['profile']}
        for r in results
        if r['profile'] is not None and r['id'] in (
            'http-get-pods-list',
            'http-post-configmaps-create',
            'http-head-item-exists',
            'param-query-required-limit',
            'behavior-pagination-multirequest',
            'k8s-subresource-pods-status',
        )
    ]
    atomic_write_text(out_dir / 'representative-profiles.yaml', dump_yaml({'profiles': rep_profiles}))
    atomic_write_text(out_dir / 'summary.md', _render_summary_markdown(report))
    return report


def _render_summary_markdown(report: dict[str, Any]) -> str:
    lines = [
        '# Bounded `common-integrations` Coverage Study Results',
        '',
        f"- Total matrix cases: `{report['counts']['total']}` (expected negative controls: `{report['counts']['expectedRejectionControls']}`, unexpected failures: `{report['counts']['unexpectedFailures']}`)",
        f"- Invocation origin: `{report['counts']['invocationOrigin']}`",
        f"- Backend: `{report['counts']['backend']}`",
        f"- A (Execution & correlation): `{report['counts']['a']}`",
        f"- B (Generic Condition representation): `{report['counts']['b']}`",
        f"- C (Platform tooling / adapter consumption — untested): `{report['counts']['c']}`",
        '',
        '| ID | Origin | Backend | Control | Req Corr | HTTP | SDK Decode | A | B | C | Schema Valid |',
        '| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |',
    ]
    for r in report['results']:
        lines.append(
            f"| `{r['id']}` | `{r['invocationOrigin']}` | `{r['backend']}` | `{r['controlKind']}` | `{r['requestCorrelation']}` | `{r['httpStatus']}` | `{r['sdkDecodeOutcome']}` | `{r['a_status']}` | `{r['b_status']}` | `{r['c_status']}` | `{r['schemaValid']}` |"
        )
    return '\n'.join(lines) + '\n'


def main() -> int:
    parser = argparse.ArgumentParser(description='Run bounded common-integrations coverage study.')
    parser.add_argument('--host', default=None, help='Optional Microcks host (e.g. http://127.0.0.1:18585) for live client-go cases')
    parser.add_argument('--out-dir', type=Path, default=DEFAULT_OUT_DIR)
    args = parser.parse_args()
    report = run_study(host=args.host, out_dir=args.out_dir)
    print(f"COVERAGE STUDY COMPLETE: {report['counts']['total']} cases | A={report['counts']['a']} | B={report['counts']['b']} | C={report['counts']['c']}")
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
