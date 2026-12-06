"use client";
import { AssessmentTelemetry } from "@/features/ana/components/assessment-telemetry";
import { CodeRunner } from "./code-runner";
import { AttemptClock } from "./attempt-clock";
import { QuestionInput } from "./assessment-input";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useId, useRef, useState } from "react";
import { toError } from "@/shared/lib/errors";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import type {
  AssessmentAttempt,
  AssessmentInstance,
  AssessmentResultPage,
  CandidateQuestion,
  CandidateSubmission,
} from "../types/product.types";
import styles from "./candidate.module.css";
import {
  startAssessment,
  saveAssessmentAnswer,
  submitAssessmentAttempt,
} from "../api/assessment.api";
import {
  FALLBACK_EXECUTION_LANGUAGES,
  findSavedResponse,
  responseLanguage,
  responseValue,
} from "../lib/assessment-responses";
import {
  AssessmentAvailabilityView,
  AssessmentLockedView,
  AssessmentResultView,
} from "./assessment-state-views";

type LocalAssessmentDraft = {
  answers: Record<string, string | number[]>;
  languages: Record<string, string>;
  updatedAt?: number;
};

const localAssessmentDraftMaxAgeMs = 30 * 24 * 60 * 60 * 1000;

function assessmentDraftKey(attemptId: string) {
  return `amara:assessment-draft:${attemptId}`;
}

function storeAssessmentDraft(attemptId: string, draft: LocalAssessmentDraft) {
  if (typeof window === "undefined") return;
  const key = assessmentDraftKey(attemptId);
  if (!Object.keys(draft.answers).length && !Object.keys(draft.languages).length) {
    try {
      window.localStorage.removeItem(key);
    } catch {
      // Ignore unavailable browser storage.
    }
    return;
  }
  try {
    draft.updatedAt = Date.now();
    window.localStorage.setItem(key, JSON.stringify(draft));
  } catch {
    // Browser storage may be disabled or full; server autosave still applies.
  }
}

function loadAssessmentDraft(
  attemptId: string,
  questions: CandidateQuestion[],
): LocalAssessmentDraft {
  const draft: LocalAssessmentDraft = { answers: {}, languages: {} };
  if (typeof window === "undefined") return draft;
  const key = assessmentDraftKey(attemptId);
  try {
    const raw = window.localStorage.getItem(key);
    if (!raw) return draft;
    const saved = JSON.parse(raw) as Partial<LocalAssessmentDraft>;
    const now = Date.now();
    const updatedAt = saved.updatedAt;
    const age = now - (updatedAt ?? Number.NaN);
    if (
      typeof updatedAt !== "number" ||
      !Number.isFinite(updatedAt) ||
      age < 0 ||
      age > localAssessmentDraftMaxAgeMs
    ) {
      window.localStorage.removeItem(key);
      return draft;
    }
    draft.updatedAt = updatedAt;
    const questionByID = new Map(
      questions.map((question) => [question.id, question] as const),
    );
    for (const [questionId, value] of Object.entries(saved.answers ?? {})) {
      const question = questionByID.get(questionId);
      if (
        question &&
        question.responseFormat !== "video" &&
        (typeof value === "string" ||
          (Array.isArray(value) && value.every((item) => typeof item === "number")))
      )
        draft.answers[questionId] = value;
    }
    for (const [questionId, language] of Object.entries(saved.languages ?? {})) {
      const question = questionByID.get(questionId);
      if (question?.responseFormat === "code" && typeof language === "string")
        draft.languages[questionId] = language;
    }
  } catch {
    try {
      window.localStorage.removeItem(key);
    } catch {
      // Ignore unavailable browser storage.
    }
  }
  return draft;
}

