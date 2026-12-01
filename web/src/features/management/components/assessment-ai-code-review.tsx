"use client";

import { useEffect, useMemo, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError, type RequestError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import e from "@/shared/ui/editor.module.css";

type CodeAnswer = { language: string; code: string };
type ReviewedQuestion = {
  id: string;
  prompt: string;
  format: string;
  response: CodeAnswer | null;
};
type Evaluation = { questions: ReviewedQuestion[] };
type AIReview = {
  id: string;
  questionId: string;
  status: "queued" | "processing" | "completed" | "failed";
  observations: { criterion: string; evidence: string; suggested_feedback: string }[];
  lastErrorCode?: string;
};

export function AssessmentAICodeReview({ attemptId }: { attemptId: string }) {
  const [actionError, setActionError] = useState<Error>();
  const [requestingQuestion, setRequestingQuestion] = useState("");
  const assistance = useApiResource<{ responseReview: boolean }>(
    "/v1/assessment-assistance-capabilities",
  );
  const evaluation = useApiResource<Evaluation>(
    assistance.data?.responseReview
      ? `/v1/assessment-attempts/${resourceId(attemptId)}/evaluation`
      : null,
  );
  const codeQuestions = useMemo(
    () => evaluation.data?.questions.filter((question) => question.format === "code" && question.response?.code) ?? [],
    [evaluation.data],
  );
  const reviews = useApiResource<{ data: AIReview[] }>(
    codeQuestions.length ? `/v1/assessment-attempts/${resourceId(attemptId)}/ai-reviews` : null,
  );
  const reloadReviews = reviews.reload;
  const inFlight = reviews.data?.data.some((item) => item.status === "queued" || item.status === "processing") ?? false;

  useEffect(() => {
    if (!inFlight) return;
    const timer = window.setTimeout(reloadReviews, 2500);
    return () => window.clearTimeout(timer);
  }, [attemptId, inFlight, reviews.data, reloadReviews]);

  async function requestReview(questionId: string) {
    if (requestingQuestion) return;
    setRequestingQuestion(questionId);
    setActionError(undefined);
    try {
      await apiRequest(`/v1/assessment-attempts/${resourceId(attemptId)}/questions/${resourceId(questionId)}/ai-review`, {
        method: "POST",
        body: {},
      });
      reviews.reload();
    } catch (cause) {
      const requestError = cause as RequestError;
      setActionError(requestError.code === "candidate_ai_consent_required"
        ? new Error("This candidate did not opt in to sharing assessment answers for AI review.")
        : toError(cause));
    } finally {
      setRequestingQuestion("");
    }
  }

  if (assistance.loading) return <BusyState loading />;
  if (assistance.error) return <ApiFeedback error={assistance.error} retry={assistance.reload} />;
  if (!assistance.data?.responseReview) return null;
  if (evaluation.loading) return <BusyState loading />;
  if (evaluation.error) return <ApiFeedback error={evaluation.error} retry={evaluation.reload} />;
  if (!codeQuestions.length) return null;

  return (
    <section className={e.section} aria-labelledby="assessment-code-ai-review-title">
      <h3 id="assessment-code-ai-review-title">Coding response review</h3>
      <p>Use AI as a reviewer aid for the submitted code. It receives the answer and aggregate test results, never private test cases, and it does not score the answer or decide whether the candidate advances. Candidate opt-in is required.</p>
      {codeQuestions.map((question) => {
        const review = reviews.data?.data.find((item) => item.questionId === question.id);
        const response = question.response;
        if (!response) return null;
        return (
          <article className={e.panel} key={question.id}>
            <h4>{question.prompt}</h4>
            <p><strong>Language:</strong> {response.language}</p>
            <pre>{response.code}</pre>
            {assistance.data?.responseReview && (
              <div aria-label="AI assisted coding response review">
                {!review && <button type="button" disabled={Boolean(requestingQuestion)} onClick={() => void requestReview(question.id)}>{requestingQuestion === question.id ? "Queuing review…" : "Review code with AI"}</button>}
                {review?.status === "queued" && <p role="status">Waiting for the review worker…</p>}
                {review?.status === "processing" && <p role="status">Reviewing this code…</p>}
                {review?.status === "failed" && <button type="button" disabled={Boolean(requestingQuestion)} onClick={() => void requestReview(question.id)}>{requestingQuestion === question.id ? "Queuing review…" : "Retry AI review"}</button>}
                {review?.status === "completed" && (
                  <ul>{review.observations.map((observation, index) => (
                    <li key={`${observation.criterion}:${index}`}>
                      <strong>{observation.criterion}</strong>
                      <p>{observation.evidence}</p>
                      <p>{observation.suggested_feedback}</p>
                    </li>
                  ))}</ul>
                )}
              </div>
            )}
          </article>
        );
      })}
      <ApiFeedback
        error={actionError || reviews.error || assistance.error}
        retry={() => { assistance.reload(); reviews.reload(); }}
      />
    </section>
  );
}
