# Microcks 1.16.0 response-alias failure

The first optional-query run selected fixtures but failed SDK decoding for 23 cases.
YAML reused a response object via an alias; the secondary importer selected a response
without a media type/body. Separate response dictionaries fixed this. The serialization
regression test verifies no AliasEvent is emitted. The duplicated failed full-run dump
has been removed; final per-candidate evidence and historical baseline remain.

Minimal shape of the failed artifact (illustrative, not new live evidence):

```yaml
operations:
  PATCH /items/{name}:
    baseline:
      response: &response
        status: '200'
        mediaType: application/json
        body: '{}'
    optional:
      response: *response
```
