"use client";

import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  EmptyState,
  ProductHeading,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import styles from "./posting-report.module.css";

type PostingReport = { countsByStatus: Record<string, number> };

const requiredStatuses = ["draft", "published", "archived"];

function statusLabel(status: string) {
  return status.replaceAll("_", " ").replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function isPostingReport(value: PostingReport | undefined): value is PostingReport {
  if (!value || !value.countsByStatus || typeof value.countsByStatus !== "object") return false;
  return requiredStatuses.every((status) => Number.isSafeInteger(value.countsByStatus[status]) && value.countsByStatus[status] >= 0)
    && Object.values(value.countsByStatus).every((count) => Number.isSafeInteger(count) && count >= 0);
}

export function PostingReport() {
  const report = useApiResource<PostingReport>("/v1/admin/reports/job-postings");
  const counts = isPostingReport(report.data) ? report.data.countsByStatus : undefined;
  const statuses = counts
    ? [...new Set([...requiredStatuses, ...Object.keys(counts)])]
    : [];

  return (
    <>
      <ProductHeading
        title="Job posting report"
        description="System administration · All companies"
        gradient
        compact
        artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }}
      />
      <p className={styles.description}>
        Counts include non-deleted postings across every company. Draft, published,
        and archived statuses are shown even when their count is zero.
      </p>
      <BusyState loading={report.loading} />
      <ApiFeedback error={report.error} retry={report.reload} />
      {counts && (
        <section className={styles.section} aria-labelledby="posting-counts-heading">
          <h2 id="posting-counts-heading">Postings by status</h2>
          <dl className={styles.metrics}>
            {statuses.map((status) => (
              <div key={status}>
                <dt>{statusLabel(status)}</dt>
                <dd>{counts[status] ?? 0}</dd>
              </div>
            ))}
          </dl>
        </section>
      )}
      {!report.loading && !report.error && report.data && !counts && (
        <EmptyState
          title="Report data unavailable"
          description="The server returned counts in an unexpected format. Try loading the report again."
        />
      )}
      <WorkspaceFooter />
    </>
  );
}
