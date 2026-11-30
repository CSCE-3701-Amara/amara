"use client";

import Link from "next/link";
import { resourceId } from "@/shared/lib/api-client";
import type { CompanyProfile } from "@/shared/lib/contract.types";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { JobInterestActions } from "./job-interest-actions";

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
          <JobInterestActions companyId={id} />
        </>
      )}
      <Link href="/candidate/jobs/following">Followed companies</Link>
    </section>
  );
}
