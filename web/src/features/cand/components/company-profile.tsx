"use client";

import Link from "next/link";
import { CompanyDocuments } from "@/features/auth/components/company-documents";
import { resourceId } from "@/shared/lib/api-client";
import type { CompanyProfile } from "@/shared/lib/contract.types";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { JobInterestActions } from "./job-interest-actions";
import { ReportEntity } from "@/features/auth/components/report-entity";

export function CandidateCompanyProfile({ id }: { id: string }) {
  const { data: company, loading, error, reload } = useApiResource<CompanyProfile>(
    `/v1/companies/${resourceId(id)}`,
  );
  return (
    <section>
      <h1>{company?.displayName || company?.legalName || "Company profile"}</h1>
      <BusyState loading={loading} />
      <ApiFeedback error={error} retry={reload} />
      {company && (
        <>
          {company.description && <p>{company.description}</p>}
          <CompanyDocuments companyId={id} />
          <JobInterestActions companyId={id} />
          <ReportEntity
            targetType="company"
            targetId={id}
            targetLabel={company.displayName || company.legalName}
          />
          <section aria-labelledby="company-postings-title">
            <h2 id="company-postings-title">Open positions</h2>
            {company.postings?.length ? (
              <ul>
                {company.postings.map((posting) => (
                  <li key={posting.id}>
                    <Link href={`/candidate/jobs/${resourceId(posting.id)}`}>
                      {posting.title}
                    </Link>
                    {posting.location && <span> · {posting.location}</span>}
                    {posting.seniorityLevel && <span> · {posting.seniorityLevel}</span>}
                    {posting.employmentType && <span> · {posting.employmentType}</span>}
                  </li>
                ))}
              </ul>
            ) : (
              <p>No open positions are listed right now.</p>
            )}
          </section>
        </>
      )}
      <Link href="/candidate/jobs/following">Followed companies</Link>
    </section>
  );
}
