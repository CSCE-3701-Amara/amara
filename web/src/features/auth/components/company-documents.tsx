"use client";

import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback } from "@/shared/ui/workspace";

export function CompanyDocuments({ companyId }: { companyId: string }) {
  const documents = useApiResource<{ data: { id: string; filename: string }[] }>(
    `/v1/companies/${resourceId(companyId)}/documents`,
  );
  return (
    <section aria-label="Company documents">
      <h2>Company documents</h2>
      <ApiFeedback error={documents.error} retry={documents.reload} />
      {documents.loading ? <p>Loading documents…</p> : documents.data?.data.length ? (
        <ul>{documents.data.data.map((document) => (
          <li key={document.id}>
            <a href={`/v1/companies/${resourceId(companyId)}/documents/${resourceId(document.id)}`} download>
              {document.filename}
            </a>
          </li>
        ))}</ul>
      ) : !documents.error && <p>No documents shared with you.</p>}
    </section>
  );
}
