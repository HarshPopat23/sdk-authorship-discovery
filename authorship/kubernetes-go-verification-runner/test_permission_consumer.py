"""Focused positive and negative tests for isolated Pod List vs Watch permission derivation."""
from __future__ import annotations

import copy
import json
from pathlib import Path
import tempfile
import unittest

from permission_consumer import derive_permissions
import permission_experiment as pe
import prepare


class PermissionConsumerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.openapi_path = prepare.prepare(check=True)
        cls.openapi_doc = json.loads(cls.openapi_path.read_text(encoding='utf-8'))
        cls.base_condition = {
            'name': 'pods-op',
            'kind': 'api',
            'interface': {
                'type': 'http',
                'spec': {'format': 'openapi', 'uri': prepare.OPENAPI_URL},
                'operations': [{'method': 'GET', 'path': '/api/v1/namespaces/{namespace}/pods'}],
            },
        }

    def test_identical_inputs_produce_identical_ambiguous_result(self) -> None:
        r1 = derive_permissions(self.base_condition, self.openapi_doc)
        r2 = derive_permissions(copy.deepcopy(self.base_condition), self.openapi_doc)
        self.assertEqual(r1, r2)
        self.assertEqual(r1['status'], 'ambiguous')
        self.assertEqual(r1['candidateVerbs'], ['list', 'watch'])
        self.assertIsNone(r1['actionablePolicy'])
        self.assertTrue(r1['k8sInterpretation'])
        self.assertTrue(any('watch' in m for m in r1['missingInformation']))

    def test_renaming_condition_cannot_change_derived_permissions(self) -> None:
        c_list = copy.deepcopy(self.base_condition)
        c_list['name'] = 'pods-list'
        c_watch = copy.deepcopy(self.base_condition)
        c_watch['name'] = 'pods-watch'
        self.assertEqual(
            derive_permissions(c_list, self.openapi_doc),
            derive_permissions(c_watch, self.openapi_doc),
        )

    def test_isolated_subprocess_does_not_read_external_capture_files(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / 'exp'
            report = pe.run_experiment(namespace='perm-demo', out_dir=out_dir)
            self.assertTrue(report['genericInterfaceComparison']['identicalInterfaceContent'])
            self.assertEqual(report['consumerResults']['listConditionDerived']['status'], 'ambiguous')
            self.assertEqual(report['consumerResults']['watchConditionDerived']['status'], 'ambiguous')
            self.assertEqual(
                report['consumerResults']['listConditionDerived'],
                report['consumerResults']['watchConditionDerived'],
            )
            # Remove external capture/summary files and verify isolated subprocess output is unchanged.
            (out_dir / 'captures.json').unlink()
            (out_dir / 'experiment-summary.json').unlink()
            isolated = pe.run_consumer_isolated(self.base_condition, self.openapi_path)
            self.assertEqual(isolated, report['consumerResults']['listConditionDerived'])

    def test_optional_watch_and_x_k8s_action_list_do_not_resolve_ambiguity(self) -> None:
        synthetic_doc = {
            'openapi': '3.0.3',
            'paths': {
                '/api/v1/namespaces/{namespace}/pods': {
                    'get': {
                        'x-kubernetes-action': 'list',
                        'x-kubernetes-group-version-kind': {'group': '', 'kind': 'Pod', 'version': 'v1'},
                        'parameters': [{'name': 'watch', 'in': 'query', 'required': False, 'schema': {'type': 'boolean'}}],
                    }
                }
            },
        }
        res = derive_permissions(self.base_condition, synthetic_doc)
        self.assertEqual(res['status'], 'ambiguous')
        self.assertIsNone(res['actionablePolicy'])
        self.assertEqual(res['candidateVerbs'], ['list', 'watch'])

    def test_missing_or_non_k8s_openapi_operations_unsupported(self) -> None:
        missing_cond = copy.deepcopy(self.base_condition)
        missing_cond['interface']['operations'] = [{'method': 'GET', 'path': '/api/v1/does-not-exist'}]
        self.assertEqual(derive_permissions(missing_cond, self.openapi_doc)['status'], 'unsupported')

        non_k8s_doc = {'openapi': '3.0.3', 'paths': {'/items': {'get': {'responses': {'200': {'description': 'ok'}}}}}}
        non_k8s_cond = copy.deepcopy(self.base_condition)
        non_k8s_cond['interface']['operations'] = [{'method': 'GET', 'path': '/items'}]
        self.assertEqual(derive_permissions(non_k8s_cond, non_k8s_doc)['status'], 'unsupported')

    def test_invalid_inputs_rejected(self) -> None:
        bad = copy.deepcopy(self.base_condition)
        bad['interface']['operations'] = []
        self.assertEqual(derive_permissions(bad, self.openapi_doc)['status'], 'invalid_input')
        self.assertIsNone(derive_permissions(bad, self.openapi_doc)['actionablePolicy'])


if __name__ == '__main__':
    unittest.main()
