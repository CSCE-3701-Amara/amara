"use client";

import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback } from "@/shared/ui/workspace";

export function CandidateDocuments({ candidateId, shareToken }: { candidateId?: string; shareToken?: string }) {
  const path = shareToken
    ? `/v1/candidates/shared/${resourceId(shareToken)}/documents`
    : candidateId ? `/v1/candidates/${resourceId(candidateId)}/documents` : null;
  const documents = useApiResource<{ data: { id: string; filename: string }[] }>(path);
  return (
    <section aria-label="Supporting documents">
      <h2>Supporting documents</h2>
      <ApiFeedback error={documents.error} retry={documents.reload} />
      {documents.loading ? <p>Loading documents…</p> : documents.data?.data.length ? (
        <ul>{documents.data.data.map((document) => (
          <li key={document.id}>
            <a href={`${path}/${resourceId(document.id)}`} download>{document.filename}</a>
          </li>
        ))}</ul>
      ) : !documents.error && <p>No documents uploaded yet.</p>}
    </section>
  );
}
