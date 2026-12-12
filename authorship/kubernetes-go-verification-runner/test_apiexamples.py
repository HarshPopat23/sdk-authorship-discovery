"""Unit and negative-control tests for separate APIExamples generation and trace matching."""
from __future__ import annotations

import json
import unittest

from apiexamples import generate_api_examples, sha256_bytes, validate_apiexamples_structure
from evidence import Rejected, match_openapi
from microcks_apiexamples_experiment import (
    PUT_CONFIGMAP_OP,
    classify_invocation,
    filter_apiexamples_excluding_put,
    summarize_trace,
)
import prepare
import yaml


class ApiExamplesTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.openapi_path = prepare.prepare(check=True)
        cls.raw_openapi = cls.openapi_path.read_bytes()
        cls.k8s_doc = json.loads(cls.raw_openapi)

    def test_deterministic_generation_and_unchanged_openapi_checksum(self) -> None:
        before = sha256_bytes(self.raw_openapi)
        y1, r1 = generate_api_examples(self.raw_openapi)
        y2, r2 = generate_api_examples(self.raw_openapi)
        self.assertEqual(y1, y2)
        self.assertEqual(r1, r2)
        self.assertEqual(sha256_bytes(self.raw_openapi), before)
        self.assertGreater(r1['generatedCount'], 0)
        self.assertEqual(r1['serviceName'], 'Kubernetes')
        self.assertEqual(r1['serviceVersion'], 'unversioned')

    def test_invalid_apiexamples_structure_rejected(self) -> None:
        with self.assertRaises(Rejected):
            validate_apiexamples_structure({'apiVersion': 'v1', 'kind': 'APIExamples'})

    def test_missing_optional_operationid_and_ambiguous_match(self) -> None:
        doc = {
            'openapi': '3.0.3',
            'paths': {
                '/ping': {'get': {'responses': {'200': {'description': 'ok'}}}},
            },
        }
        with self.assertRaises(Rejected):
            match_openapi(doc, 'GET', '/ping')

    def test_summarize_trace_separates_dispatcher_spans_and_detects_missing_route(self) -> None:
        spans = [
            {
                'spanId': 's1',
                'parentSpanId': 'p0',
                'attributes': {},
                'events': [{'name': 'operation_not_found'}],
            },
            {
                'spanId': 's2',
                'parentSpanId': 's1',
                'attributes': {},
                'events': [{'name': 'dispatcher_selected'}, {'name': 'no_response_found'}],
            },
        ]
        summary = summarize_trace(spans, self.k8s_doc, '/rest/Kubernetes/unversioned')
        self.assertEqual(summary['totalSpans'], 2)
        self.assertEqual(summary['requestSpanCount'], 1)
        self.assertIn('operation_not_found', summary['dispatchEvents'])
        self.assertIn('no_response_found', summary['dispatchEvents'])

    def test_missing_trace_returns_empty_summary(self) -> None:
        summary = summarize_trace([], self.k8s_doc, '/rest/Kubernetes/unversioned')
        self.assertEqual(summary['totalSpans'], 0)
        self.assertEqual(summary['requestSpanCount'], 0)

    def test_filter_excluding_put_removes_only_configmap_put(self) -> None:
        raw_yaml, _ = generate_api_examples(self.raw_openapi)
        filtered = filter_apiexamples_excluding_put(raw_yaml)
        full_doc = yaml.safe_load(raw_yaml.decode('utf-8'))
        filt_doc = yaml.safe_load(filtered.decode('utf-8'))
        self.assertIn(PUT_CONFIGMAP_OP, full_doc['operations'])
        self.assertNotIn(PUT_CONFIGMAP_OP, filt_doc['operations'])
        self.assertEqual(len(filt_doc['operations']) + 1, len(full_doc['operations']))

    def test_classify_invocation_distinguishes_routing_dispatch_and_sdk_decode(self) -> None:
        # 1. Matched route + response_selected + SDK decode failure
        c_decode = classify_invocation(
            rule_id='pods-get',
            sdk_method='PodInterface.Get',
            requests_list=[{'method': 'GET', 'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods/fixture-item', 'status': 200}],
            sdk_success=False,
            response_verified=False,
            trace_summary={
                'requestSpanCount': 1,
                'dispatchEvents': ['response_selected'],
                'correlatedOperations': [{'spanId': 's1', 'requestMethod': 'GET', 'requestPath': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods/fixture-item', 'openapiTemplate': '/api/v1/namespaces/{namespace}/pods/{name}'}],
            },
        )
        self.assertEqual(c_decode['invocationMatchClassification'], 'all_observed_requests_matched')
        self.assertEqual(c_decode['failureCategory'], 'matched_route_sdk_decode_or_check_failed')

        # 2. Multi-request Get->Update preserves repeated/ordered operations and detects partial match
        c_partial = classify_invocation(
            rule_id='handwritten-configmap-get-update',
            sdk_method='handwritten.ConfigMap.GetThenUpdate',
            requests_list=[
                {'method': 'GET', 'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/configmaps/fixture-item', 'status': 200},
                {'method': 'PUT', 'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/configmaps/fixture-item', 'status': 404},
            ],
            sdk_success=False,
            response_verified=False,
            trace_summary={
                'requestSpanCount': 2,
                'dispatchEvents': ['response_selected', 'operation_not_found'],
                'correlatedOperations': [
                    {'spanId': 's1', 'requestMethod': 'GET', 'requestPath': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/configmaps/fixture-item', 'openapiTemplate': '/api/v1/namespaces/{namespace}/configmaps/{name}'},
                    {'spanId': 's2', 'requestMethod': 'PUT', 'requestPath': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/configmaps/fixture-item', 'matchedMicrocksOperation': None},
                ],
            },
        )
        self.assertEqual(c_partial['invocationMatchClassification'], 'partially_matched')
        self.assertEqual(c_partial['failureCategory'], 'unmatched_route_or_missing_example')

        # 3. Insufficient trace evidence
        c_insuff = classify_invocation(
            rule_id='pods-list',
            sdk_method='PodInterface.List',
            requests_list=[{'method': 'GET', 'path': '/x', 'status': 200}],
            sdk_success=True,
            response_verified=True,
            trace_summary={'requestSpanCount': 0, 'dispatchEvents': [], 'correlatedOperations': []},
        )
        self.assertEqual(c_insuff['invocationMatchClassification'], 'insufficient_trace_evidence')

    def test_saved_artifacts_reconcile_sets_and_counts(self) -> None:
        from pathlib import Path
        out_dir = Path(__file__).resolve().parent / 'results' / 'microcks-apiexamples'
        ec_path = out_dir / 'example-coverage.json'
        er_path = out_dir / 'experiment-results.json'
        if not ec_path.is_file() or not er_path.is_file():
            self.skipTest('live Microcks artifacts not yet generated')
        ec = json.loads(ec_path.read_text(encoding='utf-8'))
        er = json.loads(er_path.read_text(encoding='utf-8'))

        ops = ec['operations']
        op_keys = {(o['method'], o['pathTemplate']) for o in ops}
        self.assertEqual(len(op_keys), ec['totalSourceOperations'])
        self.assertEqual(
            sum(1 for o in ops if o['status'] == 'generated') + sum(1 for o in ops if o['status'] == 'unsupported'),
            ec['totalSourceOperations'],
        )

        invs = er['runResults']['generatedInvocations']
        inv_ids = {i['ruleId'] for i in invs}
        self.assertEqual(len(inv_ids), len(invs))
        ir = er['invocationReconciliation']
        self.assertEqual(ir['totalCompiledCandidates'], len(invs))
        self.assertEqual(ir['invocationsEmittingHttpRequests'] + ir['failedLocallyBeforeRequest'], len(invs))
        self.assertEqual(sum(ir['byFailureCategory'].values()), len(invs))
        self.assertEqual(sum(ir['byMatchClassification'].values()), len(invs))

    def test_non_core_gvk_apiversion_and_empty_request_block(self) -> None:
        raw_yaml, _ = generate_api_examples(self.raw_openapi)
        doc = yaml.safe_load(raw_yaml.decode('utf-8'))
        scale_op = doc['operations']['GET /api/v1/namespaces/{namespace}/replicationcontrollers/{name}/scale']['generated-fixture']
        scale_body = json.loads(scale_op['response']['body'])
        self.assertEqual(scale_body['apiVersion'], 'autoscaling/v1')
        token_op = doc['operations']['POST /api/v1/namespaces/{namespace}/serviceaccounts/{name}/token']['generated-fixture']
        token_body = json.loads(token_op['response']['body'])
        self.assertEqual(token_body['apiVersion'], 'authentication.k8s.io/v1')
        ns_list_op = doc['operations']['GET /api/v1/namespaces']['generated-fixture']
        self.assertIn('request', ns_list_op)


if __name__ == '__main__':
    unittest.main()
