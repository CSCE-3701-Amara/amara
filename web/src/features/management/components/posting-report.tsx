"use client";

import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  EmptyState,
  ProductHeading,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import styles from "./posting-report.module.css";

type AdminReport = {
  countsByStatus: Record<string, number>;
  applicationCountsByStatus: Record<string, number>;
  companyRegistrationCountsByStatus: Record<string, number>;
  accountCounts: Record<string, number>;
};

const requiredPostings = ["draft", "published", "archived"];
const requiredApplications = ["admitted", "screened_out"];
const requiredRegistrations = ["pending_review", "approved", "rejected"];
const requiredAccounts = ["companies", "candidates", "interviewers"];

function statusLabel(status: string) {
  return status.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function isCountMap(value: unknown): value is Record<string, number> {
  return !!value
    && typeof value === "object"
    && Object.values(value).every((count) => Number.isSafeInteger(count) && count >= 0);
}

function isAdminReport(value: AdminReport | undefined): value is AdminReport {
  return !!value
    && isCountMap(value.countsByStatus)
    && isCountMap(value.applicationCountsByStatus)
    && isCountMap(value.companyRegistrationCountsByStatus)
    && isCountMap(value.accountCounts)
    && requiredPostings.every((status) => status in value.countsByStatus)
    && requiredApplications.every((status) => status in value.applicationCountsByStatus)
    && requiredRegistrations.every((status) => status in value.companyRegistrationCountsByStatus)
    && requiredAccounts.every((account) => account in value.accountCounts);
}

export function PostingReport() {
  const report = useApiResource<AdminReport>("/v1/admin/reports/job-postings");
  const data = isAdminReport(report.data) ? report.data : undefined;
  const statusSections = data
    ? [
        { id: "posting-counts", title: "Postings by status", counts: data.countsByStatus },
        { id: "application-counts", title: "Applications by status", counts: data.applicationCountsByStatus },
        { id: "registration-counts", title: "Company registrations by status", counts: data.companyRegistrationCountsByStatus },
      ]
    : [];

  return (
    <>
      <ProductHeading
        title="Admin report"
        description="System administration · Platform-wide analytics"
        gradient
        compact
        artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }}
      />
      <p className={styles.description}>
        Metrics summarize non-deleted accounts and postings, application outcomes,
        and company registration decisions across the platform.
      </p>
      <BusyState loading={report.loading} />
      <ApiFeedback error={report.error} retry={report.reload} />
      {data && (
        <section className={styles.section} aria-labelledby="account-counts-heading">
          <h2 id="account-counts-heading">Accounts</h2>
          <dl className={styles.metrics}>
            {requiredAccounts.map((account) => (
              <div key={account}>
                <dt>{statusLabel(account)}</dt>
                <dd>{data.accountCounts[account]}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}
      {statusSections.map((section) => (
        <section className={styles.section} key={section.id} aria-labelledby={`${section.id}-heading`}>
          <h2 id={`${section.id}-heading`}>{section.title}</h2>
          <dl className={styles.metrics}>
            {Object.keys(section.counts).map((status) => (
              <div key={status}>
                <dt>{statusLabel(status)}</dt>
                <dd>{section.counts[status]}</dd>
              </div>
            ))}
          </dl>
        </section>
      ))}
      {!report.loading && !report.error && report.data && !data && (
        <EmptyState
          title="Report data unavailable"
          description="The server returned analytics in an unexpected format. Try loading the report again."
        />
      )}
      <WorkspaceFooter />
    </>
  );
}
