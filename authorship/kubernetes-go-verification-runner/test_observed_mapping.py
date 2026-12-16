import copy
import json
import tempfile
import unittest
from pathlib import Path

import yaml

import evidence
import prepare


ROOT = Path(__file__).resolve().parent


def _load_real_inputs():
    manifest = json.loads((ROOT / 'results' / 'cases.json').read_text(encoding='utf-8'))
    chains = json.loads((ROOT / 'results' / 'chains.json').read_text(encoding='utf-8'))
    exp = json.loads(
        (ROOT / 'results' / 'optional-query-verification' / 'full' / 'experiment-results.json').read_text(
            encoding='utf-8'
        )
    )
    openapi = json.loads(prepare.prepare(check=True).read_text(encoding='utf-8'))
    return manifest, chains, exp, openapi


def _synthetic_pair(
    rule_id='pods-watch-retry',
    pkg='k8s.io/client-go/kubernetes/typed/core/v1',
    iface='PodInterface',
    method='Watch',
    getter='Pods',
    arg_count=2,
):
    case = {
        'ruleId': rule_id,
        'sdkMethod': f'{pkg}.{iface}.{method}',
        'interfacePkg': pkg,
        'interface': iface,
        'methodName': method,
        'argumentCount': arg_count,
    }
    chain = {
        'steps': [
            {'funcName': 'NewForConfig', 'resultType': '*k8s.io/client-go/kubernetes.Clientset'},
            {'funcName': 'CoreV1', 'resultType': 'k8s.io/client-go/kubernetes/typed/core/v1.CoreV1Interface', 'args': []},
            {'funcName': getter, 'resultType': f'{pkg}.{iface}', 'args': [{'kind': 'stringLiteral'}]},
        ]
    }
    return case, chain


