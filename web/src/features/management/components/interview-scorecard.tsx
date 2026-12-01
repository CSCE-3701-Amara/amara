"use client";
import { useRef, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { Interview, InterviewFeedback } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { ConfirmDialog, ProductHeading, StatusBadge, WorkspaceFooter } from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";

type Criterion = { id: string; description: string };
export function InterviewScorecard({ id }: { id: string }) {
  const [dialog, setDialog] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notes, setNotes] = useState<string | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const interview = useApiResource<Interview>(`/v1/interviews/${resourceId(id)}`);
  const scorecard = useApiResource<InterviewFeedback>(`/v1/interviews/${resourceId(id)}/feedback/me`);
  const rubric = useApiResource<Criterion[]>(`/v1/interviews/${resourceId(id)}/rubric`);
  const submitted = Boolean(scorecard.data?.submittedAt);
  const held = interview.data?.status === "completed" && interview.data.outcome === "held";
  const canEdit = interview.data?.status === "confirmed" || held;
  async function persist(submit: boolean, form: HTMLFormElement) {
    setSaving(true); setError("");
    try {
      const values = new FormData(form);
      const ratings = Object.fromEntries((rubric.data || []).map((criterion) => [criterion.id, Number(values.get(`rating:${criterion.id}`) || 0)]));
      await apiRequest(`/v1/interviews/${resourceId(id)}/feedback/me${submit ? "/submission" : ""}`, {
        method: submit ? "POST" : "PUT", body: { ratings, recommendation: values.get("recommendation"), notes: notes ?? scorecard.data?.notes ?? "" },
      });
      await scorecard.reload();
      if (submit) setDialog(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "The scorecard could not be saved.");
      if (submit) throw cause;
    } finally { setSaving(false); }
  }
  return <>
    <ProductHeading title="Interview scorecard" description="Assigned interviewer · Private hiring workspace" compact className={e.titleBanner} />
    <BusyState loading={interview.loading || scorecard.loading || rubric.loading} />
    <ApiFeedback error={interview.error || scorecard.error || rubric.error} retry={() => { interview.reload(); scorecard.reload(); rubric.reload(); }} />
    <div className={e.split} key={scorecard.data ? "loaded" : "empty"}>
      <section>
        <h2>Mapped evaluation rubric</h2>
        <p>Rate each criterion from 1 (limited evidence) to 5 (strong evidence).</p>
        {!held && canEdit && <p role="status">You can save notes during the interview. Submit your scorecard after the hiring team records a held outcome.</p>}
        {!canEdit && <p role="status">Scorecards are available after a meeting is confirmed. An absent interview is held for manager review.</p>}
        {submitted && <p role="status">This scorecard has been submitted and is now locked.</p>}
        {!rubric.loading && !rubric.error && !rubric.data?.length && (
          <p>The assigned rubric is not available for this interview.</p>
        )}
        <form ref={formRef} onSubmit={(event) => { event.preventDefault(); void persist(false, event.currentTarget); }}>
        {rubric.data?.map((criterion) => <fieldset key={criterion.id} className={e.panel} disabled={submitted || !canEdit}>
          <legend>{criterion.description}</legend>
          <div className={e.actions}>{[1, 2, 3, 4, 5].map((rating) => <label className={e.check} key={rating}>
            <input type="radio" name={`rating:${criterion.id}`} value={rating} defaultChecked={Number(scorecard.data?.ratings[criterion.id]) === rating} />{rating}
          </label>)}</div>
        </fieldset>)}
        <label className={e.field}>Written recommendation<textarea name="recommendation" maxLength={5000} disabled={submitted || !canEdit} defaultValue={scorecard.data?.recommendation || ""} /></label>
        <div className={e.actions}>
          <button type="submit" value="draft" disabled={saving || submitted || !canEdit}>Save draft</button>
          <button type="button" className={e.primary} disabled={saving || submitted || !held} onClick={() => setDialog(true)}>Submit scorecard</button>
        </div>
        </form>
      </section>
      <aside className={e.panel}>
        <h2>Private interview notes</h2><StatusBadge>Hiring manager &amp; assigned interviewer</StatusBadge>
        <p>Notes are only visible to the hiring team.</p>
        <label className={e.field}>Notes<textarea maxLength={5000} disabled={submitted || !canEdit} value={notes ?? scorecard.data?.notes ?? ""} onChange={(event) => setNotes(event.target.value)} /></label>
        <button type="button" disabled={saving || submitted || !canEdit} onClick={async () => { if(formRef.current) await persist(false,formRef.current); }}>Save notes and draft</button>
        <h3>Submission</h3><p>Submitting locks your scorecard for hiring-team review.</p>
      </aside>
    </div>
    {error && <p role="alert" className={e.error}>{error}</p>}
    <WorkspaceFooter />
    {dialog && <ConfirmDialog title="Submit interview scorecard?" description="Complete each rubric rating and your recommendation. Your scorecard will be locked after submission." confirmLabel="Submit scorecard" onConfirm={async () => { if(formRef.current) await persist(true,formRef.current); }} onClose={() => setDialog(false)} />}
  </>;
}
