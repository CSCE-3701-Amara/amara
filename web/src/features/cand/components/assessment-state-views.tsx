"use client";
import { useState } from "react";
import { workspaceStyles as s } from "@/shared/ui/workspace";
import { useApiResource } from "@/shared/lib/use-api-resource";
import Link from "next/link";
import { StatusBadge } from "@/shared/ui/product-ui";
import type {
  AssessmentAttempt,
  AssessmentInstance,
  AssessmentResult,
  CandidateQuestion,
} from "../types/product.types";
import styles from "./candidate.module.css";

export function AssessmentResultView({
  result,
  needsApplication = false,
  onReload,
}: {
  result?: AssessmentResult;
  needsApplication?: boolean;
  onReload: () => void;
}) {
  const outcome = result?.outcome;
  const feedback = result?.feedback;
  const hasFeedback = Boolean(
    feedback &&
      (feedback.text?.trim() ||
        feedback.ai_generated ||
        feedback.strengths.length > 0 ||
        feedback.areas_for_improvement.length > 0),
  );
  const state = !result
    ? "missing"
    : result.status === "pending"
      ? "review"
      : result.released || outcome
        ? "released"
        : "awaiting-release";
  const outcomeTone =
    outcome?.passed === undefined
      ? "neutral"
      : outcome.passed
        ? "success"
        : "warning";
  return (
    <>
      <section className={outcomeTone === "success" ? s.success : styles.panel}>
        <StatusBadge tone={outcomeTone}>
          {state === "released"
            ? "Result available"
            : state === "review"
              ? "Under review"
              : state === "missing"
                ? needsApplication
                  ? "Application needed"
                  : "No result found"
                : "Awaiting release"}
        </StatusBadge>
        <h2>
          {state === "released"
            ? "Assessment completed"
            : state === "review"
              ? "Your assessment is being reviewed"
              : state === "missing"
                ? needsApplication
                  ? "Open this result from an application"
                  : "No submitted result was found"
                : "Your result hasn’t been released"}
        </h2>
        <p>
          {state === "released"
            ? "This assessment outcome is separate from the hiring-stage decision."
            : state === "review"
              ? "The hiring team has received your submission. You can return here to check for an update."
              : state === "missing"
                ? needsApplication
                  ? "Choose the application this assessment belongs to so we can load its result securely."
                  : "If you have just submitted, check again later. Results appear here after the hiring team releases them."
                : "The assessment has been evaluated. The outcome will appear here when the hiring team releases it."}
        </p>
        {state === "missing" && (
          <div className={styles.actions}>
            {needsApplication ? (
              <Link href="/candidate/applications" className={s.button}>
                View applications
              </Link>
            ) : (
              <>
                <button type="button" onClick={onReload}>
                  Check again
                </button>
                <Link href="/candidate/applications" className={s.button}>
                  Back to applications
                </Link>
              </>
            )}
          </div>
        )}
      </section>
      {state === "released" && (
        <>
          <section className={styles.panel}>
            <h2>{outcome ? "Assessment outcome" : "Assessment result"}</h2>
            {outcome ? (
              <p>{outcome.passed ? "Threshold achieved" : "Threshold not achieved"}</p>
            ) : (
              <p>The hiring team has released your assessment result.</p>
            )}
            {result?.score != null && <p>Score: {result.score}/100</p>}
            <p>This outcome does not automatically determine whether you progress to the next hiring stage.</p>
          </section>
          {feedback && hasFeedback && (
            <section className={styles.panel}>
              <h2>
                {feedback.ai_generated
                  ? "AI-generated feedback"
                  : "Reviewer feedback"}
              </h2>
              {feedback.text && <p>{feedback.text}</p>}
              {feedback.strengths.length > 0 && (
                <>
                  <h3>Strengths</h3>
                  <ul>{feedback.strengths.map((item, index) => <li key={`${index}-${item}`}>{item}</li>)}</ul>
                </>
              )}
              {feedback.areas_for_improvement.length > 0 && (
                <>
                  <h3>Areas to work on</h3>
                  <ul>{feedback.areas_for_improvement.map((item, index) => <li key={`${index}-${item}`}>{item}</li>)}</ul>
                </>
              )}
              {feedback.ai_generated && <p>AI-assisted feedback</p>}
            </section>
          )}
        </>
      )}
    </>
  );
}

