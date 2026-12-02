"use client";
import { toError } from "@/shared/lib/errors";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiRequest, queryString, resourceId } from "@/shared/lib/api-client";
import { applyToPosting } from "@/features/job/api/job.api";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import { ProductHeading, StatusBadge } from "@/shared/ui/product-ui";
import type { ApplicationSubmission } from "@/features/job/types/job.types";
import type { FeedJob, FeedPage } from "../types/cand.types";
import { employmentLabel, salaryLabel, workModeLabel } from "./job-card";
import { JobInterestActions } from "./job-interest-actions";
import styles from "./candidate.module.css";

type ApplyDisposition =
  | "already-applied"
  | "closed"
  | "full"
  | "not-open-yet"
  | "deadline-passed"
  | "archived";
const applyDispositionByCode: Record<string, ApplyDisposition> = {
  duplicate_application: "already-applied",
  posting_closed: "closed",
  application_limit_reached: "full",
  application_not_open_yet: "not-open-yet",
  application_deadline_passed: "deadline-passed",
  posting_archived: "archived",
};
const applyDispositionCopy: Record<ApplyDisposition, { title: string; message: string }> = {
  "already-applied": {
    title: "Already applied",
    message: "You’ve already submitted an application for this role. Follow its progress under My applications.",
  },
  closed: {
    title: "Applications closed",
    message: "This posting is not accepting applications.",
  },
  full: {
    title: "Application limit reached",
    message: "This role has reached its application limit and is no longer accepting submissions.",
  },
  "not-open-yet": {
    title: "Applications have not opened",
    message: "The application opening time has not arrived yet.",
  },
  "deadline-passed": {
    title: "Application deadline passed",
    message: "The application deadline has passed, so this posting cannot accept your submission.",
  },
  archived: {
    title: "Posting archived",
    message: "The hiring team archived this posting, so it cannot accept applications.",
  },
};

