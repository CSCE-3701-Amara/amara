import { workspaceStyles as s } from "@/shared/ui/workspace";
import { StatusBadge } from "@/shared/ui/product-ui";
import type {
  AssessmentAttempt,
  AssessmentInstance,
  AssessmentResult,
  CandidateQuestion,
} from "../types/product.types";
import styles from "./candidate.module.css";

export function AssessmentResultView({ result }: { result?: AssessmentResult }) {
  const feedback = result?.feedback;
  const hasFeedback = feedback && (
    feedback.text || feedback.strengths.length || feedback.areas_for_improvement.length
  );
  return (
    <section className={styles.panel}>
      <h2>
        {result?.status === "pending"
          ? "Assessment evaluation pending"
          : result?.outcome || hasFeedback
            ? "Assessment result"
            : "Your result hasn’t been released"}
      </h2>
      {result?.outcome && (
        <StatusBadge tone={result.outcome.passed ? "success" : "neutral"}>
          {result.outcome.passed ? "Passed" : "Failed"}
        </StatusBadge>
      )}
      {result?.score != null && <p>Score: {result.score}/100</p>}
      {feedback && hasFeedback ? (
        <>
          <h3>{feedback.ai_generated ? "AI-generated feedback" : "Reviewer feedback"}</h3>
          {feedback.text && <p>{feedback.text}</p>}
          {feedback.strengths.length > 0 && (
            <>
              <h4>Strengths</h4>
              <ul>{feedback.strengths.map((item, index) => <li key={index}>{item}</li>)}</ul>
            </>
          )}
          {feedback.areas_for_improvement.length > 0 && (
            <>
              <h4>Areas for improvement</h4>
              <ul>{feedback.areas_for_improvement.map((item, index) => <li key={index}>{item}</li>)}</ul>
            </>
          )}
        </>
      ) : result?.outcome && <p>No feedback was released.</p>}
    </section>
  );
}

export function AssessmentAvailabilityView({
  instance,
  busy,
  onOpen,
}: {
  instance?: AssessmentInstance;
  busy: boolean;
  onOpen: () => Promise<void>;
}) {
  return (
    <>
      <section className={styles.panel}>
        <StatusBadge>
          {instance?.status || "Availability unavailable"}
        </StatusBadge>
        <h2>Technical skills assessment</h2>
        <p>
          {instance?.deadline
            ? `Available until ${new Date(instance.deadline).toLocaleString()}`
            : "Assessment availability will appear here when it is released."}
        </p>
      </section>
      <div className={styles.detailGrid}>
        <section className={styles.panel}>
          <h2>Continue where you left off</h2>
          <p>Your saved answers can be restored while the attempt is active.</p>
          <button
            type="button"
            disabled={busy || !instance || instance.status !== "in_progress"}
            onClick={() => void onOpen()}
          >
            {busy ? "Opening…" : "Resume assessment"}
          </button>
        </section>
        <section className={styles.panel}>
          <h2>Start a new attempt</h2>
          <p>
            Check your connection, available time, and the completion deadline
            before starting.
          </p>
          <button
            type="button"
            className={s.primary}
            disabled={busy || (!!instance && instance.status !== "available")}
            onClick={() => void onOpen()}
          >
            {busy ? "Opening…" : "Start assessment"}
          </button>
        </section>
      </div>
      <section className={styles.panel}>
        <h2>Countdown and auto-submit</h2>
        <p>
          Starting begins the active timer. The server enforces the completion
          deadline and locks closed attempts. Opening this overview does not
          start an attempt.
        </p>
      </section>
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
