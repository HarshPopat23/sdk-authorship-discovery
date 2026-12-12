"""Optional-query fixtures and adversarial multi-request evidence controls."""
import copy
import json
from pathlib import Path
import time
import unittest
from unittest.mock import patch

import yaml
from jsonschema.exceptions import ValidationError

from apiexamples import generate_api_examples
from evidence import Rejected
from microcks_apiexamples_experiment import (
    classify_invocation, is_request_span, poll_trace_spans, summarize_trace,
    validate_full_controls, verify_sequence,
)

TRACE = '1' * 32
PREFIX = '/rest/fixture/1'
PATH = PREFIX + '/items/fixture-item'
DOCUMENT = {
    'openapi': '3.0.0', 'info': {'title': 'fixture', 'version': '1'},
    'paths': {'/items/{name}': {
        'parameters': [{'in': 'path', 'name': 'name', 'required': True, 'schema': {'type': 'string'}}],
    }},
}
for method in ('GET', 'PUT', 'PATCH'):
    DOCUMENT['paths']['/items/{name}'][method.lower()] = {
        'operationId': method + 'Item',
        'parameters': [{'in': 'query', 'name': 'force', 'schema': {'type': 'boolean'}}],
        'responses': {'204': {'description': 'empty'}},
    }


def sequence_fixture(methods=('GET', 'PUT', 'GET', 'PUT')):
    requests = []
    spans = []
    for index, method in enumerate(methods):
        requests.append({'method': method, 'path': PATH,
                         'status': 200, 'transportError': False})
        spans.append({
            'traceId': TRACE, 'spanId': str(index + 1), 'parentSpanId': 'parent',
            'attributes': {'operation.name': method + ' /items/{name}', 'service.name': 'fixture', 'service.version': '1'},
            'events': [{'name': 'invocation_received', 'attributes': {'data': [
                {'key': 'http.method'}, method, {'key': 'uri.full'}, 'http://127.0.0.1:18586' + PATH,
                {'key': 'query.string'}, 'empty',
            ]}}, {'name': 'response_selected'}],
        })
    invocation = {'traceId': TRACE, 'sdkSuccess': True, 'responseVerified': True, 'requests': requests}
    return invocation, spans


