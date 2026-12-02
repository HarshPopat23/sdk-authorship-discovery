import copy
import json
import unittest
from evidence import Rejected, build_sdk_mapping, dump_yaml, verify_observation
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
        actions = {e['action'] for e in enriched}
        self.assertTrue({'list', 'get', 'create', 'update', 'patch', 'delete'}.issubset(actions))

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

    def test_behavioral_correlation_emits_sdk_mapping_yaml(self):
        _, invocation, spans, document = positive_fixture()
        obs = verify_observation(invocation, spans, document, SERVICE, candidate=None)
        manifest = {
            'sdkModule': 'k8s.io/client-go',
            'extensionId': 'https://runtimeconditions.io/extensions/kubernetes/api/0.1.0/runtimeconditions.extension.yaml',
            'cases': [{
                'ruleId': 'pods-list',
                'interfacePkg': 'k8s.io/client-go/kubernetes/typed/core/v1',
                'interface': 'PodInterface',
                'methodName': 'List',
            }],
        }
        chains = {
            'cases': {
                'pods-list': {
                    'steps': [
                        {'funcName': 'NewForConfig', 'resultType': '*k8s.io/client-go/kubernetes.Clientset'},
                        {'funcName': 'CoreV1', 'resultType': 'k8s.io/client-go/kubernetes/typed/core/v1.CoreV1Interface', 'args': []},
                        {'funcName': 'Pods', 'resultType': 'k8s.io/client-go/kubernetes/typed/core/v1.PodInterface', 'args': [{'kind': 'fixtureNamespace'}]},
                    ]
                }
            }
        }
        mapping = build_sdk_mapping(manifest, chains, [obs])
        self.assertEqual(mapping['kind'], 'RuntimeConditionsSDKMapping')
        rule_ids = [r['id'] for r in mapping['rules']]
        self.assertEqual(rule_ids, ['corev1-client', 'pods-client', 'pods-list'])
        op = mapping['rules'][-1]['condition']['writes'][2]['value']
        self.assertEqual(op, {'verb': 'list', 'apiGroup': '', 'apiVersion': 'v1', 'resource': 'pods', 'scope': 'namespaced'})
        yaml_text = dump_yaml(mapping)
        self.assertIn('apiVersion: runtimeconditions.io/sdk-mapping/v1alpha1', yaml_text)
        self.assertIn('resource: pods', yaml_text)

    def test_write_action_post_maps_to_create_verb(self):
        _, invocation, spans, document = positive_fixture()
        invocation['case'] = 'pods-create'
        invocation['sdkMethod'] = 'PodInterface.Create'
        invocation['requests'][0]['method'] = 'POST'
        spans[0]['attributes']['operation.name'] = 'POST ' + TEMPLATE
        spans[0]['attributes']['operation.method'] = 'POST'
        ev_data = spans[0]['events'][0]['attributes']['data']
        ev_data[3] = 'POST'
        document['paths'][TEMPLATE]['post'] = {
            'operationId': 'createCoreV1NamespacedPod',
            'x-kubernetes-action': 'post',
            'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'Pod'},
        }
        obs = verify_observation(invocation, spans, document, SERVICE, candidate=None)
        self.assertEqual(obs['kubernetesAction'], 'create')
        self.assertEqual(obs['operationId'], 'createCoreV1NamespacedPod')


if __name__ == '__main__':
    unittest.main()
