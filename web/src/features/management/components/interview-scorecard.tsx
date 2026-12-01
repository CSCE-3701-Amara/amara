"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import type { Interview, InterviewFeedback } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";

type Criterion = { id: string; description: string };

export function InterviewScorecard({ id }: { id: string }) {
  const [dialog, setDialog] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notes, setNotes] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [formComplete, setFormComplete] = useState(false);
  const [lastScorecard, setLastScorecard] = useState<InterviewFeedback>();
  const formRef = useRef<HTMLFormElement>(null);
  const interview = useApiResource<Interview>(
    `/v1/interviews/${resourceId(id)}`,
  );
  const scorecard = useApiResource<InterviewFeedback>(
    `/v1/interviews/${resourceId(id)}/feedback/me`,
  );
  const rubric = useApiResource<Criterion[]>(
    `/v1/interviews/${resourceId(id)}/rubric`,
  );
  if (scorecard.data && scorecard.data !== lastScorecard) {
    setLastScorecard(scorecard.data);
  }
  const currentScorecard = scorecard.data ?? lastScorecard;
  const loadError = interview.error || scorecard.error || rubric.error;
  const loading = interview.loading || scorecard.loading || rubric.loading;
  const resourcesReady = Boolean(
    !loading &&
      !loadError &&
      interview.data &&
      scorecard.data &&
      rubric.data,
  );
  const submitted = Boolean(currentScorecard?.submittedAt);
  const held =
    interview.data?.status === "completed" &&
    interview.data.outcome === "held";
  const canEdit = Boolean(
    resourcesReady &&
      (interview.data?.status === "confirmed" || held),
  );
  const canSubmit = Boolean(
    held &&
      canEdit &&
      !submitted &&
      !saving &&
      rubric.data?.length &&
      formComplete,
  );

  const updateFormState = useCallback((form = formRef.current) => {
    if (!form || !rubric.data?.length) {
      setFormComplete(false);
      return;
    }
    const values = new FormData(form);
    const ratingsComplete = rubric.data.every((criterion) => {
      const rating = Number(values.get(`rating:${criterion.id}`));
      return Number.isInteger(rating) && rating >= 1 && rating <= 5;
    });
    const recommendationComplete = Boolean(
      String(values.get("recommendation") || "").trim(),
    );
    setFormComplete(ratingsComplete && recommendationComplete);
  }, [rubric.data]);

  useEffect(() => {
    if (!loading && !loadError) updateFormState();
  }, [loadError, loading, scorecard.data, updateFormState]);

  useUnsavedChanges(dirty && !submitted);

  async function persist(submit: boolean, form: HTMLFormElement) {
    setSaving(true);
    setError("");
    try {
      const values = new FormData(form);
      const ratings = Object.fromEntries(
        (rubric.data || []).map((criterion) => [
          criterion.id,
          Number(values.get(`rating:${criterion.id}`) || 0),
        ]),
      );
      const recommendation = String(values.get("recommendation") || "");
      if (submit) {
        const complete = Boolean(
          rubric.data?.length &&
            rubric.data.every((criterion) => {
              const rating = ratings[criterion.id];
              return Number.isInteger(rating) && rating >= 1 && rating <= 5;
            }) &&
            recommendation.trim(),
        );
        if (!complete) {
          throw new Error(
            "Rate every criterion and add a written recommendation before submitting.",
          );
        }
      }
      await apiRequest(
        `/v1/interviews/${resourceId(id)}/feedback/me${submit ? "/submission" : ""}`,
        {
          method: submit ? "POST" : "PUT",
          body: {
            ratings,
            recommendation,
            notes: notes ?? currentScorecard?.notes ?? "",
          },
        },
      );
      setDirty(false);
      scorecard.reload();
      if (submit) setDialog(false);
    } catch (cause) {
      if (submit) throw cause;
      setError(
        cause instanceof Error
          ? cause.message
          : "The scorecard could not be saved.",
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <ProductHeading
        title="Interview scorecard"
        description="Assigned interviewer · Private hiring workspace"
        compact
        className={e.titleBanner}
      />
      <BusyState
        loading={loading}
        message="Loading interview scorecard…"
      />
      <ApiFeedback
        error={loadError}
        retry={() => {
          interview.reload();
          scorecard.reload();
          rubric.reload();
        }}
      />
      <div className={e.split} key={currentScorecard ? "loaded" : "empty"}>
        <section>
          <h2>Mapped evaluation rubric</h2>
          <p>Rate each criterion from 1 (limited evidence) to 5 (strong evidence).</p>
          {resourcesReady &&
            held &&
            !submitted &&
            Boolean(rubric.data?.length) && (
              <p role="status">
                You can save notes during the interview. Submit your scorecard
                after rating each criterion and adding a written recommendation.
              </p>
            )}
          {resourcesReady &&
            interview.data &&
            !canEdit &&
            !submitted && (
              <p role="status">
                {interview.data.status === "pending_confirmation"
                  ? "This scorecard opens after the interview is confirmed."
                  : interview.data.status === "completed"
                    ? "This interview was not recorded as held. The hiring manager can review the outcome before a scorecard is submitted."
                    : "Scorecard editing is not available for this interview yet."}
              </p>
            )}
          {resourcesReady && submitted && (
            <p role="status">
              This scorecard has been submitted and is now locked.
            </p>
          )}
          {!rubric.loading &&
            !rubric.error &&
            !rubric.data?.length && (
              <p role="status">
                The hiring team did not attach a rubric to this interview. You
                can still save private notes, but scorecard submission is
                unavailable.
              </p>
            )}
          <form
            ref={formRef}
            onChange={() => {
              setDirty(true);
              updateFormState();
            }}
            onSubmit={(event) => {
              event.preventDefault();
              void persist(false, event.currentTarget);
            }}
          >
            {rubric.data?.map((criterion) => (
              <fieldset
                key={criterion.id}
                className={e.panel}
                disabled={submitted || !canEdit || saving}
              >
                <legend>{criterion.description}</legend>
                <div className={e.actions}>
                  {[1, 2, 3, 4, 5].map((rating) => (
                    <label className={e.check} key={rating}>
                      <input
                        type="radio"
                        name={`rating:${criterion.id}`}
                        value={rating}
                        defaultChecked={
                          Number(currentScorecard?.ratings?.[criterion.id]) ===
                          rating
                        }
                      />
                      {rating}
                    </label>
                  ))}
                </div>
              </fieldset>
            ))}
            <label className={e.field}>
              Written recommendation
              <textarea
                name="recommendation"
                maxLength={5000}
                disabled={submitted || !canEdit || saving}
                defaultValue={currentScorecard?.recommendation || ""}
              />
            </label>
            <div className={e.actions}>
              <button
                type="submit"
                value="draft"
                disabled={saving || submitted || !canEdit}
              >
                Save draft
              </button>
              <button
                type="button"
                className={e.primary}
                disabled={!canSubmit}
                onClick={() => setDialog(true)}
              >
                Submit scorecard
              </button>
            </div>
            {held &&
              !submitted &&
              Boolean(rubric.data?.length) &&
              !formComplete && (
                <p role="status">
                  Rate every criterion and add a written recommendation to
                  submit.
                </p>
              )}
          </form>
        </section>
        <aside className={e.panel}>
          <h2>Private interview notes</h2>
          <StatusBadge>Hiring manager &amp; assigned interviewer</StatusBadge>
          <p>Notes are only visible to the hiring team.</p>
          <label className={e.field}>
            Notes
            <textarea
              maxLength={5000}
              disabled={submitted || !canEdit || saving}
              value={notes ?? currentScorecard?.notes ?? ""}
              onChange={(event) => {
                setNotes(event.target.value);
                setDirty(true);
              }}
            />
          </label>
          <button
            type="button"
            disabled={saving || submitted || !canEdit}
            onClick={async () => {
              if (formRef.current) await persist(false, formRef.current);
            }}
          >
            Save notes and draft
          </button>
          <h3>Submission</h3>
          <p>
            {rubric.data?.length
              ? "Submitting locks your scorecard for hiring-team review."
              : "Submission is unavailable until the hiring team attaches a rubric."}
          </p>
        </aside>
      </div>
      {error && <p role="alert" className={e.error}>{error}</p>}
      <WorkspaceFooter />
      {dialog && (
        <ConfirmDialog
          title="Submit interview scorecard?"
          description="Check every rubric rating and your recommendation. Your scorecard will be locked after submission."
          confirmLabel="Submit scorecard"
          unavailable={
            !formComplete
              ? "Complete every rating and the recommendation first."
              : undefined
          }
          onConfirm={async () => {
            if (formRef.current) await persist(true, formRef.current);
          }}
          onClose={() => setDialog(false)}
        />
      )}
    </>
  );
}