export function AssessmentAvailabilityView({
  instance,
  needsApplication = false,
  busy,
  onOpen,
}: {
  instance?: AssessmentInstance;
  needsApplication?: boolean;
  busy: boolean;
  onOpen: (aiReviewConsent: boolean) => Promise<void>;
}) {
  const [aiReviewConsent, setAIReviewConsent] = useState(false);
  const assistance = useApiResource<{ responseReview: boolean }>(
    "/v1/assessment-assistance-capabilities",
  );
  const canResume = instance?.status === "in_progress";
  const canStart = instance?.status === "available";
  if (needsApplication)
    return (
      <section className={styles.panel}>
        <StatusBadge>Application needed</StatusBadge>
        <h2>Open this assessment from an application</h2>
        <p>
          Choose the application this assessment belongs to so we can check its
          assignment and deadline.
        </p>
        <Link href="/candidate/applications" className={s.button}>
          View applications
        </Link>
      </section>
    );
  return (
    <>
      <section className={styles.panel}>
        <StatusBadge>
          {instance?.status.replaceAll("_", " ") || "Not released"}
        </StatusBadge>
        <h2>{instance?.stageName || "Assessment assignment"}</h2>
        <p>
          {instance?.jobTitle && <>For {instance.jobTitle}. </>}
          {instance?.status === "missed"
            ? "The deadline passed before an attempt was started. Contact the hiring team if you need help."
            : instance?.deadline
            ? `Available until ${new Date(instance.deadline).toLocaleString()}`
            : instance
              ? "No completion deadline is set."
              : "This assessment hasn’t been released for this application."}
        </p>
        {assistance.loading && <p role="status">Checking optional review settings…</p>}
      </section>
      <div className={styles.detailGrid}>
        <section className={styles.panel}>
          <h2>Continue where you left off</h2>
          <p>
            {canResume
              ? "Your saved answers can be restored while the attempt is active."
              : "There is no active attempt to resume."}
          </p>
          <button
            type="button"
            disabled={busy || !canResume || assistance.loading}
            onClick={() => void onOpen(false)}
          >
            {busy ? "Opening…" : "Resume assessment"}
          </button>
        </section>
        <section className={styles.panel}>
          <h2>Start a new attempt</h2>
          <p>
            {instance?.status === "missed"
              ? "This assessment is closed. The hiring team can advise you if the deadline should be reviewed."
              : canStart
              ? "Check your available time before starting. The server enforces the completion deadline."
              : "A new attempt can start only while this assessment is available."}
          </p>
          {canStart && assistance.data?.responseReview && (
            <div className={styles.consentNotice}>
              <label className={styles.consentOption}>
                <input
                  type="checkbox"
                  checked={aiReviewConsent}
                  onChange={(event) => setAIReviewConsent(event.target.checked)}
                />
                <span>Opt in to AI assisted response review</span>
              </label>
              <p>
                If selected, your written or code answers, related question context, review criteria, and aggregate code test results may be sent to Google AI Studio (Gemini) for review under the configured billing-enabled data-processing terms. Private coding tests and expected outputs are excluded. The hiring team sees the resulting observations and feedback draft. AI does not score this assessment or make a hiring decision. This is optional.
              </p>
            </div>
          )}
          <button
            type="button"
            className={s.primary}
            disabled={busy || !canStart || assistance.loading}
            onClick={() => void onOpen(aiReviewConsent)}
          >
            {busy ? "Opening…" : "Start assessment"}
          </button>
        </section>
      </div>
      {instance?.status !== "missed" && (
        <section className={styles.panel}>
          <h2>Countdown and auto-submit</h2>
          <p>
            Starting begins the active timer. The server enforces the completion
            deadline and locks closed attempts. Opening this overview does not
            start an attempt.
          </p>
        </section>
      )}
    </>
  );
}

export function AssessmentLockedView({
  locked,
  attempt,
  questions,
}: {
  locked: boolean;
  attempt?: AssessmentAttempt;
  questions: CandidateQuestion[];
}) {
  return (
    <div className={styles.detailGrid}>
      <div>
        <section className={styles.panel}>
          <h2>
            {locked
              ? "Your answers are saved and locked"
              : "Submission status unavailable"}
          </h2>
          <StatusBadge>{attempt?.status || "Not confirmed"}</StatusBadge>
          <p>
            {locked
              ? "This attempt is closed. Its saved responses can no longer be edited."
              : "A submission can only be confirmed by the assessment service."}
          </p>
          {attempt?.submittedAt && (
            <p>Submitted {new Date(attempt.submittedAt).toLocaleString()}</p>
          )}
        </section>
        <section className={styles.panel}>
          <h2>Submission receipt</h2>
          {questions.map((question) => (
            <p key={question.id}>
              {question.position + 1} · {question.prompt} · Locked
            </p>
          ))}
        </section>
      </div>
      <aside className={styles.panel}>
        <h2>What happens next</h2>
        <p>
          Assessment evaluation and stage progression are separate. A pending
          result is not a rejection or hiring decision.
        </p>
      </aside>
    </div>
  );
}
