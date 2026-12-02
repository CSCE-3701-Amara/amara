"use client";
import Link from "next/link";
import {
  CandidatePipeline,
  type CandidatePipelineData,
} from "./candidate-pipeline";
import type { AssessmentInstance, AssessmentResult } from "../types/product.types";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  UnavailableNotice,
} from "@/shared/ui/product-ui";
import type { ApplicationDetail as ApplicationDetailData } from "../types/cand.types";
import type { Interview } from "@/shared/lib/contract.types";
import { assessmentNavigation } from "../lib/assessment-navigation";
import styles from "./candidate.module.css";

function assessmentSummary(instance: AssessmentInstance, results?: AssessmentResult[]) {
  const result = results?.find((item) => item.assessment_id === instance.id);
  if (result?.outcome) {
    return `${result.outcome.passed ? "Passed" : "Failed"}${result.score != null ? ` · ${result.score}/100` : ""}`;
  }
  if (result?.status === "evaluated") {
    return "Evaluation complete · result not released";
  }
  return instance.status.replaceAll("_", " ");
}

/** Application detail uses the existing ownership-checked candidate read handler. */
export function ApplicationDetail({
  id,
  progress = false,
}: {
  id: string;
  progress?: boolean;
}) {
  const params = useSearchParams();
  const [dialog, setDialog] = useState<string | null>(null);
  const [withdrawnByAction, setWithdrawnByAction] = useState(false);
  const detail = useApiResource<ApplicationDetailData>(
    `/v1/applications/${resourceId(id)}`,
  );
  const stageProgress = useApiResource<CandidatePipelineData>(
    progress ? `/v1/applications/${resourceId(id)}/pipeline-progress` : null,
  );
  const assessments = useApiResource<AssessmentInstance[]>(
    `/v1/applications/${resourceId(id)}/assessment-instances`,
  );
  const interviews = useApiResource<Interview[]>(
    `/v1/applications/${resourceId(id)}/interviews`,
  );
  const results = useApiResource<{ items: AssessmentResult[] }>(
    `/v1/applications/${resourceId(id)}/assessments/results`,
  );
  const waitingForPipeline = progress && detail.data?.status === "admitted" && stageProgress.error?.status === 404;
  const reloadPipeline = stageProgress.reload;
  const reloadAssessments = assessments.reload;
  const reloadInterviews = interviews.reload;
  useEffect(() => {
    if (!waitingForPipeline) return;
    const timer = window.setTimeout(() => {
      reloadPipeline();
      reloadAssessments();
      reloadInterviews();
    }, 15_000);
    return () => window.clearTimeout(timer);
  }, [waitingForPipeline, reloadPipeline, reloadAssessments, reloadInterviews]);
  const legacyResults = results.data?.items.filter(
    (result) => !assessments.data?.some((instance) => instance.id === result.assessment_id),
  ) ?? [];
  function assessmentLink(instance: AssessmentInstance) {
    if (["submitted", "pending_grading", "scored"].includes(instance.status)) {
      return (
        <Link href={`/candidate/assessments/${resourceId(instance.id)}?state=result&application=${resourceId(id)}`}>
          View assessment result
        </Link>
      );
    }
    const navigation = assessmentNavigation(instance.status);
    return (
      <Link
        href={`/candidate/assessments/${resourceId(instance.id)}?state=${navigation.state}&application=${resourceId(id)}`}
      >
        {navigation.label}
      </Link>
    );
  }
  const withdrawn =
    withdrawnByAction ||
    params.get("state") === "withdrawn" ||
    detail.data?.status === "withdrawn";
  const rejectionFeedback = detail.data?.rejectionFeedback;
  const releasedFeedback = detail.data?.finalFeedback || (
    rejectionFeedback &&
    typeof rejectionFeedback === "object" &&
    "summary" in rejectionFeedback &&
    typeof rejectionFeedback.summary === "string"
      ? rejectionFeedback.summary
      : undefined
  );
  const aiFeedback = !detail.data?.finalFeedback &&
    rejectionFeedback && typeof rejectionFeedback === "object" &&
    "aiGenerated" in rejectionFeedback && rejectionFeedback.aiGenerated === true;
  if (withdrawn)
    return (
      <section data-figma-node="224:137">
        <EmptyState
          level={1}
          title="Application withdrawn"
          description="This application is no longer active. You can still review its status and explore other opportunities."
        >
          <Link href="/candidate/applications" className={s.button}>
            Back to applications
          </Link>
          <Link
            href="/candidate/dashboard"
            className={`${s.button} ${s.primary}`}
          >
            Explore opportunities
          </Link>
        </EmptyState>
      </section>
    );
  return (
    <section data-figma-node={progress ? "125:51985" : "375:958"}>
      <ProductHeading
        title={progress ? "Application progress" : "Application details"}
        description={
          detail.data
            ? `${detail.data.jobTitle} · ${detail.data.companyName}${detail.data.submittedAt ? ` · Submitted ${new Date(detail.data.submittedAt).toLocaleDateString()}` : ""}`
            : undefined
        }
      />
      <BusyState loading={detail.loading} />
      <ApiFeedback error={detail.error} retry={detail.reload} />
      {detail.data && (
        <>
          {detail.data.status === "suspended" && (
            <p className={styles.listSummary} role="status">
              A company ban paused this application. Your assessment time is preserved. If an interview needs to be rescheduled after the company is reinstated, you will agree on a new time.
            </p>
          )}
          {progress && detail.data.identityHidden && (
            <p className={styles.listSummary} role="status">
              Your identity is hidden from the hiring team during the early stages of this hiring process.
            </p>
          )}
          <div className={progress ? styles.progressLayout : styles.detailGrid}>
            <section className={styles.panel}>
              <h2>{detail.data.jobTitle}</h2>
              <p>{detail.data.companyName}</p>
              {progress ? (
                <>
                  <h2>Your hiring journey</h2>
                  <BusyState loading={stageProgress.loading} />
                  <BusyState loading={interviews.loading} />
                  <ApiFeedback error={interviews.error} retry={interviews.reload} />
                  {stageProgress.error?.status === 404 && (
                    <UnavailableNotice>
                      The hiring pipeline isn’t available for this application
                      yet. This page checks again automatically.
                      <button type="button" onClick={() => {
                        stageProgress.reload();
                        assessments.reload();
                        interviews.reload();
                      }}>Check pipeline availability</button>
                    </UnavailableNotice>
                  )}
                  {stageProgress.data && (
                    <p>
                      {
                        stageProgress.data.stages.filter(
                          (stage) => stage.status === "completed",
                        ).length
                      }{" "}
                      of {stageProgress.data.stages.length} stages completed
                    </p>
                  )}
                  {stageProgress.data && (
                    <CandidatePipeline
                      data={stageProgress.data}
                      assessments={assessments.data ?? []}
                      interviews={interviews.data ?? []}
                      applicationId={id}
                    />
                  )}
                  {stageProgress.error?.status !== 404 && (
                    <ApiFeedback
                      error={stageProgress.error}
                      retry={stageProgress.reload}
                    />
                  )}
                  <StatusBadge tone={detail.data.status === "suspended" ? "warning" : "neutral"}>
                    {detail.data.status.replaceAll("_", " ")}
                  </StatusBadge>
                  <div className={styles.actions}>
                    <Link
                      href={`/candidate/applications/${resourceId(id)}`}
                      className={s.button}
                    >
                      View application details
                    </Link>
                  </div>
                </>
              ) : (
                <>
                  <h2>Application timeline</h2>
                  <ol className={styles.timeline}>
                    {detail.data.submittedAt && (
                      <li>
                        <time dateTime={detail.data.submittedAt}>
                          {new Date(
                            detail.data.submittedAt,
                          ).toLocaleDateString()}
                        </time>
                        <h3>Application submitted</h3>
                        <p>Your application was received.</p>
                      </li>
                    )}
                    {detail.data.screeningCompletedAt && (
                      <li>
                        <time dateTime={detail.data.screeningCompletedAt}>
                          {new Date(
                            detail.data.screeningCompletedAt,
                          ).toLocaleDateString()}
                        </time>
                        <h3>Initial review</h3>
                        <p>
                          {detail.data.screenedOut
                            ? "Your application did not pass initial screening."
                            : "Your application passed initial screening."}
                        </p>
                      </li>
                    )}
                    {detail.data.closed && detail.data.updatedAt && (
                      <li>
                        <time dateTime={detail.data.updatedAt}>
                          {new Date(detail.data.updatedAt).toLocaleDateString()}
                        </time>
                        <h3>{detail.data.finalDecision == null ? "Application closed" : "Decision released"}</h3>
                        <p>{detail.data.finalDecision == null
                          ? "This application is no longer active."
                          : detail.data.finalDecision ? "The hiring team selected you." : "The hiring team did not select you."}</p>
                      </li>
                    )}
                  </ol>
                  {!detail.data.screenedOut && (
                    <Link
                      href={`/candidate/applications/${resourceId(id)}/progress`}
                      className={s.button}
                    >
                      View hiring pipeline
                    </Link>
                  )}
                </>
              )}
            </section>
            <aside className={styles.statusPanel}>
              <StatusBadge tone={detail.data.status === "suspended" ? "warning" : "neutral"}>
                {detail.data.status.replaceAll("_", " ")}
              </StatusBadge>
              <h2>
                {detail.data.closed
                  ? "Application closed"
                  : detail.data.status === "suspended"
                    ? "Application paused"
                    : "Your application is in progress"}
              </h2>
              {detail.data.status.startsWith("offer_") && (
                <Link href={`/candidate/offers?application=${resourceId(id)}`}>
                  View offer
                </Link>
              )}
              <h3>Assessments</h3>
              <BusyState loading={assessments.loading} />
              <BusyState loading={results.loading} />
              <ApiFeedback
                error={assessments.error}
                retry={assessments.reload}
              />
              <ApiFeedback error={results.error} retry={results.reload} />
              {assessments.data?.map((instance) => (
                <p key={instance.id}>
                  {assessmentLink(instance)} ·{" "}
                  {assessmentSummary(instance, results.data?.items)}
                </p>
              ))}
              {legacyResults.map((result, index) => (
                <p key={result.assessment_id}>
                  <Link href={`/candidate/assessments/${resourceId(result.assessment_id)}?state=result&application=${resourceId(id)}`}>
                    View assessment result{legacyResults.length > 1 ? ` ${index + 1}` : ""}
                  </Link>
                </p>
              ))}
              {assessments.data?.length === 0 &&
                results.data?.items.length === 0 &&
                !assessments.loading &&
                !results.loading && (
                <p>No assessments assigned.</p>
              )}
              <h3>Interviews</h3>
              <BusyState loading={interviews.loading} />
              <ApiFeedback error={interviews.error} retry={interviews.reload} />
              {interviews.data?.map((interview) => (
                <p key={interview.id}>
                  <Link href={`/candidate/interviews/${resourceId(interview.id)}`}>
                    {interview.status === "confirmed" ? "View interview details" : "Schedule interview"}
                  </Link> · {interview.status.replaceAll("_", " ")}
                </p>
              ))}
              {interviews.data && interviews.data.length === 0 && (
                <p>No interviews are scheduled yet.</p>
              )}
              {releasedFeedback && (
                <>
                  <h3>{aiFeedback ? "AI-generated hiring feedback" : "Hiring team feedback"}</h3>
                  <p>{releasedFeedback}</p>
                </>
              )}
              <h3>Submitted information</h3>
              <p>Reference: {detail.data.referenceNumber}</p>
              <p>
                {detail.data.submittedAt
                  ? new Date(detail.data.submittedAt).toLocaleString()
                  : "Submission time unavailable"}
              </p>
              <h3>Next steps</h3>
              <p>
                {detail.data.closed
                  ? "Your feedback remains available here for future reference."
                  : "Check back here for updates from the hiring team."}
              </p>
            </aside>
          </div>
          <div className={styles.actions}>
            <Link href="/candidate/applications" className={s.button}>
              Back to applications
            </Link>
            <Link
              href="/candidate/dashboard"
              className={`${s.button} ${s.primary}`}
            >
              Explore opportunities
            </Link>
            {!detail.data.closed && (
              <button type="button" onClick={() => setDialog("withdraw")}>
                Withdraw application
              </button>
            )}
          </div>
        </>
      )}
      {dialog && (
        <ConfirmDialog
          title={
            dialog === "withdraw-review"
              ? "Review before withdrawing"
              : "Withdraw this application?"
          }
          description="Withdrawing closes your application and removes it from the active hiring process. Review your decision before continuing."
          confirmLabel="Withdraw application"
          intent="danger"
          reason
          reasonMaxLength={2000}
          onConfirm={async (reason) => {
            const result = await apiRequest<ApplicationDetailData>(
              `/v1/applications/${resourceId(id)}/withdrawal`,
              { method: "POST", body: { reason } },
            );
            if (result.status !== "withdrawn") {
              throw new Error("The application status could not be confirmed.");
            }
            setWithdrawnByAction(true);
          }}
          onClose={() => setDialog(null)}
        />
      )}
    </section>
  );
}
