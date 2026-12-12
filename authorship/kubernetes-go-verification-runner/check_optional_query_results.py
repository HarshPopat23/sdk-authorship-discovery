"""Reconcile saved optional-query live evidence against the unchanged #20 baseline."""
from __future__ import annotations

import argparse
from collections import Counter
import json
from pathlib import Path

import yaml

from apiexamples import atomic_write_text, sha256_bytes
from evidence import match_openapi
from microcks_apiexamples_experiment import correlate_requests, validate_full_controls, validate_stage_calls
from mockspec import validate_against_openapi_schema
import prepare

ROOT = Path(__file__).resolve().parent


def counts(invocations: list[dict]) -> dict:
    return {
        'totalCandidates': len(invocations),
        'requestEmitting': sum(bool(i.get('requests')) for i in invocations),
        'allObservedRequestsMatched': sum(i['invocationMatchClassification'] == 'all_observed_requests_matched' for i in invocations),
        'responseSelected': sum('response_selected' in i['dispatchOutcomes'] for i in invocations),
        'sdkSuccess': sum(i['sdkSuccess'] for i in invocations),
        'responseVerified': sum(i['responseVerified'] for i in invocations),
        'sdkAndResponseSuccess': sum(i['sdkSuccess'] and i['responseVerified'] for i in invocations),
    }


