"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { InterviewPage } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import s from "./interviews.module.css";
import { GoogleCalendarConnection } from "./google-calendar-connection";

type InterviewAssignmentReview = {
  interviewerId: string;
  name: string;
  accountType: "company" | "interviewer";
  scorecardStatus: "pending" | "submitted" | "waived";
  notes?: string | null;
  notesUpdatedAt?: string | null;
  ratings: Record<string, number>;
  recommendation?: string | null;
  submittedAt?: string | null;
  waiverReason?: string | null;
};

type InterviewCriterion = {
  id: string;
  description: string;
  amara?: string;
};

type InterviewOutcome = "held" | "candidate_absent" | "interviewer_absent";
const PAGE_SIZE = 20;

function interviewStatus(interview: InterviewPage["data"][number]) {
  if (interview.outcome === "held") return { label: "Held", tone: "success" as const };
  if (interview.outcome === "candidate_absent") {
    return { label: "Candidate absent", tone: "warning" as const };
  }
  if (interview.outcome === "interviewer_absent") {
    return { label: "Interviewer absent", tone: "warning" as const };
  }
  switch (interview.status) {
    case "pending_confirmation":
      return { label: "Awaiting availability", tone: "warning" as const };
    case "reschedule_required":
      return { label: "Reschedule required", tone: "warning" as const };
    case "confirmed":
      return { label: "Scheduled", tone: "success" as const };
    case "completed":
      return { label: "Completed", tone: "neutral" as const };
    case "cancelled":
      return { label: "Cancelled", tone: "neutral" as const };
  }
}

function interviewLabel(interview: InterviewPage["data"][number]) {
  return interview.anonymousIdentifier
    ? `Candidate ${interview.anonymousIdentifier.slice(0, 8)}`
    : `Interview ${interview.id.slice(0, 8)}`;
}

