"use client";

import Link from "next/link";
import { useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { ConfirmDialog } from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";

type AssessmentDecision = {
  attemptId: string;
  stageExecutionId: string;
  stageId: string;
  postingId: string;
  postingTitle: string;
  stageName: string;
  anonymousIdentifier: string;
  status: string;
  score: number | null;
  resultReleased: boolean;
};

type Evaluation = {
  evidence: { questionId: string; score?: number; notes?: string; passedCases?: number; totalCases?: number }[];
  questions: { id: string; prompt: string; options?: string[]; response: unknown }[];
};

function AssessmentEvidence({ attemptId }: { attemptId: string }) {
  const evaluation = useApiResource<Evaluation>(
    `/v1/assessment-attempts/${resourceId(attemptId)}/evaluation`,
  );
  return (
    <section aria-label="Graded assessment evidence">
      <BusyState loading={evaluation.loading} />
      <ApiFeedback error={evaluation.error} retry={evaluation.reload} />
      {evaluation.data?.questions.map((question) => {
        const evidence = evaluation.data?.evidence?.find((item) => item.questionId === question.id);
        const response = question.response;
        return (
          <article className={e.panel} key={question.id}>
            <h4>{question.prompt}</h4>
            {typeof response === "string" ? <p>{response}</p>
              : Array.isArray(response) ? <p>{response.map((index) => question.options?.[index] ?? `Option ${Number(index) + 1}`).join(", ")}</p>
              : response && typeof response === "object" && "code" in response ? <pre>{String(response.code)}</pre>
                : response && typeof response === "object" && "videoUrl" in response ? <video controls src={String(response.videoUrl)} aria-label="Candidate video response" />
                  : <p>{response == null ? "No response" : JSON.stringify(response)}</p>}
            {evidence?.score != null && <p>Question score: {evidence.score} / 100</p>}
            {evidence?.totalCases != null && <p>Test cases passed: {evidence.passedCases} / {evidence.totalCases}</p>}
            {evidence?.notes && <p>Reviewer observations: {evidence.notes}</p>}
          </article>
        );
      })}
    </section>
  );
}

export function AssessmentDecisions({ onDecided }: { onDecided: () => void }) {
  const [offset, setOffset] = useState(0);
  const [reviewing, setReviewing] = useState("");
  const [target, setTarget] = useState<{ item: AssessmentDecision; decision: "pass" | "reject" } | null>(null);
  const queue = useApiResource<{ data: AssessmentDecision[] }>(
    `/v1/grading/assessment-results/pending-decision?limit=20&offset=${offset}`,
  );
  return (
    <section className={e.panel} aria-labelledby="assessment-decisions-title">
      <h2 id="assessment-decisions-title">Assessment decisions</h2>
      <p>Review graded evidence, then pass the candidate to the next stage or reject their application. Releasing a result shares it with the candidate; a hiring decision is still required.</p>
      <BusyState loading={queue.loading} />
      <ApiFeedback error={queue.error} retry={queue.reload} />
      {queue.data?.data.map((item) => (
        <article className={e.panel} key={item.attemptId}>
          <h3>Candidate {item.anonymousIdentifier.slice(0, 8)} · {item.postingTitle}</h3>
          <p>{item.stageName} · {item.score == null ? "Qualitative assessment" : `Score: ${item.score} / 100`} · {item.resultReleased ? "Result released" : "Result not released"} · Awaiting hiring decision</p>
          <div className={e.actions}>
            <button type="button" aria-expanded={reviewing === item.attemptId} onClick={() => setReviewing(reviewing === item.attemptId ? "" : item.attemptId)}>Review graded evidence</button>
            <button type="button" onClick={() => setTarget({ item, decision: "pass" })}>Pass candidate</button>
            <button type="button" onClick={() => setTarget({ item, decision: "reject" })}>Reject candidate</button>
            <Link href={`/employer/pipelines/${resourceId(item.postingId)}/candidates?stage=${resourceId(item.stageId)}`}>View stage decisions</Link>
          </div>
          {reviewing === item.attemptId && <AssessmentEvidence attemptId={item.attemptId} />}
        </article>
      ))}
      {!queue.loading && queue.data?.data.length === 0 && <p>No assessment decisions are waiting on this page.</p>}
      <div className={e.actions}>
        <button type="button" disabled={offset === 0 || queue.loading} onClick={() => setOffset((value) => Math.max(0, value - 20))}>Previous decisions</button>
        <button type="button" disabled={queue.loading || (queue.data?.data.length ?? 0) < 20} onClick={() => setOffset((value) => value + 20)}>Next decisions</button>
      </div>
      {target && (
        <ConfirmDialog
          title={target.decision === "pass" ? "Pass this candidate?" : "Reject this candidate?"}
          description={`Candidate ${target.item.anonymousIdentifier.slice(0, 8)} · ${target.item.stageName}. ${target.decision === "pass" ? "This passes the assessment stage and advances the candidate when its requirements are met." : "This rejects the application and ends its active pipeline."}`}
          confirmLabel={target.decision === "pass" ? "Pass candidate" : "Reject candidate"}
          intent={target.decision === "pass" ? "success" : "danger"}
          reason
          onClose={() => setTarget(null)}
          onConfirm={async (reason) => {
            try {
              await apiRequest(`/v1/stage-executions/${resourceId(target.item.stageExecutionId)}/decisions`, {
                method: "POST",
                body: { decision: target.decision, decisionType: "manual", expectedStatus: target.item.status, reason },
              });
            } catch (error) {
              queue.reload();
              throw error;
            }
            queue.reload();
            onDecided();
          }}
        />
      )}
    </section>
  );
}
