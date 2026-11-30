"use client";
import { useSearchParams } from "next/navigation";
import { useRef, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { FeedbackView } from "@/shared/lib/contract.types";
import {
  ConfirmDialog,
  ProductHeading,
  UnavailableNotice,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";

export function FeedbackAuthor({ id }: { id: string }) {
  const params = useSearchParams();
  const [reviewedRevision, setReviewedRevision] = useState<string>();
  const [edited, setEdited] = useState<{ revision?: string; text: string }>();
  const [preview, setPreview] = useState(false);
  const [saveError, setSaveError] = useState<Error>();
  const [saving, setSaving] = useState(false);
  const draft = useRef<HTMLTextAreaElement>(null);
  const rejection = params.get("state") === "rejection";
  const path = `/v1/${rejection ? "pipeline-executions" : "stage-executions"}/${resourceId(id)}/${rejection ? "rejection-feedback" : "feedback"}`;
  const record = useApiResource<FeedbackView>(path);
  const dirty = edited !== undefined && edited.revision === record.data?.revision && edited.text !== (record.data?.feedback || "");
  return (
    <>
      <ProductHeading
        title={rejection ? "Review rejection feedback" : "Feedback authoring"}
        description="Draft, review, and release candidate feedback after a hiring decision"
      />
      {!rejection && <UnavailableNotice>Stage feedback editing is unavailable here.</UnavailableNotice>}
      <BusyState loading={record.loading} />
      <ApiFeedback error={record.error} retry={record.reload} />
      <ApiFeedback error={saveError} />
      <section className={e.panel}>
        <h2>Feedback type</h2>
        <p>{rejection ? "Rejection feedback" : "Stage feedback"}</p>
      </section>
      <section className={e.panel}>
        <h2>Draft message</h2>
        <label className={e.field}>
          Candidate feedback
          <textarea
            ref={draft}
            key={record.data?.revision || record.data?.feedback || "empty"}
            onChange={(event) => setEdited({ revision: record.data?.revision, text: event.target.value })}
            name="feedback"
            defaultValue={record.data?.feedback || ""}
            maxLength={5000}
            readOnly={!rejection || !record.data || !!record.data.releasedAt}
          />
        </label>
        {record.data?.feedbackIsAiGenerated && (
          <p>System generated draft · Human approval required</p>
        )}
      </section>
      <section className={e.panel}>
        <h2>Internal review</h2>
        <p>
          {record.data?.approvedAt
            ? "Approved"
            : "Hiring manager approval required"}
        </p>
      </section>
      <section className={e.panel}>
        <h2>Candidate visibility</h2>
        <p>
          {record.data?.releasedAt
            ? "Released"
            : "Hidden until approved and released. Release is recorded in the application timeline."}
        </p>
      </section>
      <div className={e.actions}>
        <button disabled={!rejection || !record.data || !!record.data.releasedAt || saving} onClick={async () => {
          setSaveError(undefined);
          setSaving(true);
          try {
            await apiRequest<FeedbackView>(path, { method: "PUT", body: { feedback: draft.current?.value.trim() } });
            setEdited(undefined);
            record.reload();
          } catch (error) {
            setSaveError(toError(error));
          } finally {
            setSaving(false);
          }
        }}>Save draft</button>
        <button onClick={() => setPreview(!preview)} aria-expanded={preview}>
          Preview candidate view
        </button>
        <button className={e.primary} disabled={!rejection || !record.data?.feedback || !!record.data.releasedAt || saving || dirty || !record.data.revision} onClick={() => setReviewedRevision(record.data?.revision)}>
          Approve and release
        </button>
      </div>
      {preview && (
        <section className={e.panel}>
          <h2>Candidate preview · Saved feedback</h2>
          <p>
            {record.data?.feedback ||
              "No saved candidate feedback is available."}
          </p>
        </section>
      )}
      <WorkspaceFooter />
      {reviewedRevision && (
        <ConfirmDialog
          title="Release candidate feedback?"
          description="Only approved candidate-facing feedback is released. Private scorecard notes remain confidential."
          confirmLabel="Approve and release"
          intent="success"
          onConfirm={async () => {
            await apiRequest<FeedbackView>(`${path}/release`, { method: "POST", body: { expectedRevision: reviewedRevision } });
            record.reload();
          }}
          onClose={() => setReviewedRevision(undefined)}
        />
      )}
    </>
  );
}
