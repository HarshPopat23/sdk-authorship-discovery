"""Tests for the bounded common-integrations coverage study."""
from __future__ import annotations

import json
from pathlib import Path
import tempfile
import unittest

import coverage_study as cs
from evidence import Rejected


class CoverageStudyTests(unittest.TestCase):
    def test_matrix_completeness_and_categories(self) -> None:
        ids = [c.id for c in cs.MATRIX_CASES]
        self.assertEqual(len(ids), len(set(ids)))
        categories = {c.category for c in cs.MATRIX_CASES}
        self.assertEqual(
            categories,
            {
                'http_operations',
                'parameters_constraints',
                'bodies_responses',
                'behavior_patterns',
                'k8s_semantics',
                'openapi_variations',
                'non_k8s_sdk',
            },
        )
        for c in cs.MATRIX_CASES:
            self.assertIn(c.expected_a, cs.A_STATUSES)
            self.assertIn(c.expected_b, cs.B_STATUSES)
            self.assertIn(c.expected_c, cs.C_STATUSES)

    def test_offline_study_and_paired_collisions(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / 'out'
            report = cs.run_study(host=None, out_dir=out_dir)
            self.assertEqual(report['counts']['total'], len(cs.MATRIX_CASES))
            by_id = {r['id']: r for r in report['results']}

            # Paired query collision: identical generic operations despite distinct query requirements.
            q1 = by_id['param-query-required-limit']
            q2 = by_id['param-query-collision-filter']
            self.assertEqual(q1['invocationOrigin'], 'raw_http_synthetic')
            self.assertEqual(q1['backend'], 'controlled_local_server')
            self.assertEqual(q1['operations'], q2['operations'])
            self.assertEqual(q1['b_status'], 'representation_collision')
            self.assertEqual(q1['c_status'], 'adapter_not_exercised')

            # Paired header collision: identical generic operations despite distinct header requirements.
            h1 = by_id['param-header-required-idempotency']
            h2 = by_id['param-header-collision-audit']
            self.assertEqual(h1['operations'], h2['operations'])
            self.assertEqual(h1['b_status'], 'representation_collision')
            self.assertEqual(h1['c_status'], 'adapter_not_exercised')

            # Malformed 200 separates request correlation, HTTP 200, raw-HTTP parsing failure, and N/A SDK decode.
            mal = by_id['body-malformed-200']
            self.assertEqual(mal['controlKind'], 'expected_negative_control')
            self.assertEqual(mal['a_status'], 'raw_http_correlated')
            self.assertEqual(mal['requestCorrelation'], 'matched')
            self.assertEqual(mal['httpStatus'], 200)
            self.assertEqual(mal['sdkDecodeOutcome'], 'not_applicable_raw_http')
            self.assertEqual(mal['responseVerification'], 'failed')
            self.assertEqual(mal['details']['responseParsingOutcome'], 'failed')

            # Serialization and subresource details preserved in OpenAPI / path.
            self.assertEqual(by_id['param-query-repeated-tags']['b_status'], 'represented_via_referenced_spec')
            self.assertEqual(by_id['openapi-duplicate-operationid-reject']['b_status'], 'rejected_input')
            self.assertEqual(by_id['openapi-cyclic-missing-ref-reject']['b_status'], 'rejected_input')

            # Multi-request pagination & async 202+poll capture 2 spans per call.
            self.assertEqual(by_id['behavior-pagination-multirequest']['details']['spanCount'], 2)
            self.assertEqual(by_id['behavior-async-202-poll']['details']['spanCount'], 2)
            self.assertEqual(by_id['behavior-sse-stream-bounded']['details']['eventsReceived'], 2)

            # Non-K8s SDK probes distinguish real go-github discovery failure, handwritten go-github call, and synthetic fixture.
            nk_syn = by_id['nonk8s-synthetic-sdk-discovery-reject']
            self.assertEqual(nk_syn['invocationOrigin'], 'generated_synthetic_sdk')
            self.assertEqual(nk_syn['a_status'], 'generation_unsupported')
            self.assertEqual(nk_syn['b_status'], 'not_assessed')
            self.assertEqual(nk_syn['controlKind'], 'expected_negative_control')

            nk_probe = by_id['nonk8s-gogithub-discovery-probe']
            self.assertEqual(nk_probe['invocationOrigin'], 'generated_real_sdk')
            self.assertIn(nk_probe['a_status'], ('generation_unsupported', 'not_run'))
            if nk_probe['a_status'] == 'generation_unsupported':
                self.assertEqual(nk_probe['b_status'], 'not_assessed')

            nk_hw = by_id['nonk8s-gogithub-handwritten-get']
            self.assertEqual(nk_hw['invocationOrigin'], 'handwritten_real_sdk')
            self.assertIn(nk_hw['a_status'], ('handwritten_and_correlated', 'not_run'))

            # No platform adapter was exercised in any case; executed rows must match expectedA and httpStatus.
            manifest_by_id = {c.id: c for c in cs.MATRIX_CASES}
            for r in report['results']:
                self.assertIn(r['c_status'], ('adapter_not_exercised', 'inconclusive'))
                if r['a_status'] != 'not_run':
                    self.assertEqual(r['a_status'], manifest_by_id[r['id']].expected_a, r['id'])
                if 'status' in r['details']:
                    self.assertEqual(r['httpStatus'], r['details']['status'], r['id'])

            for fname in ('matrix.json', 'results.json', 'summary.md', 'representative-profiles.yaml'):
                self.assertTrue((out_dir / fname).is_file(), fname)

    def test_determinism_offline(self) -> None:
        with tempfile.TemporaryDirectory() as t1, tempfile.TemporaryDirectory() as t2:
            d1, d2 = Path(t1), Path(t2)
            cs.run_study(host=None, out_dir=d1)
            cs.run_study(host=None, out_dir=d2)
            for fname in ('matrix.json', 'results.json', 'summary.md', 'representative-profiles.yaml'):
                self.assertEqual((d1 / fname).read_text(encoding='utf-8'), (d2 / fname).read_text(encoding='utf-8'))

    def test_openapi_negative_and_dialect_guards(self) -> None:
        with self.assertRaises(Rejected):
            cs.validate_openapi_document({
                'openapi': '3.0.3',
                'paths': {
                    '/a': {'get': {'operationId': 'dup'}},
                    '/b': {'get': {'operationId': 'dup'}},
                },
            })
        with self.assertRaises(Rejected):
            cs.resolve_schema_refs({'$ref': 'https://unpinned.example.invalid/item.json#/Item'}, {}, pinned_registry={})
        with self.assertRaises(Rejected):
            cs.resolve_schema_refs(
                {'$ref': '#/components/schemas/A'},
                {'components': {'schemas': {'A': {'$ref': '#/components/schemas/B'}, 'B': {'$ref': '#/components/schemas/A'}}}},
            )
        with self.assertRaises(Rejected):
            cs.validate_payload_for_dialect(
                {'value': 123},
                {'type': 'object', 'required': ['value'], 'properties': {'value': {'type': ['string', 'null']}}},
                {'openapi': '3.1.0'},
            )


if __name__ == '__main__':
    unittest.main()
