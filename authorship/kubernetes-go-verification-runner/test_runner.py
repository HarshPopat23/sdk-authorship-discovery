import copy
import json
import unittest
from evidence import Rejected, verify_observation
from mockspec import build_mock_documents
import prepare
import verify

SERVICE = 'rc-kubernetes-core'
TRACE = '0123456789abcdef0123456789abcdef'
TEMPLATE = '/api/v1/namespaces/{namespace}/pods'
PATH = '/rest/rc-kubernetes-core/v1.36.2/api/v1/namespaces/demo/pods'


def positive_fixture():
    candidate = {
        'ruleId': 'pods-list',
        'operationId': 'listCoreV1NamespacedPod',
        'condition': {'verb': 'list', 'apiGroup': '', 'apiVersion': 'v1', 'resource': 'pods', 'scope': 'namespaced'},
    }
    invocation = {
        'case': 'pods-list',
        'sdkMethod': 'PodInterface.List',
        'traceId': TRACE,
        'requests': [{'method': 'GET', 'path': PATH, 'hasQuery': False, 'transportError': False, 'status': 200}],
        'sdkSuccess': True,
        'responseVerified': True,
    }
    pairs = {'uri.full': 'http://127.0.0.1:8585' + PATH, 'http.method': 'GET', 'query.string': 'empty'}
    data = [part for k, v in pairs.items() for part in ({'key': k}, v)]
    spans = [{
        'traceId': TRACE,
        'spanId': '0123456789abcdef',
        'attributes': {'operation.name': 'GET ' + TEMPLATE, 'operation.method': 'GET', 'service.name': SERVICE, 'service.version': 'v1.36.2'},
        'events': [{'name': 'invocation_received', 'attributes': {'data': data}}],
    }]
    document = {
        'paths': {
            TEMPLATE: {
                'get': {
                    'operationId': 'listCoreV1NamespacedPod',
                    'x-kubernetes-action': 'list',
                    'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'Pod'},
                }
            }
        }
    }
    return candidate, invocation, spans, document


class RunnerTests(unittest.TestCase):
    def test_authoritative_mock_builder_validates_all_schemas(self):
        raw = prepare.prepare(check=True).read_bytes()
        docs, enriched = build_mock_documents(raw)
        self.assertIn('examples.json', docs)
        self.assertGreaterEqual(len(enriched), 32)
        ex = json.loads(docs['examples.json'])
        self.assertEqual(
            ex['paths']['/api/v1/namespaces/{namespace}/events/{name}']['get']['responses']['200']['content']['application/json']['examples']['fixture']['value']['involvedObject'],
            {},
        )

    def test_non_circular_mapping_mutations_rejected(self):
        mutations = {
            'wrong operationId': lambda c, i, s, d: c.update(operationId='readCoreV1NamespacedConfigMap'),
            'wrong verb': lambda c, i, s, d: c['condition'].update(verb='get'),
            'wrong resource': lambda c, i, s, d: c['condition'].update(resource='configmaps'),
            'wrong scope': lambda c, i, s, d: c['condition'].update(scope='cluster'),
            'wrong apiGroup': lambda c, i, s, d: c['condition'].update(apiGroup='apps'),
            'missing spans': lambda c, i, s, d: s.clear(),
            'cross trace': lambda c, i, s, d: s[0].update(traceId='1' * 32),
            'duplicate span': lambda c, i, s, d: s.append(copy.deepcopy(s[0])),
            'query param': lambda c, i, s, d: i['requests'][0].update(hasQuery=True),
            'transport error': lambda c, i, s, d: i['requests'][0].update(transportError=True),
            'multiple requests': lambda c, i, s, d: i['requests'].append(copy.deepcopy(i['requests'][0])),
        }
        for name, mutate in mutations.items():
            with self.subTest(name=name):
                c, i, s, d = positive_fixture()
                verify_observation(i, s, d, SERVICE, candidate=c)
                mutate(c, i, s, d)
                with self.assertRaises(Rejected):
                    verify_observation(i, s, d, SERVICE, candidate=c)

    def test_reconcile_coverage_rejects_omissions_and_duplicates(self):
        verify.reconcile_coverage(['a', 'b'], [{'ruleId': 'a', 'status': 'ok'}, {'ruleId': 'b', 'status': 'ok'}])
        with self.assertRaises(AssertionError):
            verify.reconcile_coverage(['a', 'b'], [{'ruleId': 'a', 'status': 'ok'}])
        with self.assertRaises(AssertionError):
            verify.reconcile_coverage(['a'], [{'ruleId': 'a', 'status': 'ok'}, {'ruleId': 'a', 'status': 'ok'}])

    def test_failed_rerun_removes_stale_evidence(self):
        import tempfile
        from pathlib import Path
        with tempfile.TemporaryDirectory() as tmp:
            stale_ev = Path(tmp) / 'evidence.json'
            stale_cov = Path(tmp) / 'coverage.json'
            stale_ev.write_text('{"stale": true}')
            stale_cov.write_text('{"stale": true}')
            with self.assertRaises(RuntimeError):
                verify.run('http://127.0.0.1:59999', stale_ev, stale_cov, timeout=1)
            self.assertFalse(stale_ev.exists())
            self.assertFalse(stale_cov.exists())


if __name__ == '__main__':
    unittest.main()