class OptionalQueryTests(unittest.TestCase):
    def test_false_is_wire_string_and_unknown_policy_is_not_injected(self):
        raw = json.dumps(DOCUMENT).encode()
        result, _ = generate_api_examples(raw, {'force': False, 'unknown': 'secret'})
        op = yaml.safe_load(result)['operations']['PATCH /items/{name}']
        self.assertEqual(op['generated-fixture']['request']['parameters'], {'name': 'fixture-item'})
        self.assertEqual(op['generated-optional-query-fixture']['request']['parameters'],
                         {'name': 'fixture-item', 'force': 'false'})
        self.assertEqual(op['generated-fixture']['response'], op['generated-optional-query-fixture']['response'])
        self.assertFalse(any(isinstance(event, yaml.events.AliasEvent) for event in yaml.parse(result)))
        self.assertEqual(json.loads(raw), DOCUMENT)
        result, _ = generate_api_examples(raw, {})
        self.assertEqual(list(yaml.safe_load(result)['operations']['PATCH /items/{name}']), ['generated-fixture'])

    def test_only_declared_optional_parameters_and_scalar_schema_valid_values(self):
        doc = copy.deepcopy(DOCUMENT)
        doc['paths']['/plain'] = {'get': {'responses': {'204': {'description': 'empty'}}}}
        for value in ('false', None, [], {}, 0):
            with self.subTest(value=value), self.assertRaises((Rejected, ValidationError)):
                generate_api_examples(json.dumps(doc).encode(), {'force': value})
        result, _ = generate_api_examples(json.dumps(doc).encode())
        self.assertEqual(list(yaml.safe_load(result)['operations']['GET /plain']), ['generated-fixture'])
        for schema, value, wire in [({'type': 'string'}, 'False', 'False'),
                                    ({'type': 'integer'}, 2, '2'),
                                    ({'type': 'boolean'}, False, 'false')]:
            sample = copy.deepcopy(doc)
            sample['paths']['/items/{name}']['patch']['parameters'][0]['schema'] = schema
            # Other declared force parameters retain their boolean schemas.
            sample['paths']['/items/{name}'].pop('get')
            sample['paths']['/items/{name}'].pop('put')
            result, _ = generate_api_examples(json.dumps(sample).encode(), {'force': value})
            params = yaml.safe_load(result)['operations']['PATCH /items/{name}']['generated-optional-query-fixture']['request']['parameters']
            self.assertEqual(params['force'], wire)
            self.assertIsInstance(params['force'], str)
        doc['paths']['/items/{name}']['patch']['parameters'][0]['schema']['enum'] = [True]
        with self.assertRaises(ValidationError):
            generate_api_examples(json.dumps(doc).encode())
        # Even a schema-valid array is outside this fixture serializer's supported scalar subset.
        doc = copy.deepcopy(DOCUMENT)
        for method in ('get', 'put', 'patch'):
            doc['paths']['/items/{name}'][method]['parameters'][0]['schema'] = {'type': 'array', 'items': {'type': 'boolean'}}
        with self.assertRaises(Rejected):
            generate_api_examples(json.dumps(doc).encode(), {'force': [False]})

    def test_child_spans_do_not_satisfy_request_count(self):
        self.assertFalse(is_request_span({'attributes': {}, 'events': [{'name': 'response_selected'}]}))
        self.assertTrue(is_request_span({'attributes': {'operation.name': 'GET /items'}}))
        inv, spans = sequence_fixture(('GET', 'PUT'))
        child = {'traceId': TRACE, 'spanId': 'child', 'parentSpanId': '1', 'events': [{'name': 'response_selected'}]}
        first = [spans[0], child]
        with patch('microcks_apiexamples_experiment.verify.request', side_effect=[
            (200, json.dumps(first).encode()), (200, json.dumps(spans + [child]).encode())
        ]) as request, patch('microcks_apiexamples_experiment.time.sleep'):
            result = poll_trace_spans('http://fixture', TRACE, 2)
        self.assertEqual(len(result), 3)
        self.assertEqual(request.call_count, 2)
        self.assertLessEqual(request.call_args.kwargs['timeout'], 1)

    def test_poll_rejects_duplicate_and_unrelated_spans_and_terminates(self):
        _, spans = sequence_fixture(('GET', 'PUT'))
        wrong_trace = copy.deepcopy(spans)
        wrong_trace[1]['traceId'] = '2' * 32
        for invalid in ([spans[0], spans[0]], wrong_trace):
            with self.subTest(invalid=invalid), patch('microcks_apiexamples_experiment.verify.request', return_value=(200, json.dumps(invalid).encode())):
                started = time.monotonic()
                result = poll_trace_spans('http://fixture', TRACE, 2, timeout=0.02)
                self.assertLess(time.monotonic() - started, 0.5)
                summary = summarize_trace(result, DOCUMENT, PREFIX, TRACE)
                self.assertTrue(summary['validationErrors'])

    def test_poll_connection_errors_remain_bounded(self):
        with patch('microcks_apiexamples_experiment.verify.request', side_effect=TimeoutError):
            started = time.monotonic()
            self.assertEqual(poll_trace_spans('http://fixture', TRACE, 1, timeout=0.02), [])
            self.assertLess(time.monotonic() - started, 0.5)

    def test_trace_diagnostics_preserve_repeated_safe_values_and_redact_secrets(self):
        inv, spans = sequence_fixture(('PATCH',))
        spans[0]['events'][0]['attributes']['data'][5] = 'force=false&force=false&token=secret'
        inv['requests'][0].update(queryKeys=['force', 'token'], queryValues={'force': ['false', 'false']})
        summary = summarize_trace(spans, DOCUMENT, PREFIX, TRACE)
        self.assertNotIn('secret', json.dumps(summary))
        self.assertEqual(summary['correlatedOperations'][0]['queryValues'], {'force': ['false', 'false']})
        self.assertFalse(verify_sequence(inv, summary, ['PATCH'])['complete'])
        spans[0]['events'][0]['attributes']['data'][5] = 'force=false&force=false'
        inv['requests'][0]['queryKeys'] = ['force']
        summary = summarize_trace(spans, DOCUMENT, PREFIX, TRACE)
        self.assertTrue(verify_sequence(inv, summary, ['PATCH'])['complete'])

    def test_sequence_missing_intermediate_and_repeated_requests(self):
        inv, spans = sequence_fixture()
        methods = ['GET', 'PUT', 'GET', 'PUT']
        summary = summarize_trace(list(reversed(spans)), DOCUMENT, PREFIX, TRACE)
        self.assertTrue(verify_sequence(inv, summary, methods)['complete'])
        for label, bad in [('missing', spans[:-1]), ('duplicate', spans[:-1] + [spans[0]])]:
            with self.subTest(label=label):
                self.assertFalse(verify_sequence(inv, summarize_trace(bad, DOCUMENT, PREFIX, TRACE), methods)['complete'])
        for key in ('sdkSuccess', 'responseVerified'):
            bad = copy.deepcopy(inv)
            bad[key] = False
            self.assertFalse(verify_sequence(bad, summary, methods)['complete'])

    def test_same_counts_wrong_methods_paths_queries_or_trace_are_rejected(self):
        inv, spans = sequence_fixture(('GET', 'PUT'))
        mutations = {
            'wrong method': lambda s: s[1]['attributes'].update({'operation.name': 'GET /items/{name}'}),
            'wrong path': lambda s: s[1]['events'][0]['attributes']['data'].__setitem__(3, 'http://fixture' + PREFIX + '/items/other'),
            'wrong query': lambda s: s[1]['events'][0]['attributes']['data'].__setitem__(5, 'force=false'),
            'cross trace': lambda s: s[1].update(traceId='2' * 32),
            'wrong service': lambda s: s[1]['attributes'].update({'service.name': 'unrelated'}),
            'duplicate span': lambda s: s[1].update(spanId='1'),
            'missing invocation': lambda s: s[1].update(events=[]),
            'unrelated child': lambda s: s.append({'spanId': 'orphan', 'parentSpanId': 'unknown', 'traceId': TRACE,
                                                  'events': [{'name': 'response_selected'}]}),
        }
        for label, mutate in mutations.items():
            with self.subTest(label=label):
                bad = copy.deepcopy(spans)
                mutate(bad)
                summary = summarize_trace(bad, DOCUMENT, PREFIX, TRACE)
                self.assertFalse(verify_sequence(inv, summary, ['GET', 'PUT'])['complete'])
                rec = classify_invocation(rule_id='control', sdk_method='control', requests_list=inv['requests'],
                                          sdk_success=True, response_verified=True, trace_summary=summary)
                self.assertEqual(rec['invocationMatchClassification'], 'insufficient_trace_evidence')
                self.assertNotEqual(rec['failureCategory'], 'none_succeeded')

    def test_false_sequence_verification_surfaces_as_control_failure(self):
        inv, spans = sequence_fixture(('GET', 'PUT'))
        summary = summarize_trace(spans, DOCUMENT, PREFIX, TRACE)
        positive = verify_sequence(inv, summary, ['GET', 'PUT'])
        mismatch = copy.deepcopy(summary)
        mismatch['requestSpanCount'] = 1
        mismatch['correlatedOperations'] = mismatch['correlatedOperations'][:1]
        mismatch['dispatchEvents'] = ['no_response_found']
        results = {'handwrittenGetUpdate': {'sequenceVerification': positive},
                   'handwrittenRetryGetUpdate': {'sequenceVerification': positive},
                   'argumentMismatchControl': {'httpStatus': 400, 'traceSummary': mismatch}}
        self.assertEqual(validate_full_controls(results), [])
        results['handwrittenRetryGetUpdate']['sequenceVerification'] = {'complete': False}
        self.assertIn('handwrittenRetryGetUpdate: sequenceVerification.complete is false', validate_full_controls(results))

    def test_per_request_operation_accounting(self):
        from microcks_apiexamples_experiment import operation_coverage
        inv, spans = sequence_fixture(('GET', 'PUT', 'GET'))
        # Only the first GET selected a response; PUT must not inherit its event.
        spans[1]['events'] = spans[1]['events'][:1]
        spans[2]['events'] = spans[2]['events'][:1]
        from microcks_apiexamples_experiment import correlate_requests
        correlation = correlate_requests(inv['requests'], summarize_trace(spans, DOCUMENT, PREFIX, TRACE))
        self.assertTrue(correlation['complete'])
        self.assertEqual(len(correlation['requests']), 3)
        self.assertEqual(operation_coverage([{'requestCorrelation': correlation}]), {
            'distinctOperationsExercised': 2, 'distinctPathTemplatesExercised': 1,
            'distinctOperationsWithResponseSelected': 1})

    def test_zero_request_failure_diagnostics(self):
        for category, expected in [('constructor_error', 'constructor_error'),
                                   ('sdk_error_before_request', 'sdk_error_before_request'),
                                   ('runner_error', 'runner_error'), (None, 'no_request_observed_unknown')]:
            with self.subTest(category=category):
                result = classify_invocation(rule_id='fixture', sdk_method='fixture', requests_list=[],
                    sdk_success=False, response_verified=False, trace_summary=None, error_category=category)
                self.assertEqual(result['failureCategory'], expected)

    def test_stale_generated_source_rejected_before_build(self):
        import tempfile
        import verify
        with tempfile.TemporaryDirectory() as directory:
            generated = Path(directory) / 'generated.go'
            binary = Path(directory) / 'invoke'
            generated.write_text('package stale\n')
            with patch('verify.subprocess.run') as build:
                with self.assertRaisesRegex(RuntimeError, 'drifted'):
                    verify.build_verified_invoker('go', generated, binary)
                build.assert_not_called()
            generated.write_bytes((verify.ROOT / 'invoke/generated_cases.go').read_bytes())
            with patch('verify.subprocess.run') as build:
                verify.build_verified_invoker('go', generated, binary)
                build.assert_called_once()

    def test_saved_evidence_checker_rejects_regression_query_tampering_and_duplicate_ids(self):
        from check_optional_query_results import ROOT, reconcile
        directory = ROOT / 'results' / 'optional-query-verification'
        full_path = directory / 'full' / 'experiment-results.json'
        if not full_path.exists():
            self.skipTest('optional-query live evidence not yet generated')
        baseline = ROOT / 'results' / 'microcks-apiexamples-improved' / 'experiment-results.json'
        self.assertTrue(reconcile(directory, baseline)['accepted'])
        original_read = Path.read_bytes
        source = json.loads(original_read(full_path))
        for scenario in ('regression', 'query', 'duplicate'):
            bad = copy.deepcopy(source)
            invocations = bad['runResults']['generatedInvocations']
            if scenario == 'regression':
                next(i for i in invocations if i['ruleId'] == 'pods-list')['sdkSuccess'] = False
                expected = 'previously successful candidates regressed'
            elif scenario == 'query':
                next(i for i in invocations if i['ruleId'] == 'configmaps-apply')['requests'][0]['queryValues']['force'] = ['true']
                expected = 'force=false not sent: configmaps-apply'
            else:
                invocations[0]['ruleId'] = invocations[1]['ruleId']
                expected = 'duplicate candidate IDs'
            encoded = json.dumps(bad).encode()
            with self.subTest(scenario=scenario), patch.object(Path, 'read_bytes',
                    lambda path: encoded if path == full_path else original_read(path)):
                report = reconcile(directory, baseline)
            self.assertFalse(report['accepted'])
            self.assertIn(expected, report['errors'])


if __name__ == '__main__':
    unittest.main()
