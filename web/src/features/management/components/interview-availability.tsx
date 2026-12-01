"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import type { InterviewPage } from "@/shared/lib/contract.types";
import type { TimeSlot } from "@/features/cand/types/product.types";
import { apiRequest } from "@/shared/lib/api-client";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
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

export function InterviewAvailability({ hiringManager = false }: { hiringManager?: boolean }) {
  const workspace = hiringManager ? "/employer" : "/interviewer";
  const params = useSearchParams();
  const [id, setId] = useState(params.get("interview") || "");
  const [pendingInterview, setPendingInterview] = useState<string | null>(null);
  const interviews = useApiResource<InterviewPage>(
    "/v1/interviews?limit=100&offset=0",
  );
  const pendingInterviews = interviews.data?.data.filter(
    (row) => row.status === "pending_confirmation" && (!hiringManager || row.hiringManagerAssigned),
  ) ?? [];
  const slots = useApiResource<TimeSlot[]>(
    id ? `/v1/interviews/${resourceId(id)}/availability${hiringManager ? "?scope=mine" : ""}` : null,
  );
  const [draftState, setDraftState] = useState<{
    interviewId: string;
    rows: DraftSlot[];
  } | null>(null);
  const serverRows = slots.data?.map((slot) => ({
    startAt: toLocalInput(slot.startAt),
    endAt: toLocalInput(slot.endAt),
  }));
  const savedDrafts = serverRows?.length ? serverRows : [emptySlot()];
  const drafts =
    draftState?.interviewId === id
      ? draftState.rows.length ? draftState.rows : [emptySlot()]
      : savedDrafts;
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [saveMessage, setSaveMessage] = useState("");
  const dirty = Boolean(
    slots.data &&
      draftState?.interviewId === id &&
      JSON.stringify(drafts) !== JSON.stringify(savedDrafts),
  );
  useUnsavedChanges(dirty);

  function selectInterview(nextId: string) {
    setId(nextId);
    setSaveError("");
    setSaveMessage("");
    setDraftState(null);
  }

  async function saveAvailability() {
    if (!id) return;
    setSaving(true);
    setSaveError("");
    setSaveMessage("");
    try {
      if (drafts.some((slot) => Boolean(slot.startAt) !== Boolean(slot.endAt))) {
        throw new Error("Complete both the start and end time for every availability window.");
      }
      const completedSlots = drafts.filter((slot) => slot.startAt && slot.endAt);
      for (const slot of completedSlots) {
        const start = Date.parse(slot.startAt);
        const end = Date.parse(slot.endAt);
        if (!Number.isFinite(start) || !Number.isFinite(end)) {
          throw new Error("Enter a valid start and end time for each availability window.");
        }
        if (end <= start) {
          throw new Error("Each availability window must end after it starts.");
        }
      }
      const availabilityRows = completedSlots.map((slot) => ({
        startAt: new Date(slot.startAt).toISOString(),
        endAt: new Date(slot.endAt).toISOString(),
      }));
      await apiRequest<TimeSlot[]>(
        `/v1/interviews/${resourceId(id)}/availability`,
        { method: "PUT", body: { slots: availabilityRows } },
      );
      setDraftState({
        interviewId: id,
        rows: availabilityRows.length
          ? availabilityRows.map((slot) => ({
              startAt: toLocalInput(slot.startAt),
              endAt: toLocalInput(slot.endAt),
            }))
          : [emptySlot()],
      });
      setSaveMessage("Availability saved.");
      slots.reload();
    } catch (cause) {
      setSaveError(
        cause instanceof Error
          ? cause.message
          : "Availability could not be saved.",
      );
    } finally {
      setSaving(false);
    }
  }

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
          disabled={saving || interviews.loading}
          onChange={(event) => {
            const nextId = event.target.value;
            if (dirty) {
              setPendingInterview(nextId);
            } else {
              selectInterview(nextId);
            }
          }}
        >
          <option value="">Choose an interview</option>
          {pendingInterviews.map((row) => (
            <option key={row.id} value={row.id}>
              {row.anonymousIdentifier ? `Candidate ${row.anonymousIdentifier.slice(0, 8)}` : "Candidate"} · {row.stageName || "Interview"} · {row.id.slice(0, 8)}
            </option>
          ))}
        </select>
      </label>
      <BusyState
        loading={interviews.loading}
        message="Loading interviews awaiting availability…"
      />
      <ApiFeedback error={interviews.error} retry={interviews.reload} />
      {!interviews.loading && !interviews.error && !pendingInterviews.length && (
        <EmptyState
          title="No interviews awaiting availability"
          description="Assigned interviews appear here when the hiring team requests times from you."
        >
          <Link href={`${workspace}/interviews`}>View your interviews</Link>
        </EmptyState>
      )}
      <GoogleCalendarConnection />
      <BusyState loading={slots.loading} message="Loading saved availability…" />
      <ApiFeedback error={slots.error} retry={slots.reload} />
      {!id && pendingInterviews.length > 0 && (
        <EmptyState
          title="Choose an interview"
          description="Select an assigned interview to add or update the times you can meet."
        />
      )}
      {id && !slots.loading && !slots.error && (
        <>
          <section className={e.section}>
            <h2>Your available times</h2>
            {!serverRows?.length && !draftState && (
              <p>No times have been shared yet. Add the windows when you can meet.</p>
            )}
            {drafts.map((draft, index) => (
              <fieldset className={e.grid} key={index} disabled={saving}>
                <legend>Availability window {index + 1}</legend>
                {(["startAt", "endAt"] as const).map((key, i) => (
                  <label className={e.field} key={key}>
                    {i ? "Ends" : "Starts"}
                    <input
                      type="datetime-local"
                      value={draft[key]}
                      onChange={(event) => {
                        setSaveError("");
                        setSaveMessage("");
                        setDraftState({
                          interviewId: id,
                          rows: drafts.map((row, j) =>
                            j === index
                              ? { ...row, [key]: event.target.value }
                              : row,
                          ),
                        });
                      }}
                    />
                  </label>
                ))}
                {drafts.length > 1 && (
                  <button
                    type="button"
                    disabled={saving}
                    onClick={() => {
                      setSaveError("");
                      setSaveMessage("");
                      setDraftState({
                        interviewId: id,
                        rows: drafts.filter((_, j) => j !== index),
                      });
                    }}
                  >
                    Remove window
                  </button>
                )}
              </fieldset>
            ))}
            <div className={e.actions}>
              <button
                type="button"
                disabled={saving}
                onClick={() => {
                  setSaveError("");
                  setSaveMessage("");
                  setDraftState({ interviewId: id, rows: [...drafts, emptySlot()] });
                }}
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
        </>
      )}
      <div className={e.actions}>
        <Link href={`${workspace}/interviews`}>Cancel</Link>
        {id && (
          <button
            className={e.primary}
            disabled={saving || slots.loading || !!slots.error || !slots.data}
            onClick={saveAvailability}
          >
            {saving ? "Saving…" : "Save availability"}
          </button>
        )}
      </div>
      {saveError && <p role="alert" className={e.error}>{saveError}</p>}
      {saveMessage && <p role="status">{saveMessage}</p>}
      <WorkspaceFooter />
      {pendingInterview !== null && (
        <ConfirmDialog
          title="Discard unsaved availability?"
          description="Your changes to this interview have not been saved. Switching interviews will discard them."
          confirmLabel="Discard changes"
          intent="warning"
          onConfirm={async () => selectInterview(pendingInterview)}
          onClose={() => setPendingInterview(null)}
        />
      )}
    </>
  );
}