export function Interviews({ interviewer = false }: { interviewer?: boolean }) {
  const [dialog, setDialog] = useState<"outcome" | "waiver" | null>(null);
  const [selected, setSelected] = useState("");
  const [waiverInterviewerId, setWaiverInterviewerId] = useState("");
  const [offset, setOffset] = useState(0);
  const [outcome, setOutcome] = useState<InterviewOutcome>("held");
  const [now, setNow] = useState(0);
  useEffect(() => {
    const initialClock = window.setTimeout(() => setNow(Date.now()), 0);
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => {
      window.clearTimeout(initialClock);
      window.clearInterval(timer);
    };
  }, []);
  function selectInterview(id: string) {
    if (selected !== id) setOutcome("held");
    setSelected(id);
  }
  function changePage(nextOffset: number) {
    setSelected("");
    setOutcome("held");
    setOffset(nextOffset);
  }
  const resource = useApiResource<InterviewPage>(
    `/v1/interviews?limit=${PAGE_SIZE}&offset=${offset}`,
  );
  const reloadSchedule = resource.reload;
  useEffect(() => {
    const controller = new AbortController();
    let timer: number;
    async function refreshSchedule() {
      try {
        const latest = await apiRequest<InterviewPage>(`/v1/interviews?limit=${PAGE_SIZE}&offset=${offset}`, { signal: controller.signal });
        if (!controller.signal.aborted && JSON.stringify(latest) !== JSON.stringify(resource.data)) {
          reloadSchedule();
        }
      } catch {
        // The schedule remains available during a temporary connection failure.
      }
      if (!controller.signal.aborted) timer = window.setTimeout(refreshSchedule, 10_000);
    }
    timer = window.setTimeout(refreshSchedule, 10_000);
    return () => { controller.abort(); window.clearTimeout(timer); };
  }, [offset, resource.data, reloadSchedule]);
  const assignments = useApiResource<InterviewAssignmentReview[]>(
    !interviewer && selected
      ? `/v1/interviews/${resourceId(selected)}/assignments`
      : null,
  );
  const rubric = useApiResource<InterviewCriterion[]>(
    !interviewer && selected
      ? `/v1/interviews/${resourceId(selected)}/rubric`
      : null,
  );
  const active = resource.data?.data.find((interview) => interview.id === selected);
  const canRecordOutcome = Boolean(
    active?.status === "confirmed" &&
      now > 0 && Date.parse(active.scheduledEndAt) <= now,
  );
  const canReviewScorecards = Boolean(
    active?.status === "completed" && active.outcome === "held",
  );
  const waiverTarget = assignments.data?.find(
    (assignment) => assignment.interviewerId === waiverInterviewerId,
  );

  return (
    <>
      <ProductHeading
        title={interviewer ? "Your interviews" : "Interview manager"}
        description={
          interviewer
            ? "Assigned interviews and scorecards"
            : "Manage interview schedules, feedback, and outcomes."
        }
        compact
        className={e.titleBanner}
      />
      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error} retry={resource.reload} />
      <nav className={e.actions} aria-label="Interview management">
        {interviewer ? (
          <Link href="/interviewer/availability">Manage availability</Link>
        ) : (
          <Link href="/employer/interviewers">Manage interview team</Link>
        )}
        <Link href={interviewer ? "/interviewer/grading" : "/employer/grading"}>
          Review grading
        </Link>
      </nav>
      <GoogleCalendarConnection />

      <div className={s.layout}>
        <section className={s.schedule} aria-label="Interview schedule">
          <div className={s.sectionHeading}>
            <div>
              <h2>Schedule</h2>
              <p>Choose an interview to view its details and scorecards.</p>
            </div>
            <span className={s.interviewCount}>
              {resource.data
                ? `${resource.data.pagination.total} interviews`
                : resource.loading
                  ? "Loading interviews…"
                  : resource.error
                    ? "Interview count unavailable"
                    : "0 interviews"}
            </span>
          </div>
          {resource.data?.data.length ? (
            <div className={`${e.tableWrap} ${s.tableWrap}`}>
              <table className={`${e.table} ${s.table}`}>
                <thead>
                  <tr>
                    <th scope="col">Interview</th>
                    <th scope="col">Booking window / time</th>
                    <th scope="col">Status</th>
                    <th scope="col">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {resource.data?.data.map((row) => (
                    <tr
                      key={row.id}
                      className={row.id === selected ? s.selectedRow : undefined}
                    >
                      <td data-label="Interview">
                        <button
                          aria-pressed={row.id === selected}
                          type="button"
                          onClick={() => selectInterview(row.id)}
                        >
                          {interviewLabel(row)}
                        </button>
                        <small className={s.metaLine}>
                          {[row.jobTitle, row.stageName].filter(Boolean).join(" · ")}
                        </small>
                      </td>
                      <td data-label="Booking window / time">
                        {row.status === "pending_confirmation" && (
                          <strong>Booking window: </strong>
                        )}
                        {new Date(row.scheduledStartAt).toLocaleString()} –{" "}
                        {new Date(row.scheduledEndAt).toLocaleString()}
                      </td>
                      <td data-label="Status">
                        <StatusBadge tone={interviewStatus(row).tone}>
                          {interviewStatus(row).label}
                        </StatusBadge>
                      </td>
                      <td data-label="Action">
                        <div className={s.rowActions}>
                          {interviewer ? (
                            row.status === "pending_confirmation" ? (
                              <Link href={`/interviewer/availability?interview=${resourceId(row.id)}`}>
                                Set availability
                              </Link>
                            ) : row.status === "confirmed" ||
                              (row.status === "completed" && row.outcome === "held") ? (
                              <Link href={`/interviewer/interviews/${resourceId(row.id)}/scorecard`}>
                                Open scorecard
                              </Link>
                            ) : (
                              <span>Scorecard unavailable</span>
                            )
                          ) : row.status === "completed" ? (
                            <span>{interviewStatus(row).label}</span>
                          ) : row.status === "confirmed" &&
                            now > 0 && Date.parse(row.scheduledEndAt) <= now ? (
                            <button
                              type="button"
                              aria-label={`Record outcome for ${interviewLabel(row)}`}
                              onClick={() => {
                                selectInterview(row.id);
                                setDialog("outcome");
                              }}
                            >
                              Record outcome
                            </button>
                          ) : (
                            <span>Awaiting interview</span>
                          )}
                          {!interviewer && row.hiringManagerAssigned && row.status === "pending_confirmation" && (
                            <Link href={`/employer/interviews/availability?interview=${resourceId(row.id)}`}>
                              Set my availability
                            </Link>
                          )}
                          {!interviewer && row.hiringManagerAssigned &&
                            (row.status === "confirmed" || (row.status === "completed" && row.outcome === "held")) && (
                            <Link href={`/employer/interviews/${resourceId(row.id)}/scorecard`}>
                              Open my scorecard
                            </Link>
                          )}
                          {row.status === "confirmed" &&
                            row.joinUrl &&
                            /^https?:\/\//.test(row.joinUrl) && (
                              <a
                                href={row.joinUrl}
                                target="_blank"
                                rel="noopener noreferrer"
                              >
                                Join meeting
                              </a>
                            )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : null}
          {resource.data && !resource.data.data.length && (
            <EmptyState
              title="No interviews available"
              description="Interviews appear here when a live interview stage is assigned in a published pipeline."
            />
          )}
        </section>

        <section className={s.details} aria-label="Interview details">
          <h2>Interview details</h2>
          {active ? (
            <>
              <p className={s.activeCandidate}>{interviewLabel(active)}</p>
              <p className={s.activeMeta}>
                {[active.jobTitle, active.stageName].filter(Boolean).join(" · ") || "Live interview"}
              </p>
              <StatusBadge tone={interviewStatus(active).tone}>
                {interviewStatus(active).label}
              </StatusBadge>
              <p>Video meeting: Google Meet</p>
              {active.status === "confirmed" && active.joinUrl && /^https?:\/\//.test(active.joinUrl) ? (
                <a href={active.joinUrl} target="_blank" rel="noopener noreferrer">Join Google Meet</a>
              ) : active.status === "pending_confirmation" && (
                <p>The meeting link will appear when the candidate’s booking is confirmed.</p>
              )}
              <dl className={s.interviewTimes}>
                <div>
                  <dt>Starts</dt>
                  <dd>{new Date(active.scheduledStartAt).toLocaleString()}</dd>
                </div>
                <div>
                  <dt>Ends</dt>
                  <dd>{new Date(active.scheduledEndAt).toLocaleString()}</dd>
                </div>
              </dl>
            </>
          ) : (
            <p>Select an interview to review its schedule and scorecards.</p>
          )}
          {active && (
            <p>
              Absence holds the stage and does not record a failing score. A
              meeting is joinable only after provider confirmation.
            </p>
          )}
          {!interviewer && active && (
            <label className={e.field}>
              Interview outcome
              <select
                value={outcome}
                disabled={!canRecordOutcome}
                onChange={(event) => setOutcome(event.target.value as InterviewOutcome)}
              >
                <option value="held">Held</option>
                <option value="candidate_absent">Candidate absent</option>
                <option value="interviewer_absent">Interviewer absent</option>
              </select>
            </label>
          )}
          <div className={e.actions}>
            <Link
              href={
                interviewer
                  ? `/interviewer/availability${selected ? `?interview=${resourceId(selected)}` : ""}`
                  : "/employer/interviewers"
              }
            >
              {interviewer ? "View availability" : "View interview team"}
            </Link>
            {!interviewer && active?.status === "confirmed" && (
              <button
                disabled={!canRecordOutcome}
                onClick={() => setDialog("outcome")}
              >
                Confirm selected outcome
              </button>
            )}
          </div>
          {!interviewer && active?.status === "confirmed" && !canRecordOutcome && (
            <p className={s.detailHint}>You can record the outcome after the scheduled end time.</p>
          )}

          {!interviewer && active && (
            <section className={s.feedback} aria-label="Interviewer scorecards">
              <h3>Interview team feedback</h3>
              <ApiFeedback
                error={assignments.error || rubric.error}
                retry={() => {
                  assignments.reload();
                  rubric.reload();
                }}
              />
              {assignments.loading || rubric.loading ? (
                <p>Loading interviewer feedback…</p>
              ) : assignments.error ? null : assignments.data?.length ? (
                assignments.data.map((assignment) => (
                  <article key={assignment.interviewerId} className={s.feedbackCard}>
                    <div className={s.feedbackHeading}>
                      <strong>{assignment.accountType === "company" ? `${assignment.name} (Hiring manager)` : assignment.name}</strong>
                      <StatusBadge>{assignment.scorecardStatus}</StatusBadge>
                    </div>
                    {assignment.scorecardStatus === "submitted" && (
                      <>
                        <h4>Ratings</h4>
                        <ul>
                          {(rubric.data ?? []).map((criterion) => (
                            <li key={criterion.id}>
                              {criterion.description}: {assignment.ratings?.[criterion.id] ?? "—"}/5
                            </li>
                          ))}
                        </ul>
                        {assignment.recommendation && (
                          <p><strong>Recommendation:</strong> {assignment.recommendation}</p>
                        )}
                        {assignment.notes && (
                          <p><strong>Private notes:</strong> {assignment.notes}</p>
                        )}
                        {assignment.notesUpdatedAt && (
                          <small>Notes updated {new Date(assignment.notesUpdatedAt).toLocaleString()}</small>
                        )}
                        {assignment.submittedAt && (
                          <small>Submitted {new Date(assignment.submittedAt).toLocaleString()}</small>
                        )}
                      </>
                    )}
                    {assignment.scorecardStatus === "pending" && assignment.notes && (
                      <>
                        <p><strong>Draft notes:</strong> {assignment.notes}</p>
                        {assignment.notesUpdatedAt && (
                          <small>Notes updated {new Date(assignment.notesUpdatedAt).toLocaleString()}</small>
                        )}
                      </>
                    )}
                    {assignment.scorecardStatus === "waived" && assignment.waiverReason && (
                      <p><strong>Waiver reason:</strong> {assignment.waiverReason}</p>
                    )}
                    {canReviewScorecards && assignment.scorecardStatus === "pending" && (
                      <button
                        type="button"
                        onClick={() => {
                          setWaiverInterviewerId(assignment.interviewerId);
                          setDialog("waiver");
                        }}
                      >
                        Waive missing scorecard
                      </button>
                    )}
                  </article>
                ))
              ) : (
                <p>No interviewer assignments are available.</p>
              )}
              {!canReviewScorecards && active.status === "completed" && (
                <p>Scorecards can only be reviewed or waived after an interview marked as held.</p>
              )}
            </section>
          )}
        </section>
      </div>

      {resource.data && resource.data.pagination.total > PAGE_SIZE && (
        <div className={e.actions}>
          <span className={s.pageCount}>
            Page {Math.floor(offset / PAGE_SIZE) + 1} of{" "}
            {Math.max(1, Math.ceil(resource.data.pagination.total / PAGE_SIZE))}
          </span>
          <button
            disabled={!offset}
            onClick={() => changePage(Math.max(0, offset - PAGE_SIZE))}
          >
            Previous page
          </button>
          <button
            disabled={offset + PAGE_SIZE >= resource.data.pagination.total}
            onClick={() => changePage(offset + PAGE_SIZE)}
          >
            Next page
          </button>
        </div>
      )}
      <WorkspaceFooter />

      {dialog && (
        <ConfirmDialog
          title={dialog === "waiver" ? "Waive missing scorecard?" : "Record interview outcome?"}
          description={
            dialog === "waiver"
              ? `Waive the pending scorecard from ${waiverTarget?.name || "this interviewer"}? A waiver cannot create a score.`
              : `Record this interview as ${outcome.replaceAll("_", " ")}. Absence holds the stage without recording a failing score.`
          }
          confirmLabel={dialog === "waiver" ? "Record waiver" : "Record outcome"}
          reason={dialog === "waiver"}
          onConfirm={async (reason) => {
            if (!active) throw new Error("Select an authorized interview first.");
            if (dialog === "waiver") {
              if (!waiverTarget || !canReviewScorecards) {
                throw new Error("Select a pending scorecard for a completed held interview.");
              }
              await apiRequest(
                `/v1/interviews/${resourceId(active.id)}/assignments/${resourceId(waiverTarget.interviewerId)}/waiver`,
                { method: "POST", body: { reason } },
              );
              await assignments.reload();
            } else {
              await apiRequest(`/v1/interviews/${resourceId(active.id)}/outcome`, {
                method: "POST",
                body: { outcome },
              });
              await resource.reload();
              await assignments.reload();
            }
          }}
          onClose={() => {
            setDialog(null);
            setWaiverInterviewerId("");
          }}
        />
      )}
    </>
  );
}