export function AdvancedAssessment({
  questions,
  attempt,
  variant,
  answer,
  onAnswer,
  onSubmit,
  prefix,
  savedLanguage,
  onSave,
  busy,
  canEdit,
  onLanguageChange,
}: {
  questions: CandidateQuestion[];
  attempt?: AssessmentAttempt;
  variant: "coding" | "video";
  answer: (question: CandidateQuestion) => string | number[];
  onAnswer: (id: string, value: string | number[]) => void;
  onSubmit: () => void;
  prefix: string;
  savedLanguage: (question: CandidateQuestion) => string;
  onSave: (question: CandidateQuestion, language: string) => Promise<void>;
  busy: boolean;
  canEdit: boolean;
  onLanguageChange: (id: string, language: string) => void;
}) {
  const [index, setIndex] = useState(0);
  const [languages, setLanguages] = useState<Record<string, string>>({});
  const availableLanguages = useApiResource<string[]>(
    "/v1/execution-languages",
  );
  const defaultLanguage = availableLanguages.data?.[0] || "typescript";
  const question = questions[index];
  const questionInput = question && (
    <QuestionInput
      question={question}
      value={answer(question)}
      onChange={(value) => onAnswer(question.id, value)}
      disabled={busy || !canEdit}
      questionId={`${prefix}-${question.id}`}
    />
  );
  return (
    <div className={styles.advancedAssessment}>
      <aside>
        <section className={styles.panel}>
          <h2>
            {variant === "coding" ? "Problems" : "Your prompts"} ·{" "}
            {questions.length} {variant === "coding" ? "questions" : "prompts"}
          </h2>
          <div className={styles.problemList}>
            {questions.map((item, i) => (
              <button
                type="button"
                key={item.id}
                aria-pressed={index === i}
                onClick={() => setIndex(i)}
              >
                {i + 1} · {item.prompt}
              </button>
            ))}
          </div>
          <p>
            Your assigned questions stay the same across opens of this attempt.
          </p>
        </section>
        <section className={styles.panel}>
          <h2>Attempt timing</h2>
          <AttemptClock
            deadline={attempt?.deadline}
            active={attempt?.status === "in_progress"}
          />
          <p>
            The deadline is controlled by the assessment service. Local drafts
            are not automatically submitted.
          </p>
        </section>
      </aside>
      <section className={styles.panel}>
        <h2>
          {variant === "coding" ? "Problem" : "Prompt"} {index + 1}
        </h2>
        {question ? (
          <>
            <StatusBadge>
              {variant === "coding" ? "Code response" : "Video response"}
            </StatusBadge>
            <p className={styles.publicPrompt}>{question.prompt}</p>
            <h3>Requirements</h3>
            <p>
              Follow the instructions in this public prompt. Private evaluation
              details are not available here.
            </p>
            <div className={s.actions}>
              <button
                type="button"
                disabled={index === 0}
                onClick={() => setIndex((i) => i - 1)}
              >
                Previous
              </button>
              <button
                type="button"
                disabled={index >= questions.length - 1}
                onClick={() => setIndex((i) => i + 1)}
              >
                Next {variant === "coding" ? "problem" : "prompt"}
              </button>
            </div>
          </>
        ) : (
          <p>
            Your assigned {variant === "coding" ? "problems" : "prompts"} aren’t
            available yet.
          </p>
        )}
      </section>
      <div>
        <section className={styles.panel}>
          <h2>Your answer</h2>
          {question && (
            <>
              {variant === "coding" && (
                <label className={s.field}>
                  Language
                  <select
                    disabled={busy || !canEdit}
                    value={
                      languages[question.id] ||
                      savedLanguage(question) ||
                      defaultLanguage
                    }
                    onChange={(event) => {
                      onLanguageChange(question.id, event.target.value);
                      setLanguages((values) => ({
                        ...values,
                        [question.id]: event.target.value,
                      }));
                    }}
                  >
                    {(
                      availableLanguages.data ?? FALLBACK_EXECUTION_LANGUAGES
                    ).map((language) => (
                      <option key={language}>{language}</option>
                    ))}
                  </select>
                </label>
              )}
              {variant === "coding" && attempt && (
                <CodeRunner
                  key={question.id}
                  attemptId={attempt.id}
                  questionId={question.id}
                  sampleInput={question.sampleInput}
                  sampleOutput={question.sampleOutput}
                  source={
                    typeof answer(question) === "string"
                      ? (answer(question) as string)
                      : ""
                  }
                  language={
                    languages[question.id] ||
                    savedLanguage(question) ||
                    defaultLanguage
                  }
                  disabled={busy || !canEdit}
                />
              )}
              {variant === "coding" &&
              question.responseFormat === "code" &&
              attempt &&
              canEdit ? (
                <AssessmentTelemetry key={attempt.id} attemptId={attempt.id}>
                  {questionInput}
                </AssessmentTelemetry>
              ) : (
                questionInput
              )}
            </>
          )}
          <p className={s.muted}>
            Save your answer before leaving this assessment.
          </p>
          <button
            type="button"
            disabled={busy || !canEdit || !question || variant === "video"}
            onClick={() =>
              question &&
              void onSave(
                question,
                languages[question.id] ||
                  savedLanguage(question) ||
                  defaultLanguage,
              )
            }
          >
            {busy
              ? "Saving…"
              : `Save ${variant === "coding" ? "answer" : "recording"}`}
          </button>
        </section>
        <section className={styles.panel}>
          <h2>Submit assessment?</h2>
          <p>
            Submission applies to this instance only. Saved responses would be
            locked for evaluation. This is separate from a hiring decision.
          </p>
          <button
            type="button"
            className={s.primary}
            disabled={busy || !canEdit}
            onClick={onSubmit}
          >
            Review submission
          </button>
        </section>
      </div>
    </div>
  );
}
/** Candidate-safe question projections only; unreleased grading evidence is never shown. */
export function CandidateAssessment({
  id,
  variant = "questions",
}: {
  id: string;
  variant?: "questions" | "coding" | "video";
}) {
  const params = useSearchParams();
  const router = useRouter();
  const state = params.get("state");
  const attemptId = params.get("attempt") || id;
  const prefix = useId();
  const [dialog, setDialog] = useState<string | null>(null);
  const pending = useRef(false);
  const answerLanguages = useRef<Record<string, string>>({});
  const localDraft = useRef<LocalAssessmentDraft>({ answers: {}, languages: {} });
  const initializedDraftFor = useRef("");
  const [draftReadyFor, setDraftReadyFor] = useState("");
  const [runLanguages, setRunLanguages] = useState<Record<string, string>>({});
  const availableLanguages = useApiResource<string[]>(
    "/v1/execution-languages",
  );
  const defaultLanguage = availableLanguages.data?.[0] || "typescript";
  const dirtyQuestions = useRef(new Set<string>());
  const [dirty, setDirty] = useState(false);
  const [unsavedVideos, setUnsavedVideos] = useState<string[]>([]);
  useUnsavedChanges(dirty || unsavedVideos.length > 0);
  const [busy, setBusy] = useState(false);
  const [saving, setSaving] = useState(false);
  const answerVersions = useRef<Record<string, number>>({});
  const [actionError, setActionError] = useState<Error>();
  const [message, setMessage] = useState("");
  const [savedAnswers, setSavedAnswers] = useState<CandidateSubmission[]>([]);
  const [submission, setSubmission] = useState<AssessmentAttempt>();
  const applicationId = params.get("application");
  const instances = useApiResource<AssessmentInstance[]>(
    state === "availability" && applicationId
      ? `/v1/applications/${resourceId(applicationId)}/assessment-instances`
      : null,
  );
  const [answers, setAnswers] = useState<Record<string, string | number[]>>({});
  const attempt = useApiResource<AssessmentAttempt>(
    state === "availability" || state === "result"
      ? null
      : `/v1/assessment-attempts/${resourceId(attemptId)}`,
    state || "",
  );
  const attemptData = submission?.id === attemptId ? submission : attempt.data;
  const instanceData = instances.data?.find((item) => item.id === id);
  const result = useApiResource<AssessmentResultPage>(
    state === "result" && applicationId
      ? `/v1/applications/${resourceId(applicationId)}/assessments/results`
      : null,
  );
  const error = attempt.error || instances.error || result.error;
  const loading = attempt.loading || instances.loading || result.loading;
  const feedbackError = error;
  const attemptReady = Boolean(attemptData) && !attempt.loading && !attempt.error;
  const availabilityReady = !instances.loading && !instances.error;
  const resultReady = !result.loading && !result.error;
  const resultItem = result.data?.items.find((item) => item.assessment_id === id);
  const locked =
    !!attemptData &&
    ["submitted", "pending_grading", "scored", "missed"].includes(
      attemptData.status,
    );
  const questions = attemptData?.questions || [];
  const [questionIndex, setQuestionIndex] = useState(0);
  function answer(question: CandidateQuestion): string | number[] {
    if (Object.hasOwn(answers, question.id)) return answers[question.id];
    return responseValue(
      findSavedResponse(question.id, savedAnswers, attemptData?.savedResponses),
    );
  }
  function savedLanguage(question: CandidateQuestion): string {
    return responseLanguage(
      findSavedResponse(question.id, savedAnswers, attemptData?.savedResponses),
    );
  }
  const canEdit = attemptData?.status === "in_progress";
  const localDraftReady = !canEdit || draftReadyFor === attemptId;
  useEffect(() => {
    if (!attemptData || attemptData.id !== attemptId) return;
    const restore = window.setTimeout(() => {
      if (initializedDraftFor.current && initializedDraftFor.current !== attemptId) {
        answerLanguages.current = {};
        dirtyQuestions.current.clear();
        answerVersions.current = {};
        localDraft.current = { answers: {}, languages: {} };
        setAnswers({});
        setRunLanguages({});
        setSavedAnswers([]);
        setDirty(false);
      }
      if (
        attemptData.status === "in_progress" &&
        initializedDraftFor.current === attemptId
      )
        return;
      if (attemptData.status !== "in_progress") {
        try {
          window.localStorage.removeItem(assessmentDraftKey(attemptId));
        } catch {
          // Ignore unavailable browser storage.
        }
        localDraft.current = { answers: {}, languages: {} };
        initializedDraftFor.current = attemptId;
        setDraftReadyFor(attemptId);
        return;
      }
      const restored = loadAssessmentDraft(attemptId, attemptData.questions ?? []);
      localDraft.current = restored;
      initializedDraftFor.current = attemptId;
      answerLanguages.current = { ...restored.languages };
      setAnswers((previous) => ({ ...previous, ...restored.answers }));
      setRunLanguages((previous) => ({ ...previous, ...restored.languages }));
      for (const questionId of Object.keys(restored.answers)) {
        dirtyQuestions.current.add(questionId);
        answerVersions.current[questionId] = 1;
      }
      if (Object.keys(restored.answers).length) setDirty(true);
      setDraftReadyFor(attemptId);
    }, 0);
    return () => window.clearTimeout(restore);
  }, [attemptData, attemptId]);
  function rememberLocalDraft(
    questionId: string,
    value: string | number[],
    language?: string,
  ) {
    if (!canEdit) return;
    const question = questions.find((item) => item.id === questionId);
    if (!question || question.responseFormat === "video") return;
    localDraft.current.answers[questionId] = value;
    if (language !== undefined)
      localDraft.current.languages[questionId] = language;
    storeAssessmentDraft(attemptId, localDraft.current);
  }
  async function writeAnswers(only?: CandidateQuestion, language?: string) {
    const targets = only
      ? [only]
      : questions.filter((question) => dirtyQuestions.current.has(question.id));
    const versions = Object.fromEntries(
      targets.map((question) => [
        question.id,
        answerVersions.current[question.id] ?? 0,
      ]),
    );
    const results = await Promise.allSettled(
      targets
        .filter((question) => question.responseFormat !== "video")
        .map((question) => {
          const value = answer(question);
          return saveAssessmentAnswer(
            attemptId,
            question.id,
            question.responseFormat === "code"
              ? {
                  language:
                    language ||
                    answerLanguages.current[question.id] ||
                    savedLanguage(question) ||
                    defaultLanguage,
                  code: typeof value === "string" ? value : "",
                }
              : value,
          );
        }),
    );
    const responses = results.flatMap((result) =>
      result.status === "fulfilled" ? [result.value] : [],
    );
    responses.forEach((response) => {
      if (
        (answerVersions.current[response.questionId] ?? 0) ===
        versions[response.questionId]
      ) {
        dirtyQuestions.current.delete(response.questionId);
        delete localDraft.current.answers[response.questionId];
        delete localDraft.current.languages[response.questionId];
      }
    });
    storeAssessmentDraft(attemptId, localDraft.current);
    setDirty(dirtyQuestions.current.size > 0);
    setSavedAnswers((previous) => [
      ...previous.filter(
        (value) =>
          !responses.some((row) => row.questionId === value.questionId),
      ),
      ...responses,
    ]);
    const failure = results.find((result) => result.status === "rejected");
    if (failure?.status === "rejected") throw failure.reason;
  }
  async function saveProgress(question?: CandidateQuestion, language?: string) {
    if (pending.current || !canEdit) return;
    if (!question && dirtyQuestions.current.size === 0) {
      setMessage("No changes to save.");
      return;
    }
    pending.current = true;
    setSaving(true);
    setActionError(undefined);
    setMessage("");
    try {
      await writeAnswers(question, language);
      setMessage("Progress saved.");
    } catch (cause) {
      setActionError(toError(cause));
    } finally {
      pending.current = false;
      setSaving(false);
    }
  }
  const autosave = useRef(saveProgress);
  useEffect(() => {
    autosave.current = saveProgress;
  });
  useEffect(() => {
    if (!dirty || !canEdit || saving || busy || actionError) return;
    const timer = window.setTimeout(() => void autosave.current(), 1500);
    return () => window.clearTimeout(timer);
  }, [answers, runLanguages, dirty, canEdit, saving, busy, actionError]);

  async function openAttempt(aiReviewConsent = false) {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setActionError(undefined);
    try {
      const opened = await startAssessment(id, aiReviewConsent);
      router.replace(
        `/candidate/assessments/${resourceId(id)}?attempt=${resourceId(opened.id)}${applicationId ? "&application=" + resourceId(applicationId) : ""}`,
      );
    } catch (cause) {
      setActionError(toError(cause));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  async function confirmSubmission() {
    if (unsavedVideos.length)
      throw new Error("Save your recordings before submitting.");
    if (pending.current || !canEdit)
      throw new Error("This attempt is not open for submission.");
    pending.current = true;
    setBusy(true);
    try {
      await writeAnswers();
      setSubmission(await submitAssessmentAttempt(attemptId));
      router.replace(
        `/candidate/assessments/${resourceId(id)}?attempt=${resourceId(attemptId)}&state=submitted${applicationId ? "&application=" + resourceId(applicationId) : ""}`,
      );
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  const title =
    state === "availability"
      ? "Your assessment"
      : state === "result"
        ? "Assessment result"
        : state === "submitted"
          ? "Coding challenge · Submission details"
          : variant === "coding"
            ? "Coding challenge"
            : variant === "video"
              ? "Behavioral response"
              : "Skills assessment";
  return (
    <section
      className={variant !== "questions" ? styles.advancedScreen : undefined}
      data-figma-node={
        state === "availability"
          ? "383:1196"
          : state === "result"
            ? "383:675"
            : state === "submitted"
              ? "125:52481"
              : variant === "coding"
                ? "125:52134"
                : variant === "video"
                  ? "125:52370"
                  : "383:553"
      }
    >
      <ProductHeading
        title={title}
        description={
          state === "result"
            ? "Your assessment result is separate from the hiring-stage decision."
            : state === "availability"
              ? "Check availability, continue an existing attempt, or start when the assessment opens."
              : "Review the questions and your saved responses for this assessment instance."
        }
      />
      <ApiFeedback error={actionError} />
      {message && <p role="status">{message}</p>}
      <BusyState
        loading={loading}
        message={
          state === "availability"
            ? "Checking assessment availability…"
            : state === "result"
              ? "Loading your result…"
              : "Loading assessment…"
        }
      />
      {feedbackError && (
        <ApiFeedback
          error={feedbackError}
          retry={() => {
            attempt.reload();
            instances.reload();
            result.reload();
          }}
        />
      )}
      {state === "result" && resultReady && (
        <AssessmentResultView
          result={resultItem}
          needsApplication={Boolean(!applicationId)}
          onReload={result.reload}
        />
      )}
      {state === "availability" && availabilityReady && (
        <AssessmentAvailabilityView
          instance={instanceData}
          needsApplication={Boolean(!applicationId)}
          busy={busy}
          onOpen={openAttempt}
        />
      )}
      {state !== "result" &&
        state !== "availability" &&
        attemptReady &&
        (state === "submitted" || locked ? (
          <AssessmentLockedView
            locked={locked}
            attempt={attemptData}
            questions={questions}
          />
        ) : (
        <div className={styles.assessmentGrid}>
          <aside className={styles.panel}>
            <h2>Questions</h2>
            <p>
              {questions.length} {questions.length === 1 ? "question" : "questions"}
            </p>
            <div className={styles.problemList}>
              {questions.map((question, index) => (
                <button
                  type="button"
                  key={question.id}
                  className={s.button}
                  aria-pressed={questionIndex === index}
                  onClick={() => setQuestionIndex(index)}
                >
                  {index + 1} · {question.responseFormat.replaceAll("_", " ")}{" "}
                  {Object.hasOwn(answers, question.id) &&
                  JSON.stringify(answers[question.id]) !==
                    JSON.stringify(
                      responseValue(
                        findSavedResponse(
                          question.id,
                          savedAnswers,
                          attemptData?.savedResponses,
                        ),
                      ),
                    )
                    ? "· Unsaved"
                    : findSavedResponse(
                          question.id,
                          savedAnswers,
                          attemptData?.savedResponses,
                        )
                      ? "· Saved"
                      : ""}
                </button>
              ))}
            </div>
            <AttemptClock
              deadline={attemptData?.deadline}
              active={attemptData?.status === "in_progress"}
            />
          </aside>
          <AssessmentTelemetry
            key={attemptData?.id}
            attemptId={
              canEdit && questions.some((question) => question.responseFormat === "code")
                ? attemptData?.id
                : undefined
            }
          >
            {questions.length === 0 ? (
              <section className={styles.panel}>
                <h2>No questions are attached to this attempt</h2>
                <p>
                  Contact the hiring team so they can check the assessment
                  assignment.
                </p>
              </section>
            ) : (
              questions.map((question, index) => (
                <section
                  hidden={questionIndex !== index}
                  className={`${styles.panel} ${styles.questionPanel}`}
                  id={`${prefix}-${question.id}`}
                  key={question.id}
                >
                  <p className={styles.questionMeta}>
                    Question {String(index + 1).padStart(2, "0")} ·{" "}
                    {question.responseFormat.replaceAll("_", " ")}
                  </p>
                  <h2>{question.prompt}</h2>
                  {question.responseFormat === "code" && attemptData && (
                    <>
                      <label className={s.field}>
                        Language
                        <select
                          disabled={busy || !canEdit || !localDraftReady}
                          value={
                            runLanguages[question.id] ||
                            savedLanguage(question) ||
                            defaultLanguage
                          }
                          onChange={(e) => {
                            setActionError(undefined);
                            rememberLocalDraft(
                              question.id,
                              answer(question),
                              e.target.value,
                            );
                            answerLanguages.current[question.id] =
                              e.target.value;
                            setRunLanguages((previous) => ({
                              ...previous,
                              [question.id]: e.target.value,
                            }));
                            answerVersions.current[question.id] =
                              (answerVersions.current[question.id] ?? 0) + 1;
                            dirtyQuestions.current.add(question.id);
                            setDirty(true);
                          }}
                        >
                          {(
                            availableLanguages.data ??
                            FALLBACK_EXECUTION_LANGUAGES
                          ).map((l) => (
                            <option key={l}>{l}</option>
                          ))}
                        </select>
                      </label>
                      <CodeRunner
                        attemptId={attemptId}
                        questionId={question.id}
                        sampleInput={question.sampleInput}
                        sampleOutput={question.sampleOutput}
                        source={
                          typeof answer(question) === "string"
                            ? (answer(question) as string)
                            : ""
                        }
                        language={
                          runLanguages[question.id] ||
                          savedLanguage(question) ||
                          defaultLanguage
                        }
                        disabled={busy || !canEdit || !localDraftReady}
                      />
                    </>
                  )}
                  <QuestionInput
                    question={question}
                    value={answer(question)}
                    onChange={(value) => {
                      setActionError(undefined);
                      rememberLocalDraft(
                        question.id,
                        value,
                        runLanguages[question.id] || savedLanguage(question) || undefined,
                      );
                      answerVersions.current[question.id] =
                        (answerVersions.current[question.id] ?? 0) + 1;
                      dirtyQuestions.current.add(question.id);
                      setDirty(true);
                      setAnswers((previous) => ({
                        ...previous,
                        [question.id]: value,
                      }));
                    }}
                    disabled={
                      locked ||
                      busy ||
                      !canEdit ||
                      !localDraftReady ||
                      (saving && question.responseFormat === "video")
                    }
                    questionId={`${prefix}-${question.id}`}
                    attemptId={attemptId}
                    onVideoSaved={attempt.reload}
                    onVideoUnsavedChange={(unsaved) =>
                      setUnsavedVideos((items) =>
                        unsaved
                          ? [...new Set([...items, question.id])]
                          : items.filter((item) => item !== question.id),
                      )
                    }
                    onVideoUploading={(uploading) => {
                      pending.current = uploading;
                      setBusy(uploading);
                    }}
                  />
                </section>
              ))
            )}
            <div className={s.actions}>
              <button
                type="button"
                disabled={busy || questionIndex === 0}
                onClick={() => setQuestionIndex((index) => index - 1)}
              >
                Previous question
              </button>
              <span>
                Question {questionIndex + 1} of {questions.length}
              </span>
              <button
                type="button"
                disabled={busy || questionIndex >= questions.length - 1}
                onClick={() => setQuestionIndex((index) => index + 1)}
              >
                Next question
              </button>
            </div>
            <p role="status">
              {busy || saving
                ? "Saving your responses…"
                : dirty || unsavedVideos.length > 0
                  ? "Changes waiting to save"
                  : "All changes saved"}
            </p>
            <div className={s.actions}>
              <button
                type="button"
                disabled={busy || saving || !canEdit || !localDraftReady}
                onClick={() => void saveProgress()}
              >
                {saving ? "Saving…" : "Save progress"}
              </button>
              <button
                type="button"
                className={s.primary}
                disabled={busy || saving || !canEdit || !localDraftReady}
                onClick={() => setDialog("submit")}
              >
                Submit assessment
              </button>
            </div>
            <p className={s.muted}>
              Responses save after you pause typing. You can also save progress
              at any time. Review all questions before submitting.
            </p>
          </AssessmentTelemetry>
        </div>
        ))}
      <div className={s.actions}>
        <Link
          href={
            applicationId
              ? `/candidate/applications/${resourceId(applicationId)}`
              : "/candidate/applications"
          }
          className={s.button}
        >
          {applicationId ? "Back to application" : "Back to applications"}
        </Link>
      </div>
      {variant !== "questions" && <WorkspaceFooter />}
      {dialog && (
        <ConfirmDialog
          title="Submit assessment?"
          description={`Review ${questions.length} questions before submitting. Pending text and code changes will be saved first. Save each recording before submitting. Submission locks your answers for evaluation.`}
          confirmLabel="Submit assessment"
          intent="warning"
          unavailable={
            !canEdit
              ? "This attempt is not open for submission."
              : unsavedVideos.length
                ? "Save your recordings before submitting."
                : undefined
          }
          onConfirm={confirmSubmission}
          onClose={() => setDialog(null)}
        />
      )}
    </section>
  );
}
