# Pipeline Studio

Hiring Managers design a directed graph by adding assessment or live-interview stages, setting their configuration, and connecting them. Saving an unpublished draft preserves unfinished work. Validation reports issues before publication, including invalid schedules, missing configuration, and cycles.

## API

The company session must own the posting.

- `GET /v1/pipeline-versions/:versionId/graph` reads the graph. Existing linear pipelines are returned with sequential connections.
- `PUT /v1/pipeline-versions/:versionId/graph` saves the draft envelope with `stages`, `links`, and `revision`. The response returns the draft with its new revision. Stage keys in the draft can remain client-generated.
- `POST /v1/pipeline-versions/:versionId/graph/validate` returns graph issues without saving.
- `POST /v1/pipeline-versions/:versionId/publish` validates and publishes a saved draft. Pass the reviewed draft revision to detect intervening saves.
- `POST /v1/jobs/:id/pipeline/draft` opens an existing unpublished draft or copies the latest published version, including its module snapshots and connections.

Draft saves reject duplicate or missing stage IDs, invalid link references, duplicate or self-links, and graphs over 100 stages or 1,000 links. Publication materializes the validated graph into stage records and module snapshots. Published and superseded versions are read-only.

## Application behavior

Applications enter the version that is published at admission to the pipeline. Every root stage starts independently subject to its schedule. Joins require all incoming stages to pass. Existing applications stay pinned to their original version when a new version is published.

See the [integration verification](integration-verification-2026-12-02.md#verification-evidence) for the save, reload, publication, and version-pinning checks.