class ObservedMappingTests(unittest.TestCase):
    def test_real_159_candidates_153_successes_and_fixture_separation(self):
        manifest, chains, exp, openapi = _load_real_inputs()
        mapping, provenance = evidence.build_observed_sdk_mapping(manifest, chains, exp, openapi_document=openapi)

        self.assertEqual(
            provenance['reconciliation'],
            {'totalCandidates': 159, 'verified': 153, 'incomplete': 0, 'unsupported': 6},
        )
        self.assertEqual(provenance['fixturePolicy']['namespace'], 'demo')
        self.assertEqual(provenance['fixturePolicy']['objectName'], 'fixture-item')
        self.assertTrue(provenance['openapiSha256'])

        yaml_text = evidence.dump_yaml(mapping)
        self.assertNotIn('demo', yaml_text)
        self.assertNotIn('fixture-item', yaml_text)
        self.assertNotIn(provenance['openapiSha256'], yaml_text)

        parsed = yaml.safe_load(yaml_text)
        term_rules = [r for r in parsed['rules'] if 'produces' not in r]
        self.assertEqual(len(term_rules), 159)
        self.assertEqual(sum(1 for r in term_rules if r['status'] == 'verified'), 153)
        self.assertEqual(sum(1 for r in term_rules if r['status'] == 'unsupported'), 6)
        self.assertEqual(sum(1 for r in term_rules if 'condition' in r), 153)

        unsupported_ids = sorted(r['id'] for r in term_rules if r['status'] == 'unsupported')
        self.assertEqual(
            unsupported_ids,
            [
                'componentstatuses-apply',
                'componentstatuses-create',
                'componentstatuses-delete',
                'componentstatuses-deletecollection',
                'componentstatuses-patch',
                'componentstatuses-update',
            ],
        )
        for r in term_rules:
            if r['status'] == 'unsupported':
                self.assertEqual(r['traceStatus'], 'incomplete')
                self.assertNotIn('condition', r)

        # Handwritten controls remain separate from the 159 generated candidates
        seq_by_id = {s['id']: s for s in parsed['sequences']}
        self.assertEqual(sorted(seq_by_id), ['handwrittenGetUpdate', 'handwrittenRetryGetUpdate'])
        self.assertEqual(seq_by_id['handwrittenGetUpdate']['observedSequence'], ['GET', 'PUT'])
        self.assertEqual(seq_by_id['handwrittenRetryGetUpdate']['observedSequence'], ['GET', 'PUT'])
        self.assertFalse(seq_by_id['handwrittenRetryGetUpdate']['conflictObserved'])
        self.assertFalse(seq_by_id['handwrittenRetryGetUpdate']['retryObserved'])

    def test_consume_from_disk_and_query_observation_distinctions(self):
        disk_mapping = yaml.safe_load((ROOT / 'results' / 'observed-sdk-mapping.yaml').read_text(encoding='utf-8'))

        apply_res = evidence.consume_sdk_mapping(
            disk_mapping,
            'k8s.io/client-go/kubernetes/typed/core/v1',
            'ConfigMapInterface',
            'Apply',
            3,
            sdk_package='k8s.io/client-go',
        )
        self.assertEqual(apply_res['ruleId'], 'configmaps-apply')
        req = apply_res['requests'][0]
        self.assertEqual(req['method'], 'PATCH')
        self.assertEqual(req['pathTemplate'], '/api/v1/namespaces/{namespace}/configmaps/{name}')
        self.assertEqual(req['operationId'], 'patchCoreV1NamespacedConfigMap')
        self.assertEqual(
            req['observedQuery'],
            {
                'status': 'observed_fixture_or_sdk_default',
                'keys': ['force'],
                'values': {'force': ['false']},
                'applicationRequirementStatus': 'unresolved_needs_rest_extension',
            },
        )

        get_res = evidence.consume_sdk_mapping(
            disk_mapping, 'k8s.io/client-go/kubernetes/typed/core/v1', 'PodInterface', 'Get', 3
        )
        self.assertEqual(get_res['requests'][0]['observedQuery'], {'status': 'absent', 'absent': True})

        delcol_res = evidence.consume_sdk_mapping(
            disk_mapping, 'k8s.io/client-go/kubernetes/typed/core/v1', 'PodInterface', 'DeleteCollection', 3
        )
        self.assertEqual(
            delcol_res['condition']['writes'][2]['value'],
            {'verb': 'deletecollection', 'apiGroup': '', 'apiVersion': 'v1', 'resource': 'pods', 'scope': 'namespaced'},
        )

        evict_res = evidence.consume_sdk_mapping(
            disk_mapping, 'k8s.io/client-go/kubernetes/typed/core/v1', 'PodInterface', 'EvictV1', 2
        )
        self.assertEqual(
            evict_res['condition']['writes'][2]['value'],
            {'verb': 'create', 'apiGroup': 'policy', 'apiVersion': 'v1', 'resource': 'pods/eviction', 'scope': 'namespaced'},
        )

        with self.assertRaises(evidence.Rejected):
            evidence.consume_sdk_mapping(
                disk_mapping, 'k8s.io/client-go/kubernetes/typed/core/v1', 'ComponentStatusInterface', 'Apply', 3
            )

    def test_meaningful_literal_equal_to_fixture_not_deleted_and_fixture_invariance(self):
        c1, ch1 = _synthetic_pair(rule_id='pods-list-literal')
        manifest = {'sdkModule': 'k8s.io/client-go', 'extensionId': 'ext', 'cases': [c1]}
        chains = {'cases': {'pods-list-literal': ch1}}
        openapi = {
            'paths': {
                '/api/v1/namespaces/{namespace}/pods': {
                    'get': {
                        'x-kubernetes-action': 'list',
                        'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'Pod'},
                    }
                }
            }
        }
        exp = {
            'runResults': {
                'generatedInvocations': [{
                    'ruleId': 'pods-list-literal',
                    'sdkMethod': c1['sdkMethod'],
                    'sdkSuccess': True,
                    'responseVerified': True,
                    'invocationMatchClassification': 'all_observed_requests_matched',
                    'sequenceCompleteness': 'complete',
                    'requestCount': 1,
                    'requests': [{
                        'method': 'GET',
                        'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods',
                        'queryKeys': ['labelSelector', 'watch'],
                        'queryValues': {'labelSelector': ['demo'], 'watch': ['false', 'true']},
                        'status': 200,
                    }],
                    'requestCorrelation': {
                        'complete': True,
                        'requests': [{
                            'requestMethod': 'GET',
                            'requestPath': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods',
                            'openapiTemplate': '/api/v1/namespaces/{namespace}/pods',
                            'queryKeys': ['labelSelector', 'watch'],
                            'queryValues': {'labelSelector': ['demo'], 'watch': ['false', 'true']},
                        }],
                    },
                }]
            }
        }
        m1, _ = evidence.build_observed_sdk_mapping(manifest, chains, exp, openapi_document=openapi, fixture_values=('demo', 'fixture-item'))
        m2, _ = evidence.build_observed_sdk_mapping(manifest, chains, exp, openapi_document=openapi, fixture_values=('alt-ns', 'alt-item'))

        # Generalized mapping output is invariant to fixture_values when openapiTemplate is authoritative,
        # and meaningful literal 'demo' in queryValues is never silently deleted.
        self.assertEqual(m1['rules'], m2['rules'])
        obs_q = m1['rules'][-1]['observed']['requests'][0]['observedQuery']
        self.assertEqual(obs_q['values'], {'labelSelector': ['demo'], 'watch': ['false', 'true']})

    def test_redacted_query_and_missing_k8s_openapi_markers(self):
        c1, ch1 = _synthetic_pair(rule_id='pods-redacted')
        manifest = {'sdkModule': 'k8s.io/client-go', 'extensionId': 'ext', 'cases': [c1]}
        chains = {'cases': {'pods-redacted': ch1}}
        # OpenAPI operation intentionally lacks x-kubernetes-action so condition cannot be derived from HTTP method/path alone
        openapi = {'paths': {'/api/v1/namespaces/{namespace}/pods': {'get': {'operationId': 'listPods'}}}}
        exp = {
            'runResults': {
                'generatedInvocations': [{
                    'ruleId': 'pods-redacted',
                    'sdkMethod': c1['sdkMethod'],
                    'sdkSuccess': True,
                    'responseVerified': True,
                    'invocationMatchClassification': 'all_observed_requests_matched',
                    'sequenceCompleteness': 'complete',
                    'requestCount': 1,
                    'requests': [{'method': 'GET', 'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods', 'queryKeys': ['fieldSelector'], 'status': 200}],
                    'requestCorrelation': {
                        'complete': True,
                        'requests': [{
                            'requestMethod': 'GET',
                            'openapiTemplate': '/api/v1/namespaces/{namespace}/pods',
                            'queryKeys': ['fieldSelector'],
                            'queryValuesRedacted': True,
                        }],
                    },
                }]
            }
        }
        mapping, _ = evidence.build_observed_sdk_mapping(manifest, chains, exp, openapi_document=openapi)
        rule = mapping['rules'][-1]
        self.assertNotIn('condition', rule)
        self.assertEqual(
            rule['observed']['requests'][0]['observedQuery'],
            {
                'status': 'redacted_or_truncated',
                'redacted': True,
                'keys': ['fieldSelector'],
                'applicationRequirementStatus': 'unresolved',
            },
        )

    def test_receiver_and_producer_collisions_and_consumer_validation(self):
        c1, ch1 = _synthetic_pair('alpha-get', 'example.com/alpha/v1', 'WidgetClient', 'Get', 'AlphaWidgets', 2)
        c2, ch2 = _synthetic_pair('beta-get', 'example.com/beta/v1', 'WidgetClient', 'Get', 'BetaWidgets', 2)
        manifest = {'sdkModule': 'example.com/sdk', 'extensionId': 'ext', 'cases': [c1, c2]}
        chains = {'cases': {'alpha-get': ch1, 'beta-get': ch2}}
        exp = {
            'runResults': {
                'generatedInvocations': [
                    {
                        'ruleId': 'alpha-get',
                        'sdkMethod': c1['sdkMethod'],
                        'sdkSuccess': True,
                        'responseVerified': True,
                        'invocationMatchClassification': 'all_observed_requests_matched',
                        'sequenceCompleteness': 'complete',
                        'requestCount': 1,
                        'requests': [{'method': 'GET', 'path': '/api/v1/namespaces/demo/pods', 'status': 200}],
                        'requestCorrelation': {'complete': True, 'requests': [{'requestMethod': 'GET', 'openapiTemplate': '/api/v1/namespaces/{namespace}/pods'}]},
                    },
                    {
                        'ruleId': 'beta-get',
                        'sdkMethod': c2['sdkMethod'],
                        'sdkSuccess': True,
                        'responseVerified': True,
                        'invocationMatchClassification': 'all_observed_requests_matched',
                        'sequenceCompleteness': 'complete',
                        'requestCount': 1,
                        'requests': [{'method': 'GET', 'path': '/api/v1/nodes', 'status': 200}],
                        'requestCorrelation': {'complete': True, 'requests': [{'requestMethod': 'GET', 'openapiTemplate': '/api/v1/nodes'}]},
                    },
                ]
            }
        }
        mapping, _ = evidence.build_observed_sdk_mapping(manifest, chains, exp)
        res_a = evidence.consume_sdk_mapping(mapping, 'example.com/alpha/v1', 'WidgetClient', 'Get', 2)
        res_b = evidence.consume_sdk_mapping(mapping, 'example.com/beta/v1', 'WidgetClient', 'Get', 2)
        self.assertEqual(res_a['ruleId'], 'alpha-get')
        self.assertEqual(res_b['ruleId'], 'beta-get')

        # Producer-chain ID collision across different packages/receivers is rejected
        seen = {}
        evidence.extract_producer_chain_rules({'cases': {'a': ch1}}, 'a', seen)
        ch_collide = copy.deepcopy(ch2)
        ch_collide['cases'] = {'b': ch_collide}
        ch_collide['cases']['b']['steps'][2]['funcName'] = 'AlphaWidgets'
        ch_collide['cases']['b']['steps'][1]['resultType'] = 'example.com/other/v1.OtherCore'
        with self.assertRaises(evidence.Rejected):
            evidence.extract_producer_chain_rules(ch_collide, 'b', seen)

        # Malformed / unsupported format / fabricated condition on unsupported rejected
        with self.assertRaises(evidence.Rejected):
            evidence.consume_sdk_mapping({'apiVersion': 'v999', 'kind': 'RuntimeConditionsSDKMapping', 'rules': []}, 'p', 'R', 'M')
        with self.assertRaises(evidence.Rejected):
            evidence.consume_sdk_mapping('not-a-dict', 'p', 'R', 'M')
        bad_unsup = copy.deepcopy(mapping)
        bad_unsup['rules'][-1]['status'] = 'unsupported'
        bad_unsup['rules'][-1]['condition'] = {'writes': []}
        with self.assertRaises(evidence.Rejected):
            evidence.consume_sdk_mapping(bad_unsup, 'example.com/beta/v1', 'WidgetClient', 'Get', 2)

    def test_evidence_boundary_negative_controls(self):
        c1, ch1 = _synthetic_pair('pods-get', method='Get', arg_count=3)
        base_manifest = {'sdkModule': 'k8s.io/client-go', 'openapiSha256': 'sha1', 'extensionId': 'ext', 'cases': [c1]}
        base_chains = {'cases': {'pods-get': ch1}}
        base_exp = {
            'openapiSha256': 'sha1',
            'runResults': {
                'generatedInvocations': [{
                    'ruleId': 'pods-get',
                    'sdkMethod': c1['sdkMethod'],
                    'traceId': 'a' * 32,
                    'sdkSuccess': True,
                    'responseVerified': True,
                    'invocationMatchClassification': 'all_observed_requests_matched',
                    'sequenceCompleteness': 'complete',
                    'requestCount': 1,
                    'requests': [{'method': 'GET', 'path': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods/fixture-item', 'queryKeys': [], 'status': 200}],
                    'requestCorrelation': {
                        'complete': True,
                        'errors': [],
                        'requests': [{
                            'requestMethod': 'GET',
                            'requestPath': '/rest/Kubernetes/unversioned/api/v1/namespaces/demo/pods/fixture-item',
                            'openapiTemplate': '/api/v1/namespaces/{namespace}/pods/{name}',
                            'queryKeys': [],
                        }],
                    },
                    'traceSummary': {'correlatedOperations': [{'traceId': 'a' * 32}], 'validationErrors': []},
                }]
            },
        }
        mutations = {
            'missing_candidate': lambda m, c, e: e['runResults']['generatedInvocations'].clear(),
            'duplicate_candidate': lambda m, c, e: e['runResults']['generatedInvocations'].append(copy.deepcopy(e['runResults']['generatedInvocations'][0])),
            'unknown_candidate': lambda m, c, e: e['runResults']['generatedInvocations'][0].update(ruleId='unknown-id'),
            'sdk_identity_mismatch': lambda m, c, e: e['runResults']['generatedInvocations'][0].update(sdkMethod='Other.Method'),
            'altered_method': lambda m, c, e: e['runResults']['generatedInvocations'][0]['requests'][0].update(method='DELETE'),
            'altered_path': lambda m, c, e: e['runResults']['generatedInvocations'][0]['requests'][0].update(path='/rest/Kubernetes/unversioned/api/v1/nodes'),
            'altered_query_keys': lambda m, c, e: e['runResults']['generatedInvocations'][0]['requests'][0].update(queryKeys=['watch']),
            'cross_trace_evidence': lambda m, c, e: e['runResults']['generatedInvocations'][0]['traceSummary']['correlatedOperations'][0].update(traceId='b' * 32),
            'incomplete_correlation_count': lambda m, c, e: e['runResults']['generatedInvocations'][0]['requestCorrelation']['requests'].clear(),
            'unsupported_marked_success': lambda m, c, e: e['runResults']['generatedInvocations'][0].update(failureCategory='unmatched_route_or_missing_example', sdkSuccess=True),
        }
        for name, mutate in mutations.items():
            with self.subTest(name=name):
                m, c, e = copy.deepcopy(base_manifest), copy.deepcopy(base_chains), copy.deepcopy(base_exp)
                mutate(m, c, e)
                with self.assertRaises(evidence.Rejected):
                    evidence.build_observed_sdk_mapping(m, c, e)

    def test_cli_emission_deterministic_and_cleans_stale_on_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            m1 = Path(tmp) / 'm1.yaml'
            p1 = Path(tmp) / 'p1.json'
            m2 = Path(tmp) / 'm2.yaml'
            p2 = Path(tmp) / 'p2.json'
            self.assertEqual(evidence.main(['--out-mapping', str(m1), '--out-provenance', str(p1)]), 0)
            self.assertEqual(evidence.main(['--out-mapping', str(m2), '--out-provenance', str(p2)]), 0)
            self.assertEqual(m1.read_bytes(), m2.read_bytes())
            self.assertEqual(p1.read_bytes(), p2.read_bytes())
            self.assertEqual(m1.read_text(encoding='utf-8'), (ROOT / 'results' / 'observed-sdk-mapping.yaml').read_text(encoding='utf-8'))

            bad_exp = Path(tmp) / 'bad-exp.json'
            bad_exp.write_text('{"runResults": {"generatedInvocations": []}}', encoding='utf-8')
            with self.assertRaises(evidence.Rejected):
                evidence.main(['--experiment-results', str(bad_exp), '--out-mapping', str(m1), '--out-provenance', str(p1)])
            self.assertFalse(m1.exists())
            self.assertFalse(p1.exists())

    def test_compact_projection_from_observed_mapping_and_determinism(self):
        obs_mapping = yaml.safe_load((ROOT / 'results' / 'observed-sdk-mapping.yaml').read_text(encoding='utf-8'))
        chains = json.loads((ROOT / 'results' / 'chains.json').read_text(encoding='utf-8'))

        compact, diag = evidence.project_compact_sdk_mapping(obs_mapping, chains_data=chains)
        self.assertEqual(diag['sourceTerminalRulesTotal'], 159)
        self.assertEqual(diag['includedRules'], ['pods-list', 'configmaps-list', 'configmaps-get'])
        self.assertEqual(len(diag['excludedRules']), 156)

        term_by_id = {r['id']: r for r in compact['rules'] if 'condition' in r}
        self.assertEqual(set(term_by_id), {'pods-list', 'configmaps-list', 'configmaps-get'})
        for r in compact['rules']:
            self.assertEqual(set(r.keys()) - {'produces', 'condition'}, {'id', 'match'})
            self.assertNotIn('status', r)
            self.assertNotIn('observed', r)

        # Data-driven addition of another discovered read operation (secrets-list) without analyzer/resource-specific changes
        compact4, diag4 = evidence.project_compact_sdk_mapping(
            obs_mapping,
            chains_data=chains,
            include_rule_ids=('pods-list', 'configmaps-list', 'configmaps-get', 'secrets-list'),
        )
        self.assertEqual(diag4['includedRules'], ['pods-list', 'configmaps-list', 'configmaps-get', 'secrets-list'])
        sec_rule = next(r for r in compact4['rules'] if r['id'] == 'secrets-list')
        self.assertEqual(sec_rule['match']['method']['arguments'][0]['type']['name'], 'ListOptions')
        self.assertEqual(
            sec_rule['condition']['writes'][2]['value'],
            {'verb': 'list', 'apiGroup': '', 'apiVersion': 'v1', 'resource': 'secrets', 'scope': 'namespaced'},
        )

        # Deterministic CLI projection
        with tempfile.TemporaryDirectory() as tmp:
            c1 = Path(tmp) / 'c1.yaml'
            c2 = Path(tmp) / 'c2.yaml'
            d1 = Path(tmp) / 'd1.json'
            self.assertEqual(evidence.main(['--out-compact', str(c1), '--out-projection-diag', str(d1)]), 0)
            self.assertEqual(evidence.main(['--out-compact', str(c2)]), 0)
            self.assertEqual(c1.read_bytes(), c2.read_bytes())

            # Authored Watch projection is deterministic and labelled separately from discovered rules
            lw1 = Path(tmp) / 'lw1.yaml'
            lw2 = Path(tmp) / 'lw2.yaml'
            lwd = Path(tmp) / 'lwd.json'
            self.assertEqual(
                evidence.main(['--include-authored-watch', '--out-compact', str(lw1), '--out-projection-diag', str(lwd)]),
                0,
            )
            self.assertEqual(evidence.main(['--include-authored-watch', '--out-compact', str(lw2)]), 0)
            self.assertEqual(lw1.read_bytes(), lw2.read_bytes())
            diag_lw = json.loads(lwd.read_text(encoding='utf-8'))
            self.assertEqual(diag_lw['sourceTerminalRulesTotal'], 159)
            self.assertEqual(diag_lw['includedRules'], ['pods-list', 'configmaps-list', 'configmaps-get'])
            self.assertEqual(diag_lw['authoredRules'], ['pods-watch'])
            lw_doc = yaml.safe_load(lw1.read_text(encoding='utf-8'))
            watch_rule = next(r for r in lw_doc['rules'] if r['id'] == 'pods-watch')
            self.assertEqual(watch_rule['match']['method']['arguments'][0]['kind'], 'emptyOrOverriddenBoolFields')
            self.assertEqual(watch_rule['match']['method']['arguments'][0]['fields'], ['Watch'])
            self.assertEqual(watch_rule['condition']['writes'][2]['value']['verb'], 'watch')

    def test_compact_projection_rejects_unsafe_or_invalid_rules(self):
        obs_mapping = yaml.safe_load((ROOT / 'results' / 'observed-sdk-mapping.yaml').read_text(encoding='utf-8'))
        chains = json.loads((ROOT / 'results' / 'chains.json').read_text(encoding='utf-8'))

        # Unsupported, non-absent observedQuery (force=false), unguarded Create, and unknown IDs rejected
        for bad_id in ('componentstatuses-apply', 'configmaps-apply', 'pods-create', 'does-not-exist'):
            with self.subTest(bad_id=bad_id):
                with self.assertRaises(evidence.Rejected):
                    evidence.project_compact_sdk_mapping(obs_mapping, chains_data=chains, include_rule_ids=(bad_id,))

        # Incomplete traceStatus rejected even if condition is present
        inc = copy.deepcopy(obs_mapping)
        next(r for r in inc['rules'] if r['id'] == 'pods-list')['traceStatus'] = 'incomplete'
        with self.assertRaises(evidence.Rejected):
            evidence.project_compact_sdk_mapping(inc, chains_data=chains)

        # Cyclic producer surface rejected
        cyc = copy.deepcopy(obs_mapping)
        p_core = next(r for r in cyc['rules'] if r['id'] == 'corev1-client')
        p_core['match']['method'].pop('root', None)
        p_core['match']['method']['receiverSurface'] = 'pods-client'
        with self.assertRaises(evidence.Rejected):
            evidence.project_compact_sdk_mapping(cyc, chains_data=chains)

        # Failed CLI projection cleans up stale compact file
        with tempfile.TemporaryDirectory() as tmp:
            out_c = Path(tmp) / 'compact.yaml'
            out_c.write_text('stale: true\n', encoding='utf-8')
            with self.assertRaises(evidence.Rejected):
                evidence.main(['--out-compact', str(out_c), '--include-rule', 'componentstatuses-apply'])
            self.assertFalse(out_c.exists())


if __name__ == '__main__':
    unittest.main()