def reconcile(directory: Path, baseline_path: Path) -> dict:
    baseline = json.loads(baseline_path.read_bytes())
    current = json.loads((directory / 'full' / 'experiment-results.json').read_bytes())
    old = baseline['runResults']['generatedInvocations']
    new = current['runResults']['generatedInvocations']
    errors = []

    def require(condition, reason):
        if not condition:
            errors.append(reason)

    old_by_id = {i['ruleId']: i for i in old}
    new_by_id = {i['ruleId']: i for i in new}
    manifest_ids = {i['ruleId'] for i in json.loads((ROOT / 'results' / 'cases.json').read_bytes())['cases']}
    require(len(old_by_id) == len(old) and len(new_by_id) == len(new), 'duplicate candidate IDs')
    require(old_by_id.keys() == new_by_id.keys() == manifest_ids, 'candidate ID sets differ')
    old_success = {i['ruleId'] for i in old if i['sdkSuccess'] and i['responseVerified']}
    new_success = {i['ruleId'] for i in new if i['sdkSuccess'] and i['responseVerified']}
    require(not old_success - new_success, 'previously successful candidates regressed')
    old_counts, new_counts = counts(old), counts(new)
    require((old_counts['totalCandidates'], old_counts['requestEmitting'], old_counts['allObservedRequestsMatched'],
             old_counts['sdkAndResponseSuccess']) == (159, 159, 153, 130), 'saved baseline differs from #20 accounting')
    require(new_counts['requestEmitting'] == old_counts['requestEmitting'], 'request-emitting candidates changed')
    for inv in new:
        require(inv.get('requestCorrelation', {}).get('complete') and correlate_requests(inv['requests'], inv['traceSummary'])['complete'],
                f"incomplete trace correlation: {inv['ruleId']}")
        require(inv['requestCount'] == len(inv['requests']), f"request count differs: {inv['ruleId']}")
        if inv['ruleId'] in new_success:
            require(inv['matchedRequestCount'] == inv['requestCount'] and 'response_selected' in inv['dispatchOutcomes'],
                    f"success lacks routing/response selection evidence: {inv['ruleId']}")
    require(sum(current['invocationReconciliation']['byFailureCategory'].values()) == len(new), 'failure accounting differs')
    require(dict(Counter(i['failureCategory'] for i in new)) == current['invocationReconciliation']['byFailureCategory'],
            'saved failure category totals differ from invocations')
    for key, measured in (('totalCompiledCandidates', 'totalCandidates'), ('invocationsEmittingHttpRequests', 'requestEmitting'),
                          ('sdkSuccessCount', 'sdkSuccess'), ('responseVerifiedCount', 'responseVerified')):
        require(current['invocationReconciliation'][key] == new_counts[measured], f'saved {key} total differs from invocations')

    stages = {}
    for stage in ('no-examples', 'examples-without-put', 'examples-with-put'):
        data = json.loads((directory / stage / f'stage-{stage}.json').read_bytes())
        stage_errors = validate_stage_calls(stage, data['calls'])
        errors.extend(stage_errors)
        stages[stage] = [{'ruleId': i['ruleId'], 'httpStatuses': i['httpStatuses'], 'sdkSuccess': i['sdkSuccess'],
                          'responseVerified': i['responseVerified'], 'matchedRequestCount': i['matchedRequestCount']}
                         for i in data['calls']]
    errors.extend(validate_full_controls(current['runResults']))

    document = json.loads(prepare.prepare(check=True).read_bytes())
    examples = yaml.safe_load((directory / 'full' / 'generated-apiexamples.yaml').read_bytes())
    affected = [i['ruleId'] for i in old if i['failureCategory'] == 'example_argument_dispatch_mismatch']
    require(len(affected) == 23, 'baseline affected candidate set differs')
    optional = []
    for rule_id in affected:
        inv = new_by_id.get(rule_id)
        if not inv or len(inv['requests']) != 1:
            require(False, f'missing single-request optional-query invocation: {rule_id}')
            continue
        req = inv['requests'][0]
        prefix = '/rest/Kubernetes/unversioned'
        template, operation = match_openapi(document, req['method'], req['path'][len(prefix):])
        parameters = document['paths'][template].get('parameters', []) + operation.get('parameters', [])
        declared = {(p.get('in'), p.get('name')): p for p in parameters}
        force = declared.get(('query', 'force'))
        require(force and not force.get('required') and force.get('schema', {}).get('type') == 'boolean',
                f'missing declared optional boolean force: {rule_id}')
        if force:
            validate_against_openapi_schema(document, force['schema'], False)
        op_examples = examples['operations'][f'{req["method"]} {template}']
        base_params = op_examples['generated-fixture']['request'].get('parameters', {})
        variant_params = op_examples['generated-optional-query-fixture']['request']['parameters']
        require('force' not in base_params and variant_params.get('force') == 'false', f'fixture policy differs: {rule_id}')
        observed = inv['requestCorrelation']['requests']
        selected = sorted({name for op in observed for name in op['selectedFixtureNames']})
        require(req['method'] == 'PATCH' and req.get('queryValues', {}).get('force') == ['false'], f'force=false not sent: {rule_id}')
        require(len(observed) == 1 and observed[0].get('queryValues', {}).get('force') == ['false'], f'force=false not traced: {rule_id}')
        require(selected == ['generated-optional-query-fixture'], f'wrong selected fixture: {rule_id}')
        require(rule_id in new_success and inv['httpStatuses'] == [200], f'optional-query call did not succeed: {rule_id}')
        optional.append({'ruleId': rule_id, 'route': f'PATCH {template}', 'operationId': operation['operationId'],
                         'traceId': inv['traceId'], 'queryValues': req.get('queryValues'), 'forceSchema': force.get('schema') if force else None,
                         'selectedFixtures': selected, 'httpStatuses': inv['httpStatuses'], 'sdkSuccess': inv['sdkSuccess'],
                         'responseVerified': inv['responseVerified']})

    ordinary_patch = [i['ruleId'] for i in old if i.get('requests') and i['requests'][0]['method'] == 'PATCH'
                      and not i['requests'][0].get('hasQuery') and i['ruleId'] in old_success]
    require(bool(ordinary_patch) and all(i in new_success for i in ordinary_patch), 'query-absent PATCH regressed')
    for rule_id in ordinary_patch:
        req = new_by_id[rule_id]['requests'][0]
        require(req['method'] == 'PATCH' and not req.get('hasQuery') and req['path'] == old_by_id[rule_id]['requests'][0]['path'],
                f'query-absent PATCH request changed: {rule_id}')
        require(new_by_id[rule_id]['requestCorrelation']['requests'][0]['selectedFixtureNames'] == ['generated-fixture'],
                f'query-absent PATCH did not select baseline fixture: {rule_id}')
    unmatched = {i['ruleId'] for i in old if i['failureCategory'] == 'unmatched_route_or_missing_example'}
    require(len(unmatched) == 6 and all(i.startswith('componentstatuses-') for i in unmatched), 'baseline unmatched set differs')
    require(set(new_by_id) - new_success == unmatched, 'remaining failures differ from baseline ComponentStatus set')
    for rule_id in unmatched:
        inv = new_by_id.get(rule_id, {})
        require(inv.get('httpStatuses') == [404] and inv.get('matchedRequestCount') == 0,
                f'ComponentStatus outcome changed: {rule_id}')
    return {'baselineFile': str(baseline_path.relative_to(ROOT)), 'baselineSha256': sha256_bytes(baseline_path.read_bytes()),
            'before': old_counts, 'after': new_counts, 'previouslySuccessfulAndStillSuccessful': sorted(old_success & new_success),
            'newlySuccessful': sorted(new_success - old_success), 'regressions': sorted(old_success - new_success),
            'stillUnsuccessful': sorted(set(new_by_id) - new_success), 'optionalQueryCases': optional,
            'queryAbsentPatchCases': ordinary_patch, 'stageOutcomes': stages, 'errors': errors, 'accepted': not errors}


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--results', type=Path, default=ROOT / 'results' / 'optional-query-verification')
    parser.add_argument('--baseline', type=Path, default=ROOT / 'results' / 'microcks-apiexamples-improved' / 'experiment-results.json')
    args = parser.parse_args()
    report = reconcile(args.results, args.baseline)
    atomic_write_text(args.results / 'reconciliation.json', json.dumps(report, indent=2, sort_keys=True) + '\n')
    print(json.dumps({k: report[k] for k in ('before', 'after', 'regressions', 'errors')}, indent=2))
    if report['errors']:
        raise SystemExit(1)
    print('OPTIONAL QUERY EVIDENCE VERIFIED')