/** Resolve candidate details through the authenticated feed, never the company-only posting read. */
export function PostingDetail({ id }: { id: string }) {
  const params = useSearchParams();
  const title = params.get("title") || "";
  const feed = params.get("source") === "saved" ? "saved" : "feed";
  const [revision, setRevision] = useState(0);
  const key = `${id}:${title}:${feed}:${revision}`;
  const [result, setResult] = useState<{
    key: string;
    job?: FeedJob;
    applicationsNotOpenYet?: boolean;
    error?: Error;
  }>();
  const [application, setApplication] = useState<ApplicationSubmission>();
  const [applyError, setApplyError] = useState<Error>();
  const [applyDisposition, setApplyDisposition] =
    useState<ApplyDisposition>();
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  useEffect(() => {
    const request = new AbortController();
    async function load() {
      try {
        let cursor: string | undefined;
        const seen = new Set<string>();
        do {
          const page = await apiRequest<FeedPage>(
            `/v1/jobs/${feed}${queryString({ title, limit: 100, cursor })}`,
            { signal: request.signal },
          );
          const job = page.items.find((item) => item.id === id);
          if (job) {
            if (!request.signal.aborted) setResult({
              key,
              job,
              applicationsNotOpenYet: Boolean(job.application_opening &&
                Date.parse(job.application_opening) > Date.now()),
            });
            return;
          }
          cursor = page.next_cursor;
          if (cursor && seen.has(cursor))
            throw new Error("The job feed returned an invalid page cursor.");
          if (cursor) seen.add(cursor);
        } while (cursor && !request.signal.aborted);
        throw new ApiError(
          "This opportunity is no longer available in the job feed.",
          "posting_not_found",
          404,
        );
      } catch (error) {
        if (!request.signal.aborted) setResult({ key, error: toError(error) });
      }
    }
    void load();
    return () => request.abort();
  }, [id, title, feed, key]);
  const current = result?.key === key ? result : undefined;
  const job = current?.job;
  useEffect(() => {
    if (!current?.applicationsNotOpenYet || !job?.application_opening) return;
    // Recheck availability at the opening time, including when this page stays open.
    const delay = Math.max(0, Date.parse(job.application_opening) - Date.now());
    const timer = window.setTimeout(
      () => setRevision((value) => value + 1),
      Math.min(delay + 50, 2_147_000_000),
    );
    return () => window.clearTimeout(timer);
  }, [key, current?.applicationsNotOpenYet, job?.application_opening]);
  async function apply() {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setApplyError(undefined);
    setApplyDisposition(undefined);
    try {
      setApplication(await applyToPosting(id));
    } catch (error) {
      if (error instanceof ApiError) {
        const disposition = applyDispositionByCode[error.code];
        if (disposition) {
          setApplyDisposition(disposition);
          return;
        }
      }
      setApplyError(toError(error));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  return (
    <section data-figma-node="384:641">
      {!job && <h1>Opportunity details</h1>}
      <BusyState loading={!current} />
      <ApiFeedback
        error={current?.error}
        retry={() => setRevision((value) => value + 1)}
      />
      {job && (
        <>
          <ProductHeading
            title={job.title}
            description={[job.company_name, job.location]
              .filter(Boolean)
              .join(" · ")}
          />
          <Link href={`/candidate/companies/${resourceId(job.company_id)}`}>Company profile</Link>
          <p className={s.muted}>
            {[
              employmentLabel(job.employment_type),
              workModeLabel(job.work_mode),
              job.seniority_level,
              job.language,
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
          <div className={styles.detailGrid}>
            <section className={styles.panel}>
              <h2>About the role</h2>
              <p>
                {job.description ||
                  "The hiring team hasn’t provided a role description."}
              </p>
              <h2>How skills are checked</h2>
              <p>
                Required skill names are compared with the skill names on your
                profile when you apply. Review your profile skills if they need
                updating.
              </p>
              {!!job.tags?.length && <p>Tags: {job.tags.join(", ")}</p>}
              <Link href="/candidate/profile/edit" className={s.button}>
                Review profile skills
              </Link>
              {(job.minimum_years_of_experience ?? 0) > 0 && (
                <p>Minimum years of experience: {job.minimum_years_of_experience}</p>
              )}
              <h2>Benefits and hiring process</h2>
              <p>Further details will be shared by the hiring team.</p>
            </section>
            <aside className={styles.statusPanel}>
              <h2>Salary range</h2>
              <p>{salaryLabel(job)}</p>
              <p>
                {job.application_deadline
                  ? `Apply by ${new Date(job.application_deadline).toLocaleString()}`
                  : "Applications are reviewed on a rolling basis."}
              </p>
              <JobInterestActions
                key={job.id}
                postingId={job.id}
                companyId={job.company_id}
              />
              <ApiFeedback error={applyError} />
              {application ? (
                <div className={s.success} role="status">
                  <StatusBadge
                    tone={application.screened_out ? "warning" : "success"}
                  >
                    {application.screened_out
                      ? "Screening complete"
                      : "Application submitted"}
                  </StatusBadge>
                  <p>
                    {application.screened_out
                      ? "Your application was submitted but did not pass initial screening."
                      : "Your application has been received."}{" "}
                    Reference: {application.reference_number}.
                  </p>
                  {!!application.failed_screening_criteria?.length && (
                    <p>
                      {application.failed_screening_criteria.join(" ")}
                    </p>
                  )}
                  <Link href="/candidate/applications">
                    View my applications
                  </Link>
                </div>
              ) : applyDisposition ? (
                <div className={styles.applicationNotice} role="status">
                  <StatusBadge tone="warning">
                    {applyDispositionCopy[applyDisposition].title}
                  </StatusBadge>
                  <p>{applyDispositionCopy[applyDisposition].message}</p>
                  {applyDisposition === "already-applied" && (
                    <Link href="/candidate/applications" className={s.button}>
                      View my applications
                    </Link>
                  )}
                </div>
              ) : job.applications_full ? (
                <p>This posting has reached its application limit.</p>
              ) : current?.applicationsNotOpenYet ? (
                <div className={styles.applicationNotice} role="status">
                  <StatusBadge tone="warning">Applications open soon</StatusBadge>
                  <p>Applications open on {new Date(job.application_opening!).toLocaleString()}.</p>
                  <button className={s.primary} type="button" disabled>
                    Applications not open yet
                  </button>
                </div>
              ) : (
                <button
                  className={s.primary}
                  type="button"
                  disabled={busy}
                  onClick={apply}
                >
                  {busy ? "Submitting…" : "Apply now"}
                </button>
              )}
            </aside>
          </div>
        </>
      )}
    </section>
  );
}
