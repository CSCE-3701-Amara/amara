"use client";

import Link from "next/link";
import { useState } from "react";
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

export function Interviews({ interviewer = false }: { interviewer?: boolean }) {
  const [dialog, setDialog] = useState<"outcome" | "waiver" | null>(null);
  const [selected, setSelected] = useState("");
  const [waiverInterviewerId, setWaiverInterviewerId] = useState("");
  const [offset, setOffset] = useState(0);
  const [outcome, setOutcome] = useState<InterviewOutcome>("held");
  const resource = useApiResource<InterviewPage>(
    `/v1/interviews?limit=20&offset=${offset}`,
  );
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
      Date.parse(active.scheduledEndAt) <= Date.now(),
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
            <span>
              {resource.data
                ? `${resource.data.pagination.total} interviews`
                : resource.loading
                  ? "Loading interviews…"
                  : resource.error
                    ? "Interview count unavailable"
                    : "0 interviews"}
            </span>
          </div>
          <div className={e.tableWrap}>
            <table className={e.table}>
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
                    <td>
                      <button
                        aria-pressed={row.id === selected}
                        onClick={() => setSelected(row.id)}
                      >
                        {row.anonymousIdentifier
                          ? `Candidate ${row.anonymousIdentifier.slice(0, 8)}`
                          : `Interview ${row.id.slice(0, 8)}`}
                      </button>
                      <small className={s.metaLine}>
                        {[row.jobTitle, row.stageName].filter(Boolean).join(" · ")}
                      </small>
                    </td>
                    <td>
                      {row.status === "pending_confirmation" && (
                        <strong>Booking window: </strong>
                      )}
                      {new Date(row.scheduledStartAt).toLocaleString()} –{" "}
                      {new Date(row.scheduledEndAt).toLocaleString()}
                    </td>
                    <td>
                      {row.outcome?.replaceAll("_", " ") || row.status.replaceAll("_", " ")}
                    </td>
                    <td>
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
                          <span>{row.outcome?.replaceAll("_", " ") || "Outcome recorded"}</span>
                        ) : row.status === "confirmed" &&
                          Date.parse(row.scheduledEndAt) <= Date.now() ? (
                          <button
                            onClick={() => {
                              setSelected(row.id);
                              setDialog("outcome");
                            }}
                          >
                            Record outcome
                          </button>
                        ) : (
                          <span>Awaiting interview</span>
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
          {resource.data && !resource.data.data.length && (
              <EmptyState
                title="No interviews available"
                description="Interviews appear here when a live interview stage is assigned in a published pipeline."
              />
            )}
        </section>

        <section className={s.details} aria-label="Interview details">
          <h2>Selected interview</h2>
          <p>
            {active
              ? `${active.status.replaceAll("_", " ")} · ${new Date(active.scheduledStartAt).toLocaleString()}`
              : "Select an interview to review its scheduling details."}
          </p>
          <p>
            Absence holds the stage and does not record a failing score. A
            meeting is joinable only after provider confirmation.
          </p>
          {!interviewer && (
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
            {!interviewer && (
              <button
                disabled={!canRecordOutcome}
                onClick={() => setDialog("outcome")}
              >
                Record outcome
              </button>
            )}
          </div>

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
                      <strong>{assignment.name}</strong>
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
