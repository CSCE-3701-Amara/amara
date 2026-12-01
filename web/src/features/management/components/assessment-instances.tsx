"use client";

import { useRef, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type {
  AssessmentDeadlineExtensionResult,
  AssessmentInstancePage,
} from "@/features/cand/types/product.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { IntegrityReviewList } from "@/features/ana/components/integrity-review-list";
import { AssessmentAICodeReview } from "./assessment-ai-code-review";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import styles from "./assessment-instances.module.css";

const PAGE_SIZE = 20;

function localDateTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}

function displayStatus(value: string) {
  return value.replaceAll("_", " ").replace(/^\w/, (letter) => letter.toUpperCase());
}

function assessmentPageURL(applicationId: string, offset: number) {
  const query = new URLSearchParams();
  if (applicationId) query.set("application", applicationId);
  if (offset > 0) query.set("offset", String(offset));
  const search = query.toString();
  return `/employer/assessments${search ? `?${search}` : ""}`;
}

export function AssessmentInstances() {
  const params = useSearchParams();
  const router = useRouter();
  const formRef = useRef<HTMLFormElement>(null);
  const application = params.get("application")?.trim() || "";
  const parsedOffset = Number(params.get("offset") || 0);
  const offset = Number.isSafeInteger(parsedOffset) && parsedOffset > 0
    ? parsedOffset
    : 0;
  const [queryState, setQueryState] = useState({
    application,
    value: application,
  });
  const query =
    queryState.application === application ? queryState.value : application;
  const [selected, setSelected] = useState("");
  const [confirming, setConfirming] = useState(false);
  const [operationMessage, setOperationMessage] = useState("");
  const [actionError, setActionError] = useState<Error>();

  const apiQuery = new URLSearchParams({
    limit: String(PAGE_SIZE),
    offset: String(offset),
  });
  if (application) apiQuery.set("applicationId", application);
  const resource = useApiResource<AssessmentInstancePage>(
    `/v1/assessment-instances?${apiQuery.toString()}`,
  );
  const active = resource.data?.data.find((row) => row.attemptId === selected);
  const pagination = resource.data?.pagination;

  function navigateToPage(nextApplication: string, nextOffset: number) {
    setSelected("");
    setOperationMessage("");
    setActionError(undefined);
    router.push(assessmentPageURL(nextApplication, nextOffset));
  }

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    navigateToPage(query.trim(), 0);
  }

  async function extendDeadline() {
    if (!active?.attemptId || !formRef.current) {
      throw new Error("Select an active assessment attempt first.");
    }
    const values = new FormData(formRef.current);
    const minutes = Number(values.get("additionalActiveMinutes") || 0);
    const seconds = minutes * 60;
    const requestedDeadline = String(values.get("newDeadline") || "");
    const deadline = requestedDeadline ? new Date(requestedDeadline) : undefined;
    if (deadline && Number.isNaN(deadline.getTime())) {
      throw new Error("Enter a valid new deadline.");
    }
    if (
      !Number.isSafeInteger(minutes) ||
      minutes < 0 ||
      !Number.isSafeInteger(seconds) ||
      (seconds === 0 && !deadline)
    ) {
      throw new Error("Enter additional minutes or a new completion deadline.");
    }
    setActionError(undefined);
    try {
      await apiRequest<AssessmentDeadlineExtensionResult>(
        `/v1/assessment-attempts/${resourceId(active.attemptId)}/extensions`,
        {
          method: "POST",
          body: {
            ...(seconds ? { additionalActiveSeconds: seconds } : {}),
            ...(deadline ? { newDeadline: deadline.toISOString() } : {}),
            reason: values.get("reason"),
          },
        },
      );
      setOperationMessage(
        "The candidate’s AMARA inbox was updated. Email delivery is queued when an address is available.",
      );
      resource.reload();
    } catch (cause) {
      const error = toError(cause);
      setActionError(error);
      throw error;
    }
  }

  return (
    <>
      <ProductHeading
        title="Assessment deadlines"
        description="Review assessment attempts across your roles and add time to an in-progress attempt."
        compact
        className={e.titleBanner}
      />

      <form onSubmit={search} className={e.actions}>
        <label className={e.field}>
          Filter by application ID
          <input
            type="search"
            value={query}
            onChange={(event) =>
              setQueryState({ application, value: event.target.value })
            }
            aria-describedby="assessment-filter-help"
          />
          <span id="assessment-filter-help">
            Leave blank to review attempts across all your roles.
          </span>
        </label>
        <button type="submit" className={e.primary}>Apply filter</button>
        {application && (
          <button
            type="button"
            onClick={() => {
              setQueryState({ application, value: "" });
              navigateToPage("", 0);
            }}
          >
            Clear filter
          </button>
        )}
      </form>

      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error || actionError} retry={resource.reload} />
      {operationMessage && <p className={e.success} role="status">{operationMessage}</p>}

      {resource.data && (
        <>
          <p role="status">
            {pagination?.total === 0
              ? "No assessment attempts"
              : resource.data.data.length === 0
                ? `No attempts on this page · ${pagination?.total || 0} total`
                : `Showing ${offset + 1}–${offset + resource.data.data.length} of ${pagination?.total || 0} assessment attempts`}
          </p>
          <div className={`${e.tableWrap} ${styles.tableWrap}`}>
            <table className={`${e.table} ${styles.table}`}>
              <thead>
                <tr>
                  <th scope="col">Candidate / assessment</th>
                  <th scope="col">Status</th>
                  <th scope="col">Deadline</th>
                </tr>
              </thead>
              <tbody>
                {resource.data.data.map((row) => (
                  <tr key={row.id}>
                    <td>
                      <div className={styles.candidateCell}>
                        <div className={styles.candidateDetails}>
                          <span className={styles.reference}>
                            Candidate {(row.anonymousIdentifier || row.attemptId || row.id).slice(0, 8)}
                          </span>
                          <span className={styles.assessmentDetail}>{row.jobTitle || "Role unavailable"}</span>
                          <span className={styles.assessmentDetail}>{row.stageName || row.stageId}</span>
                        </div>
                        {row.attemptId ? (
                          <button
                            type="button"
                            className={styles.review}
                            onClick={() => setSelected(row.attemptId!)}
                            aria-pressed={selected === row.attemptId}
                          >
                            {selected === row.attemptId ? "Selected" : "Review"}
                          </button>
                        ) : <span className={styles.assessmentDetail}>Not started</span>}
                      </div>
                    </td>
                    <td>
                      <StatusBadge
                        tone={row.status === "in_progress" ? "warning" : row.status === "missed" ? "danger" : "neutral"}
                      >
                        {displayStatus(row.status)}
                      </StatusBadge>
                    </td>
                    <td>{row.deadline ? localDateTime(row.deadline) : "Not set"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {resource.data.data.length === 0 && (
            <EmptyState
              title={pagination?.total ? "No attempts on this page" : "No assessment attempts yet"}
              description={
                pagination?.total
                  ? "Return to an earlier page or clear the application filter."
                  : application
                    ? "No assessment instances match this application ID. Clear the filter to review attempts across your roles."
                    : "Attempts appear here when candidates reach assessments in your hiring pipelines."
              }
            />
          )}

          {pagination && pagination.total > PAGE_SIZE && (
            <nav className={e.actions} aria-label="Assessment attempts pagination">
              <button
                type="button"
                disabled={offset === 0}
                onClick={() => navigateToPage(application, Math.max(0, offset - PAGE_SIZE))}
              >
                Previous page
              </button>
              <button
                type="button"
                disabled={offset + PAGE_SIZE >= pagination.total}
                onClick={() => navigateToPage(application, offset + PAGE_SIZE)}
              >
                Next page
              </button>
            </nav>
          )}
        </>
      )}

      <div className={e.split}>
        <section className={e.panel}>
          <h2>Selected assessment</h2>
          <p>
            {active
              ? `Candidate ${(active.anonymousIdentifier || active.attemptId || active.id).slice(0, 8)}`
              : "Choose an assessment attempt from the list to review its deadline and history."}
          </p>
          {active && (
            <>
              <p>{active.jobTitle || "Role unavailable"} · {active.stageName || active.stageId}</p>
              <p>Status: {displayStatus(active.status)}</p>
              <p>Current deadline: {active.deadline ? localDateTime(active.deadline) : "Not set"}</p>
              {active.attemptId && !["available", "in_progress", "missed"].includes(active.status) && (
                <AssessmentAICodeReview attemptId={active.attemptId} />
              )}
              {active.status !== "in_progress" && (
                <p role="note">
                  {active.status === "available"
                    ? "This assessment has not started. Deadline extensions are available after a candidate begins it."
                    : "This attempt is closed to deadline changes. Extensions are available only while an assessment is in progress."}
                </p>
              )}
            </>
          )}
          <p>Deadline changes are recorded with the hiring manager’s reason and remain tied to this assessment attempt.</p>
        </section>

        <section className={e.panel}>
          <h2>Give additional time</h2>
          {active && active.status === "in_progress" ? (
            <form ref={formRef} onSubmit={(event) => { event.preventDefault(); setConfirming(true); }}>
              <p>Enter extra minutes, set a later deadline, or both. If you set both, the later resulting deadline applies.</p>
              <div className={e.grid}>
                <label className={e.field}>
                  Additional active time (minutes)
                  <input name="additionalActiveMinutes" type="number" min={1} step={1} />
                </label>
                <label className={e.field}>
                  New completion deadline (optional)
                  <input name="newDeadline" type="datetime-local" />
                </label>
                <label className={e.field}>
                  Reason for extension
                  <textarea name="reason" required maxLength={2000} />
                </label>
              </div>
              <div className={e.actions}>
                <button type="submit" className={e.primary}>Review extension</button>
              </div>
            </form>
          ) : (
            <p>Select an in-progress assessment to grant additional time.</p>
          )}
          {active?.extensionHistory?.length ? (
            <div className={e.list}>
              <h3>Extension history</h3>
              {active.extensionHistory.map((item, index) => (
                <p key={`${item.newDeadline}-${index}`}>
                  {localDateTime(item.oldDeadline)} → {localDateTime(item.newDeadline)} · {item.reason}
                </p>
              ))}
            </div>
          ) : null}
        </section>
      </div>
      <IntegrityReviewList />
      <WorkspaceFooter />
      {confirming && (
        <ConfirmDialog
          title="Extend this assessment deadline?"
          description="A notice will be added to the candidate’s AMARA inbox, and the previous and new deadlines will be saved with your reason. Email delivery will be queued when an address is available."
          confirmLabel="Extend deadline"
          intent="warning"
          onConfirm={extendDeadline}
          onClose={() => setConfirming(false)}
        />
      )}
    </>
  );
}
