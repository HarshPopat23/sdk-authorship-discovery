import copy
import json
import unittest
from jsonschema import ValidationError

from evidence import Rejected, dump_yaml, match_openapi, verify_observation
import experiment_common_integrations as exp
import prepare


SERVICE = 'rc-kubernetes-core'
TRACE_LIST = '0123456789abcdef0123456789abcdef'
TRACE_CREATE = 'fedcba9876543210fedcba9876543210'
PODS_TPL = '/api/v1/namespaces/{namespace}/pods'
CM_TPL = '/api/v1/namespaces/{namespace}/configmaps'


def synthetic_two_case_fixture():
    doc = {
        'openapi': '3.0.0',
        'paths': {
            PODS_TPL: {
                'get': {
                    'operationId': 'listCoreV1NamespacedPod',
                    'x-kubernetes-action': 'list',
                    'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'Pod'},
                }
            },
            '/api/v1/namespaces/{namespace}/pods/{name}': {
                'get': {
                    'operationId': 'readCoreV1NamespacedPod',
                    'x-kubernetes-action': 'get',
                    'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'Pod'},
                }
            },
            CM_TPL: {
                'post': {
                    'operationId': 'createCoreV1NamespacedConfigMap',
                    'x-kubernetes-action': 'post',
                    'x-kubernetes-group-version-kind': {'group': '', 'version': 'v1', 'kind': 'ConfigMap'},
                }
            },
        },
    }

    def make_span(trace_id, method, tpl, concrete_path):
        pairs = {'uri.full': 'http://127.0.0.1:8585' + concrete_path, 'http.method': method, 'query.string': 'empty'}
        data = [part for k, v in pairs.items() for part in ({'key': k}, v)]
        return [{
            'traceId': trace_id,
            'spanId': '0123456789abcdef',
            'attributes': {
                'operation.name': f'{method} {tpl}',
                'operation.method': method,
                'service.name': SERVICE,
                'service.version': 'v1.36.2',
            },
            'events': [{'name': 'invocation_received', 'attributes': {'data': data}}],
        }]

    inv_list = {
        'case': 'pods-list',
        'sdkMethod': 'k8s.io/client-go/kubernetes/typed/core/v1.PodInterface.List',
        'traceId': TRACE_LIST,
        'requests': [{'method': 'GET', 'path': f'/rest/{SERVICE}/v1.36.2/api/v1/namespaces/demo/pods', 'hasQuery': False, 'transportError': False, 'status': 200}],
        'sdkSuccess': True,
        'responseVerified': True,
    }
    inv_create = {
        'case': 'configmaps-create',
        'sdkMethod': 'k8s.io/client-go/kubernetes/typed/core/v1.ConfigMapInterface.Create',
        'traceId': TRACE_CREATE,
        'requests': [{'method': 'POST', 'path': f'/rest/{SERVICE}/v1.36.2/api/v1/namespaces/demo/configmaps', 'hasQuery': False, 'transportError': False, 'status': 200}],
        'sdkSuccess': True,
        'responseVerified': True,
    }
    sp_list = make_span(TRACE_LIST, 'GET', PODS_TPL, inv_list['requests'][0]['path'])
    sp_create = make_span(TRACE_CREATE, 'POST', CM_TPL, inv_create['requests'][0]['path'])
    return doc, (inv_list, sp_list), (inv_create, sp_create)


class CommonIntegrationsExperimentTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.core_schema, cls.common_ext, cls.k8s_ext = exp.load_pinned_schemas(check_only=False)

    def _positive_artifacts(self):
        doc, (inv_l, sp_l), (inv_c, sp_c) = synthetic_two_case_fixture()
        obs_l = verify_observation(inv_l, sp_l, doc, SERVICE, candidate=None)
        obs_c = verify_observation(inv_c, sp_c, doc, SERVICE, candidate=None)
        observations = [obs_l, obs_c]
        gen_prof = exp.emit_generic_profile(observations, prepare.OPENAPI_URL, 'v0.36.2')
        k8s_prof = exp.emit_k8s_profile(observations, 'v0.36.2')
        return doc, observations, gen_prof, k8s_prof, (inv_l, sp_l)

    def test_positive_control_validates_both_schemas_and_correlation(self):
        doc, observations, gen_prof, k8s_prof, _ = self._positive_artifacts()
        exp.validate_profile(gen_prof, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')
        exp.validate_profile(k8s_prof, self.core_schema, self.k8s_ext, exp.K8S_EXT_ID, 'kubernetes.api', 'api')
        exp.verify_semantic_correlation(gen_prof, observations, doc, prepare.OPENAPI_URL)

        rec_list = exp.recover_k8s_semantics_from_openapi(doc, 'GET', PODS_TPL)
        self.assertEqual(rec_list['verb'], 'list')
        self.assertEqual(rec_list['resource'], 'pods')
        self.assertEqual(rec_list['scope'], 'namespaced')

        rec_create = exp.recover_k8s_semantics_from_openapi(doc, 'POST', CM_TPL)
        self.assertEqual(rec_create['verb'], 'create')
        self.assertEqual(rec_create['resource'], 'configmaps')
        self.assertEqual(rec_create['scope'], 'namespaced')

    def test_negative_controls_synthetic_mutations_rejected(self):
        doc, observations, gen_prof, _, (inv_l, sp_l) = self._positive_artifacts()
        # Confirm unmodified positive control passes before testing mutations.
        exp.validate_profile(gen_prof, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')
        exp.verify_semantic_correlation(gen_prof, observations, doc, prepare.OPENAPI_URL)

        # 1. Wrong HTTP method
        bad_method = copy.deepcopy(gen_prof)
        bad_method['conditions'][0]['interface']['operations'][0]['method'] = 'PUT'
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(bad_method, observations, doc, prepare.OPENAPI_URL)

        # 2. Wrong path template
        bad_path = copy.deepcopy(gen_prof)
        bad_path['conditions'][0]['interface']['operations'][0]['path'] = '/api/v1/namespaces/{namespace}/secrets'
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(bad_path, observations, doc, prepare.OPENAPI_URL)

        # 3. Schema-valid but incorrect operation (passes schema, fails semantic correlation)
        wrong_op = copy.deepcopy(gen_prof)
        wrong_op['conditions'][0]['interface']['operations'][0]['path'] = '/api/v1/namespaces/{namespace}/pods/{name}'
        exp.validate_profile(wrong_op, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(wrong_op, observations, doc, prepare.OPENAPI_URL)

        # 4. Missing or ambiguous OpenAPI match
        with self.assertRaises(Rejected):
            match_openapi(doc, 'GET', '/api/v1/namespaces/demo/missing')
        ambig_doc = copy.deepcopy(doc)
        ambig_doc['paths']['/api/v1/namespaces/{ns}/pods'] = copy.deepcopy(doc['paths'][PODS_TPL])
        with self.assertRaises(Rejected):
            match_openapi(ambig_doc, 'GET', '/api/v1/namespaces/demo/pods')

        # 5. Missing or cross-trace evidence
        with self.assertRaises(Rejected):
            verify_observation(inv_l, [], doc, SERVICE)
        cross_sp = copy.deepcopy(sp_l)
        cross_sp[0]['traceId'] = '1' * 32
        with self.assertRaises(Rejected):
            verify_observation(inv_l, cross_sp, doc, SERVICE)

        # 6. Mismatched extension identity
        bad_ext = copy.deepcopy(gen_prof)
        bad_ext['extensions'] = ['https://runtimeconditions.io/extensions/rc/common-integrations/v1alpha2/runtimeconditions.extension.yaml']
        with self.assertRaises(Rejected):
            exp.validate_profile(bad_ext, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')

        # 7. Changed authoritative OpenAPI URI / checksum
        bad_uri = copy.deepcopy(gen_prof)
        bad_uri['conditions'][0]['interface']['spec']['uri'] = 'https://example.test/other.json'
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(bad_uri, observations, doc, prepare.OPENAPI_URL)
        self.assertNotEqual(exp.sha256_bytes(b'tampered'), exp.COMMON_EXT_SHA256)

        # 8. Accidental Microcks prefix in emitted path
        prefix_prof = copy.deepcopy(gen_prof)
        prefix_prof['conditions'][0]['interface']['operations'][0]['path'] = f'/rest/{SERVICE}/v1.36.2{PODS_TPL}'
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(prefix_prof, observations, doc, prepare.OPENAPI_URL)

        # 9. Concrete fixture value substituted for expected template
        concrete_prof = copy.deepcopy(gen_prof)
        concrete_prof['conditions'][0]['interface']['operations'][0]['path'] = '/api/v1/namespaces/demo/pods'
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(concrete_prof, observations, doc, prepare.OPENAPI_URL)

        # 10. Unsupported operationId/apiGroup/resource/scope fields rejected by api-http-interface
        for extra_field, val in (('operationId', 'listCoreV1NamespacedPod'), ('apiGroup', ''), ('resource', 'pods'), ('scope', 'namespaced')):
            with self.subTest(extra_field=extra_field):
                bad_op = copy.deepcopy(gen_prof)
                bad_op['conditions'][0]['interface']['operations'][0][extra_field] = val
                with self.assertRaises(ValidationError):
                    exp.validate_profile(bad_op, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')

        # 11. Incorrect kind or interface.type
        bad_kind = copy.deepcopy(gen_prof)
        bad_kind['conditions'][0]['kind'] = 'kubernetes.api'
        with self.assertRaises(Rejected):
            exp.validate_profile(bad_kind, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')
        bad_type = copy.deepcopy(gen_prof)
        bad_type['conditions'][0]['interface']['type'] = 'smtp'
        with self.assertRaises(Rejected):
            exp.validate_profile(bad_type, self.core_schema, self.common_ext, exp.COMMON_EXT_ID, 'api', 'http')

        # 12. Failed SDK call rejected as positive evidence
        failed_obs = copy.deepcopy(observations)
        failed_obs[0]['sdkSuccess'] = False
        with self.assertRaises(Rejected):
            exp.verify_semantic_correlation(gen_prof, failed_obs, doc, prepare.OPENAPI_URL)

    def test_determinism_and_port_namespace_invariance(self):
        doc, (inv_l, sp_l), (inv_c, sp_c) = synthetic_two_case_fixture()
        obs1 = [
            verify_observation(inv_l, sp_l, doc, SERVICE, candidate=None),
            verify_observation(inv_c, sp_c, doc, SERVICE, candidate=None),
        ]
        y1 = dump_yaml(exp.emit_generic_profile(obs1, prepare.OPENAPI_URL, 'v0.36.2'))
        y2 = dump_yaml(exp.emit_generic_profile(obs1, prepare.OPENAPI_URL, 'v0.36.2'))
        self.assertEqual(y1, y2)

        # Vary Microcks port and fixture namespace -> generic Condition YAML remains identical
        inv_l_alt = copy.deepcopy(inv_l)
        inv_l_alt['requests'][0]['path'] = f'/rest/{SERVICE}/v1.36.2/api/v1/namespaces/other-ns/pods'
        sp_l_alt = copy.deepcopy(sp_l)
        sp_l_alt[0]['events'][0]['attributes']['data'][1] = 'http://127.0.0.1:19999' + inv_l_alt['requests'][0]['path']
        obs_alt = [
            verify_observation(inv_l_alt, sp_l_alt, doc, SERVICE, candidate=None),
            verify_observation(inv_c, sp_c, doc, SERVICE, candidate=None),
        ]
        y_alt = dump_yaml(exp.emit_generic_profile(obs_alt, prepare.OPENAPI_URL, 'v0.36.2'))
        self.assertEqual(y1, y_alt)


if __name__ == '__main__':
    unittest.main()
