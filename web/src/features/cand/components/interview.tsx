"use client";
import Link from "next/link";
import { Calendar, localDateKey } from "@/shared/ui/calendar";
import { useEffect, useState } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { apiRequest } from "@/shared/lib/api-client";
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
} from "@/shared/ui/product-ui";
import type { Interview, TimeSlot } from "../types/product.types";
import styles from "./candidate.module.css";
export function CandidateInterview({ id }: { id: string }) {
  const [dialog, setDialog] = useState<string | null>(null);
  const [selected, setSelected] = useState<TimeSlot>();
  const interview = useApiResource<Interview>(
    `/v1/interviews/${resourceId(id)}`,
  );
  const availability = useApiResource<TimeSlot[]>(
    `/v1/interviews/${resourceId(id)}/availability`,
  );
  const calendar = useApiResource<{ configured: boolean }>(
    "/v1/google-calendar/status",
  );
  const error = interview.error || availability.error || calendar.error;
  const slots = availability.data || [];
  const dates = [
    ...new Set(slots.map((slot) => localDateKey(new Date(slot.startAt)))),
  ];
  const status = interview.data?.status;
  const bookingPending = interview.data?.bookingStatus === "pending";
  const canSchedule = !bookingPending && (status === "pending_confirmation" || status === "confirmed");
  const bookingReady = calendar.data?.configured === true && interview.data?.calendarReady === true;
  const reloadInterview = interview.reload;
  const reloadAvailability = availability.reload;
  useEffect(() => {
    if (!bookingPending) return;
    const request = new AbortController();
    let timer: number;
    async function pollBooking() {
      try {
        const latest = await apiRequest<Interview>(`/v1/interviews/${resourceId(id)}`, { signal: request.signal });
        if (latest.bookingStatus !== "pending" && !request.signal.aborted) {
          reloadInterview();
          reloadAvailability();
          return;
        }
      } catch {
        // A temporary connection failure does not end the booking request.
      }
      if (!request.signal.aborted) timer = window.setTimeout(pollBooking, 5_000);
    }
    timer = window.setTimeout(pollBooking, 5_000);
    return () => {
      request.abort();
      window.clearTimeout(timer);
    };
  }, [bookingPending, id, reloadInterview, reloadAvailability]);
  const statusLabel =
    bookingPending
      ? "Confirming your interview"
      : status === "pending_confirmation"
      ? "Choose an available time"
      : status === "confirmed"
        ? "Interview scheduled"
        : status === "completed"
          ? "Interview completed"
          : status?.replaceAll("_", " ") || "Loading status";
  const pageTitle =
    status === "confirmed"
      ? "Your interview is scheduled"
      : status === "completed"
        ? "Interview completed"
        : "Schedule your interview";
  const pageDescription =
    status === "confirmed"
      ? "Review the scheduled time and meeting details."
      : status === "completed"
        ? "Review the details of your conversation."
        : "Choose a date and time to meet the hiring team.";
  const [day, setDay] = useState("");
  const displayedDay = day || dates[0] || "";
  return (
    <section data-figma-node="375:1077">
      <ProductHeading
        title={pageTitle}
        description={pageDescription}
      />
      <section className={styles.panel}>
        <div className={s.actions}>
          <h2>Meet the hiring team</h2>
          {status && <StatusBadge>{statusLabel}</StatusBadge>}
        </div>
        {bookingPending && (
          <p role="status">We’re confirming your selected time with Google Calendar. We’ll notify you when it’s ready or if you need to choose another time.</p>
        )}
        {interview.data?.bookingStatus === "choose_another_slot" && (
          <p role="status">We couldn’t confirm your selected time. Choose another offered time below.</p>
        )}
        {status === "pending_confirmation" && !interview.data?.bookingStatus && (
          <p>Meeting details will appear here after you confirm a time.</p>
        )}
        {interview.data &&
          (status === "confirmed" || status === "completed") && (
            <p className={styles.notice}>
              {status === "confirmed"
                ? "Scheduled for"
                : "This interview took place"}{" "}
              {new Date(interview.data.scheduledStartAt).toLocaleString()} –{" "}
              {new Date(interview.data.scheduledEndAt).toLocaleTimeString(
                undefined,
                { hour: "2-digit", minute: "2-digit" },
              )}{" "}
              (your local time).
            </p>
          )}
        {status === "confirmed" &&
          interview.data?.joinUrl &&
          /^https?:\/\//.test(interview.data.joinUrl) && (
            <a
              href={interview.data.joinUrl}
              target="_blank"
              rel="noopener noreferrer"
            >
              Join interview
            </a>
          )}
      </section>
      <BusyState
        loading={interview.loading || availability.loading || calendar.loading}
        message="Loading interview details and available times…"
      />
      <ApiFeedback
        error={error}
        retry={() => {
          interview.reload();
          availability.reload();
          calendar.reload();
        }}
      />
      {calendar.data?.configured === false && (
        <p role="status" className={styles.notice}>
          Interview scheduling is waiting for the hiring team to connect Google Calendar. You can review the available times now; booking will open after setup.
        </p>
      )}
      {calendar.data?.configured === true &&
        interview.data?.calendarReady === false && (
          <p role="status" className={styles.notice}>
            The hiring team is connecting a calendar for this interview. You can
            review available times and book when the connection is ready.
          </p>
        )}
      {canSchedule && (
        <div className={styles.schedule}>
          <section className={styles.panel}>
            <h2>{status === "confirmed" ? "Choose a new date" : "Choose a date"}</h2>
            <p>All times are shown in your local timezone.</p>
            {!availability.loading &&
              !availability.error &&
              availability.data &&
              !dates.length && (
                <p role="status">
                  {status === "confirmed"
                    ? "No alternative times are available for rescheduling. Your current interview time is still scheduled."
                    : "No interview times are available right now. Check back later, or contact the hiring team if your scheduling window is closing."}
                </p>
              )}
            {dates.length > 0 && (
              <Calendar
                dates={dates}
                selected={displayedDay}
                onSelect={(date) => {
                  setDay(date);
                  setSelected(undefined);
                }}
              />
            )}
          </section>
          {dates.length > 0 && (
            <section className={styles.panel}>
              <h2>Available times</h2>
              <div className={styles.slots}>
                {slots
                  .filter(
                    (slot) => localDateKey(new Date(slot.startAt)) === displayedDay,
                  )
                  .map((slot) => (
                    <button
                      key={slot.startAt}
                      type="button"
                      aria-pressed={selected?.startAt === slot.startAt}
                      onClick={() => setSelected(slot)}
                    >
                      {new Date(slot.startAt).toLocaleTimeString(undefined, {
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                      <br />
                      {Math.round(
                        (Date.parse(slot.endAt) - Date.parse(slot.startAt)) / 60000,
                      )}{" "}
                      minutes
                    </button>
                  ))}
              </div>
              <div className={s.actions}>
                {status === "pending_confirmation" && (
                  <button
                    type="button"
                    className={s.primary}
                    disabled={
                      !selected ||
                      !bookingReady
                    }
                    onClick={() => setDialog("confirm")}
                  >
                    Confirm interview time
                  </button>
                )}
                {status === "confirmed" && (
                  <button
                    type="button"
                    disabled={
                      !selected ||
                      !bookingReady ||
                      (interview.data?.rescheduleCount ?? 0) >= 2
                    }
                    onClick={() => setDialog("reschedule")}
                  >
                    Reschedule interview
                  </button>
                )}
              </div>
              {!selected && <p>Choose an available time to continue.</p>}
              {selected && !bookingReady && !interview.loading && !calendar.loading && (
                <div className={styles.notice} role="status">
                  <p>
                    {calendar.data?.configured === false
                      ? "Your time is selected. Booking is waiting for the hiring team to finish calendar setup."
                      : "Your time is selected. Booking opens when your interviewer or hiring manager connects their Google Calendar. Ask the hiring team to connect their account from Interview availability."}
                  </p>
                  <button type="button" onClick={() => {
                    interview.reload();
                    calendar.reload();
                  }}>Check booking readiness</button>
                </div>
              )}
              {status === "confirmed" &&
                (interview.data?.rescheduleCount ?? 0) >= 2 && (
                  <p>
                    You’ve reached the limit for changing this interview.
                    Contact the hiring team if you need help.
                  </p>
                )}
            </section>
          )}
        </div>
      )}
      <Link href="/candidate/applications">Back to applications</Link>
      {dialog && (
        <ConfirmDialog
          title={
            dialog === "reschedule"
              ? "Reschedule interview?"
              : "Confirm interview time?"
          }
          description={
            selected
              ? `You selected ${new Date(selected.startAt).toLocaleString()}. We’ll check the calendar and confirm the meeting.`
              : "Review your interview time before continuing."
          }
          confirmLabel={dialog === "reschedule" ? "Reschedule" : "Confirm time"}
          intent="success"
          onConfirm={async () => {
            if (!selected) throw new Error("Choose an available time first.");
            await apiRequest(`/v1/interviews/${resourceId(id)}/${dialog === "reschedule" ? "reschedules" : "confirmation"}`, {
              method: "POST", body: { slot: selected },
            });
            setSelected(undefined);
            interview.reload();
            availability.reload();
          }}
          onClose={() => setDialog(null)}
        />
      )}
    </section>
  );
}
