"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { InterviewPage } from "@/shared/lib/contract.types";
import type { TimeSlot } from "@/features/cand/types/product.types";
import { apiRequest } from "@/shared/lib/api-client";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ProductHeading,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { GoogleCalendarConnection } from "./google-calendar-connection";

type DraftSlot = { startAt: string; endAt: string };
const emptySlot = (): DraftSlot => ({ startAt: "", endAt: "" });
function toLocalInput(value: string): string {
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
    .toISOString()
    .slice(0, 16);
}

export function InterviewAvailability() {
  const params = useSearchParams();
  const [id, setId] = useState(params.get("interview") || "");
  const interviews = useApiResource<InterviewPage>(
    "/v1/interviews?limit=100&offset=0",
  );
  const slots = useApiResource<TimeSlot[]>(
    id ? `/v1/interviews/${resourceId(id)}/availability` : null,
  );
  const [draftState, setDraftState] = useState<{
    interviewId: string;
    rows: DraftSlot[];
  } | null>(null);
  const serverRows = slots.data?.map((slot) => ({
    startAt: toLocalInput(slot.startAt),
    endAt: toLocalInput(slot.endAt),
  }));
  const drafts =
    draftState?.interviewId === id
      ? draftState.rows.length ? draftState.rows : [emptySlot()]
      : serverRows?.length ? serverRows : [emptySlot()];
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  return (
    <>
      <ProductHeading
        title="Your available times"
        description="Interview availability"
        compact
        className={e.titleBanner}
      />
      <label className={e.field}>
        Interview
        <select
          value={id}
          disabled={saving}
          onChange={(event) => {
            const nextId = event.target.value;
            setId(nextId);
            setSaveError("");
            if (!nextId) {
              setDraftState(null);
              return;
            }
            setDraftState({ interviewId: nextId, rows: [emptySlot()] });
            void apiRequest<TimeSlot[]>(`/v1/interviews/${resourceId(nextId)}/availability`)
              .then((saved) => setDraftState((current) => current?.interviewId === nextId ? {
                  interviewId: nextId,
                  rows: saved.length ? saved.map((slot) => ({
                    startAt: toLocalInput(slot.startAt),
                    endAt: toLocalInput(slot.endAt),
                  })) : [emptySlot()],
                } : current))
              .catch((cause) => setSaveError(cause instanceof Error ? cause.message : "Availability could not be loaded."));
          }}
        >
          <option value="">Choose an interview</option>
          {interviews.data?.data.filter((row) => row.status === "pending_confirmation").map((row) => (
            <option key={row.id} value={row.id}>
              {row.anonymousIdentifier ? `Candidate ${row.anonymousIdentifier.slice(0, 8)}` : "Candidate"} · {row.stageName || "Interview"} · {row.id.slice(0, 8)}
            </option>
          ))}
        </select>
      </label>
      <ApiFeedback error={interviews.error} retry={interviews.reload} />
      <GoogleCalendarConnection />
      <BusyState loading={slots.loading} />
      <ApiFeedback error={slots.error} retry={slots.reload} />
      <section className={e.section}>
        <h2>Your available times</h2>
        {drafts.map((draft, index) => (
          <fieldset className={e.grid} key={index}>
            <legend>Availability window {index + 1}</legend>
            {(["startAt", "endAt"] as const).map((key, i) => (
              <label className={e.field} key={key}>
                {i ? "Ends" : "Starts"}
                <input
                  type="datetime-local"
                  value={draft[key]}
                  onChange={(event) => setDraftState({
                    interviewId: id,
                    rows: drafts.map((row, j) => j === index
                      ? { ...row, [key]: event.target.value }
                      : row),
                  })}
                />
              </label>
            ))}
            {drafts.length > 1 && <button type="button" onClick={() => setDraftState({ interviewId: id, rows: drafts.filter((_, j) => j !== index) })}>Remove window</button>}
          </fieldset>
        ))}
        <div className={e.actions}>
          <button
            type="button"
            onClick={() => setDraftState({ interviewId: id, rows: [...drafts, emptySlot()] })}
          >
            Add time interval
          </button>
        </div>
      </section>
      <section className={e.section}>
        <h2>Scheduling</h2>
        <p>
          Candidates can choose a slot that matches the assigned interviewers’
          common availability.
        </p>
      </section>
      <div className={e.actions}>
        <Link href="/interviewer/interviews">Cancel</Link>
        <button className={e.primary} disabled={!id || saving || slots.loading} onClick={async () => {
          setSaving(true); setSaveError("");
          try {
            if (drafts.some((slot) => Boolean(slot.startAt) !== Boolean(slot.endAt))) {
              throw new Error("Complete both the start and end time for every availability window.");
            }
            const incomplete = drafts.filter((slot) => slot.startAt && slot.endAt).some((slot) => Date.parse(slot.endAt) <= Date.parse(slot.startAt));
            if (incomplete) throw new Error("Each availability window must end after it starts.");
            const availabilityRows = drafts.filter((slot) => slot.startAt && slot.endAt).map((slot) => ({ startAt: new Date(slot.startAt).toISOString(), endAt: new Date(slot.endAt).toISOString() }));
            await apiRequest<TimeSlot[]>(`/v1/interviews/${resourceId(id)}/availability`, { method: "PUT", body: { slots: availabilityRows } });
            setDraftState({
              interviewId: id,
              rows: availabilityRows.length ? availabilityRows.map((slot) => ({
                startAt: toLocalInput(slot.startAt),
                endAt: toLocalInput(slot.endAt),
              })) : [emptySlot()],
            });
            slots.reload();
          } catch (cause) {
            setSaveError(cause instanceof Error ? cause.message : "Availability could not be saved.");
          } finally { setSaving(false); }
        }}>
          {saving ? "Saving…" : "Save availability"}
        </button>
      </div>
      {saveError && <p role="alert" className={e.error}>{saveError}</p>}
      <WorkspaceFooter />
    </>
  );
}
