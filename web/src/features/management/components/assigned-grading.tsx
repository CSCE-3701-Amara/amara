"use client";
import { useMemo, useState } from "react";
import { useAssessmentAIReviews } from "@/features/invw/hooks/use-assessment-ai-reviews";
import type { AIFeedbackDraft } from "@/features/invw/types/assessment-ai-review.types";
import { usePathname } from "next/navigation";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { GradingSubmissionPage } from "@/shared/lib/contract.types";
import type { InterviewerPage } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  EmptyState,
  ConfirmDialog,
  ProductHeading,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { AssessmentDecisions } from "./assessment-decisions";

type PendingAssessmentResultRelease = {
  attemptId: string;
  anonymousIdentifier: string;
  draft: string;
  feedbackMode: "human" | "ai" | "ai_with_approval";
  aiGenerated: boolean;
  canRelease: boolean;
};

const art = { src: "/figma/hiring-dag.svg", width: 200.16, height: 138.96 };
export function AssignedGrading() {
  const pathname = usePathname();
  const interviewerView = pathname.startsWith("/interviewer/");
  const [selected, setSelected] = useState("");
  const [offset, setOffset] = useState(0);
  const [scores, setScores] = useState<Record<string, string>>({});
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [reviewers, setReviewers] = useState<Record<string, string>>({});
  const [assigning, setAssigning] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<Error>();
  const [aiDraftText, setAIDraftText] = useState<Record<string, string>>({});
  const [releaseDraft, setReleaseDraft] =
    useState<PendingAssessmentResultRelease | null>(null);
  const [releaseText, setReleaseText] = useState("");
  const [releaseIsAIGenerated, setReleaseIsAIGenerated] = useState(false);
  const [decisionRevision, setDecisionRevision] = useState(0);
  const resource = useApiResource<GradingSubmissionPage>(
    `/v1/grading/submissions?limit=20&offset=${offset}`,
  );
  const interviewerResource = useApiResource<InterviewerPage>(
    interviewerView ? null : "/v1/companies/me/interviewers?limit=100&offset=0",
  );
  const attempts = useMemo(
    () =>
      Array.from(new Set(resource.data?.data.map((x) => x.attemptId) ?? [])),
    [resource.data],
  );
  const current = selected || attempts[0] || "";
  const assistance = useApiResource<{ responseReview: boolean }>(
    "/v1/assessment-assistance-capabilities",
  );
  const aiReviews = useAssessmentAIReviews(current || null);
  const hasCompletedAIReview = aiReviews.data?.data.some((job) => job.status === "completed") ?? false;
  const aiFeedbackDraft = useApiResource<AIFeedbackDraft>(
    current && hasCompletedAIReview ? `/v1/assessment-attempts/${resourceId(current)}/ai-feedback-draft` : null,
  );
  const pendingResultReleases = useApiResource<{
    data: PendingAssessmentResultRelease[];
  }>(
    interviewerView
      ? null
      : "/v1/grading/assessment-results/pending-release?limit=20&offset=0",
  );
  const questions =
    resource.data?.data.filter((x) => x.attemptId === current) ?? [];
  const complete =
    questions.length > 0 &&
    questions.every(
      (q) => q.qualitative
        ? (notes[q.questionId] ?? "").trim().length > 0
        : scores[q.questionId] !== undefined && scores[q.questionId] !== "",
    );
  async function submit() {
    if (!complete || saving) return;
    setSaving(true);
    setError(undefined);
    try {
      const evidence = questions.map((q) => ({
        questionId: q.questionId,
        ...(!q.qualitative
          ? { score: Math.round((Number(scores[q.questionId]) * 100) / q.maxPoints) }
          : {}),
        notes: notes[q.questionId] ?? "",
      }));
      await apiRequest<void>(
        `/v1/assessment-attempts/${resourceId(current)}/evaluation`,
        { method: "POST", body: { evidence } },
      );
      setScores({});
      setNotes({});
      setSelected("");
      resource.reload();
      pendingResultReleases.reload();
      setDecisionRevision((value) => value + 1);
    } catch (cause) {
      setError(toError(cause));
    } finally {
      setSaving(false);
    }
  }
  async function assignQuestionReviewer(questionId: string) {
    const reviewerId = reviewers[questionId] ?? "";
    if (!reviewerId || assigning) return;
    setAssigning(true);
    setError(undefined);
    try {
      await apiRequest<void>(
        `/v1/assessment-attempts/${resourceId(current)}/questions/${resourceId(questionId)}/reviewer-assignment`,
        { method: "PUT", body: reviewerId === "manager"
          ? { assignToManager: true }
          : { reviewerId } },
      );
      resource.reload();
    } catch (cause) {
      setError(toError(cause));
    } finally {
      setAssigning(false);
    }
  }
  async function unassignQuestionReviewer(questionId: string) {
    if (assigning) return;
    setAssigning(true);
    setError(undefined);
    try {
      await apiRequest<void>(
        `/v1/assessment-attempts/${resourceId(current)}/questions/${resourceId(questionId)}/reviewer-assignment`,
        { method: "DELETE" },
      );
      resource.reload();
    } catch (cause) {
      setError(toError(cause));
    } finally {
      setAssigning(false);
    }
  }
  async function requestAIReview(questionId: string) {
    setError(undefined);
    try {
      await apiRequest(`/v1/assessment-attempts/${resourceId(current)}/questions/${resourceId(questionId)}/ai-review`, { method: "POST", body: {} });
      aiReviews.reload();
    } catch (cause) {
      setError(toError(cause));
    }
  }
  async function saveAIFeedbackDraft() {
    const draft = aiDraftText[current] ?? aiFeedbackDraft.data?.draft ?? "";
    if (!draft.trim()) return;
    setError(undefined);
    try {
      await apiRequest<void>(`/v1/assessment-attempts/${resourceId(current)}/ai-feedback-draft`, { method: "PUT", body: { draft } });
      aiFeedbackDraft.reload();
      pendingResultReleases.reload();
    } catch (cause) {
      setError(toError(cause));
    }
  }
  return (
    <>
      <ProductHeading
        title="Assessment review"
        description={interviewerView
          ? "Review submissions assigned to you by your company."
          : "Review assessment answers and assign each question to a stage-authorized grader."}
        compact
        artwork={art}
      />
      <BusyState loading={resource.loading || saving} />
      <ApiFeedback error={resource.error || error} retry={resource.reload} />
      {!resource.loading &&
        !resource.error &&
        resource.data &&
        !resource.data.data.length && (
        <EmptyState
          title="No answers waiting for review"
          description="Submitted written responses will appear here."
        />
      )}
      {!!attempts.length && (
        <div className={e.grid}>
          <nav className={e.panel} aria-label="Submissions awaiting review">
            <h2>Submissions</h2>
            {attempts.map((id) => {
              const first = resource.data!.data.find(
                (q) => q.attemptId === id,
              )!;
              return (
                <button
                  className={e.check}
                  type="button"
                  key={id}
                  aria-pressed={current === id}
                  onClick={() => setSelected(id)}
                >
                  Candidate {first.anonymousIdentifier.slice(0, 8)} ·{" "}
                  {resource.data!.data.filter((q) => q.attemptId === id).length}{" "}
                  answers
                </button>
              );
            })}
          </nav>
          <section className={e.section}>
            <h2>Candidate answers</h2>
            {questions.map((q) => {
              const aiReview = aiReviews.data?.data.find((job) => job.questionId === q.questionId);
              const reviewableResponse = typeof q.response === "string" || Boolean(q.response && typeof q.response === "object" && "code" in q.response);
              return (
              <article className={e.panel} key={q.questionId}>
                <h3>{q.prompt}</h3>
                {!interviewerView && (
                  <div className={e.panel}>
                    <label className={e.field}>
                      Grader for this answer
                      <select
                        value={reviewers[q.questionId] ?? (q.assignedToManager ? "manager" : q.reviewerId ?? "")}
                        onChange={(event) => setReviewers((old) => ({ ...old, [q.questionId]: event.target.value }))}
                        disabled={assigning || interviewerResource.loading}
                      >
                        <option value="">Choose a grader</option>
                        <option value="manager">Hiring manager</option>
                        {q.stageGraders.map((person) => (
                          <option key={person.id} value={person.id}>{person.name}</option>
                        ))}
                      </select>
                    </label>
                    <button
                      type="button"
                      disabled={assigning || !(reviewers[q.questionId] ?? (q.assignedToManager ? "manager" : q.reviewerId))}
                      onClick={() => void assignQuestionReviewer(q.questionId)}
                    >
                      {assigning ? "Saving…" : "Assign answer"}
                    </button>
                    {(q.reviewerId || q.assignedToManager) && (
                      <button type="button" disabled={assigning} onClick={() => void unassignQuestionReviewer(q.questionId)}>
                        Clear assignment
                      </button>
                    )}
                    <ApiFeedback error={interviewerResource.error} retry={interviewerResource.reload} />
                  </div>
                )}
                {q.competency && <p><strong>Competency:</strong> {q.competency}</p>}
                {q.reviewerGuidance && (
                  <div className={e.panel}>
                    <h4>Interviewer guidance</h4>
                    <p>{q.reviewerGuidance}</p>
                  </div>
                )}
                {!!q.evaluationCriteria?.length && (
                  <div className={e.panel}>
                    <h4>Evaluation criteria</h4>
                    <ul>{q.evaluationCriteria.map((criterion, index) => <li key={`${criterion}:${index}`}>{criterion}</li>)}</ul>
                  </div>
                )}
                {!!q.rubric?.length && (
                  <div className={e.panel}>
                    <h4>Review rubric</h4>
                    <ul>{q.rubric.map((criterion, index) => <li key={`${criterion.description}:${index}`}><strong>{criterion.amara}:</strong> {criterion.description}</li>)}</ul>
                  </div>
                )}
                <div className={e.panel}>
                  {typeof q.response === "string" ? (
                    q.response
                  ) : Array.isArray(q.response) ? (
                    q.response
                      .map(
                        (index) => q.options?.[index] ?? `Option ${index + 1}`,
                      )
                      .join(", ")
                  ) : q.response && "videoUrl" in q.response ? (
                    <video
                      controls
                      src={q.response.videoUrl}
                      aria-label="Candidate video response"
                    />
                  ) : q.response && "code" in q.response ? (
                    <pre>{q.response.code}</pre>
                  ) : (
                    "No response"
                  )}
                </div>
                {assistance.data?.responseReview && reviewableResponse && (
                  <section className={e.panel} aria-label="AI assisted response review">
                    <h4>AI assisted review</h4>
                    {!aiReview && <button type="button" onClick={() => void requestAIReview(q.questionId)}>Review response with AI</button>}
                    {aiReview?.status === "queued" && <p role="status">Waiting for the review worker…</p>}
                    {aiReview?.status === "processing" && <p role="status">Reviewing this response…</p>}
                    {aiReview?.status === "failed" && <button type="button" onClick={() => void requestAIReview(q.questionId)}>Retry AI review</button>}
                    {aiReview?.status === "completed" && (
                      <ul>{aiReview.observations.map((observation, index) => (
                        <li key={`${observation.criterion}:${index}`}>
                          <strong>{observation.criterion}</strong>
                          <p>{observation.evidence}</p>
                          <p>{observation.suggested_feedback}</p>
                        </li>
                      ))}</ul>
                    )}
                  </section>
                )}
                {!q.qualitative && (
                  <label className={e.field}>
                    Points earned (0–{q.maxPoints})
                    <input
                      type="number"
                      min={0}
                      max={q.maxPoints}
                      value={scores[q.questionId] ?? ""}
                      onChange={(event) => setScores((old) => ({ ...old, [q.questionId]: event.target.value }))}
                    />
                  </label>
                )}
                <label className={e.field}>
                  {q.qualitative ? "Reviewer observations (required)" : "Review notes"}
                  <textarea
                    value={notes[q.questionId] ?? ""}
                    onChange={(event) =>
                      setNotes((old) => ({
                        ...old,
                        [q.questionId]: event.target.value,
                      }))
                    }
                  />
                </label>
              </article>
              );
            })}
            <ApiFeedback error={assistance.error || aiReviews.error || aiFeedbackDraft.error} retry={() => { assistance.reload(); aiReviews.reload(); aiFeedbackDraft.reload(); }} />
            {hasCompletedAIReview && aiFeedbackDraft.data && (
              <section className={e.panel}>
                <h3>Candidate feedback draft</h3>
                <p>AI suggestions are editable. Save your changes for the company manager to review before release.</p>
                <label className={e.field}>
                  Draft feedback
                  <textarea maxLength={5000} value={aiDraftText[current] ?? aiFeedbackDraft.data.draft} onChange={(event) => setAIDraftText((old) => ({ ...old, [current]: event.target.value }))} />
                </label>
                <button type="button" disabled={!((aiDraftText[current] ?? aiFeedbackDraft.data.draft).trim())} onClick={() => void saveAIFeedbackDraft()}>Save feedback draft</button>
              </section>
            )}
            <button
              className={e.primary}
              type="button"
              disabled={!complete || saving}
              onClick={() => void submit()}
            >
              Finalize review
            </button>
          </section>
        </div>
      )}
      {resource.data && (
        <div className={e.actions}>
          <button
            disabled={!offset}
            onClick={() => setOffset((n) => Math.max(0, n - 20))}
          >
            Previous page
          </button>
          <button
            disabled={offset + 20 >= resource.data.pagination.total}
            onClick={() => setOffset((n) => n + 20)}
          >
            Next page
          </button>
        </div>
      )}
      {!interviewerView && <AssessmentDecisions key={decisionRevision} onDecided={pendingResultReleases.reload} />}
      {!interviewerView && (
        <section className={e.panel} aria-labelledby="assessment-result-release-title">
          <h2 id="assessment-result-release-title">Assessment results awaiting release</h2>
          <p>Review eligible scored results and explicitly release them to candidates. Candidate-facing feedback is optional.</p>
          <BusyState loading={pendingResultReleases.loading} />
          <ApiFeedback error={pendingResultReleases.error} retry={pendingResultReleases.reload} />
          {pendingResultReleases.data?.data.map((item) => (
            <article className={e.panel} key={item.attemptId}>
              <h3>Candidate {item.anonymousIdentifier.slice(0, 8)}</h3>
              {item.draft ? (
                <p>AI-assisted feedback draft is available for review.</p>
              ) : (
                <p>No feedback draft is available. You can release the result without feedback.</p>
              )}
              <button type="button" disabled={!item.canRelease} onClick={() => {
                setReleaseDraft(item);
                setReleaseText(item.draft);
                setReleaseIsAIGenerated(item.aiGenerated);
              }}>
                {item.canRelease ? "Review result release" : "Waiting for assessment result"}
              </button>
            </article>
          ))}
          {pendingResultReleases.data?.data.length === 0 && !pendingResultReleases.loading && <p>No assessment results are waiting for release.</p>}
        </section>
      )}
      {releaseDraft && (
        <ConfirmDialog
          title="Release assessment result?"
          description="The candidate’s scored outcome will become visible after you confirm. Candidate-facing feedback is optional."
          confirmLabel="Release result"
          intent="success"
          reason={false}
          onClose={() => setReleaseDraft(null)}
          onConfirm={async () => {
            await apiRequest<void>(
              `/v1/assessment-attempts/${resourceId(releaseDraft.attemptId)}/result-disclosure`,
              {
                method: "POST",
                body: {
                  feedback: releaseText.trim(),
                  aiGenerated: releaseIsAIGenerated,
                },
              },
            );
            setReleaseDraft(null);
            pendingResultReleases.reload();
            setDecisionRevision((value) => value + 1);
          }}
        >
          <label className={e.field}>
            Candidate-facing feedback (optional)
            <textarea
              maxLength={5000}
              value={releaseText}
              disabled={releaseDraft.feedbackMode === "ai" && !releaseDraft.draft}
              onChange={(event) => setReleaseText(event.target.value)}
            />
          </label>
          {releaseDraft.feedbackMode === "ai" && !releaseDraft.draft && (
            <p>This stage requires AI-generated feedback. You can release the scored result without feedback.</p>
          )}
          {releaseDraft.feedbackMode === "ai_with_approval" && (
            <label className={e.field}>
              <input
                type="checkbox"
                checked={releaseIsAIGenerated}
                onChange={(event) => setReleaseIsAIGenerated(event.target.checked)}
              />
              Feedback includes AI-generated content
            </label>
          )}
        </ConfirmDialog>
      )}
      <WorkspaceFooter />
    </>
  );
}
