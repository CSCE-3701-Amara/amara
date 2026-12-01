"use client";
import Link from "next/link";
import { useState } from "react";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { InterviewerPage } from "@/shared/lib/contract.types";
import {
  EmptyState,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import e from "@/shared/ui/editor.module.css";
import s from "./interviewer-management.module.css";

const PAGE_SIZE = 20;

function statusTone(status: string): "success" | "warning" | "neutral" {
  if (status === "active") return "success";
  if (status.startsWith("pending")) return "warning";
  return "neutral";
}

function statusLabel(status: string) {
  return status
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export function InterviewerManagement() {
  const [offset, setOffset] = useState(0);
  const team = useApiResource<InterviewerPage>(
    `/v1/companies/me/interviewers?limit=${PAGE_SIZE}&offset=${offset}`,
  );
  return (
    <>
      <ProductHeading
        title="Interviewer management"
        description="Review your company’s interview team and its current account access."
      />
      <p className={s.capabilityNote}>
        Invitations and interview assignments aren’t available here yet. You
        can still review the team roster and manage interview schedules.
      </p>
      <BusyState loading={team.loading} />
      <ApiFeedback error={team.error} retry={team.reload} />
      {team.data && (
        <section className={s.team} aria-labelledby="interviewer-roster-title">
          <header className={s.teamHeading}>
            <div>
              <h2 id="interviewer-roster-title">Team roster</h2>
              <p>
                {team.data.pagination.total}{" "}
                {team.data.pagination.total === 1 ? "interviewer" : "interviewers"}
              </p>
            </div>
          </header>
          {team.data.data.length ? (
            <ul className={s.people}>
              {team.data.data.map((person) => (
                <li className={s.person} key={person.id}>
                  <div className={s.personIdentity}>
                    <h3>{person.name}</h3>
                    <a href={`mailto:${person.email}`}>{person.email}</a>
                  </div>
                  <StatusBadge tone={statusTone(person.accountStatus)}>
                    {statusLabel(person.accountStatus)}
                  </StatusBadge>
                </li>
              ))}
            </ul>
          ) : (
            <EmptyState
              title="No interviewers yet"
              description="Company interviewers will appear here after they create and verify an account."
            />
          )}
          {team.data.pagination.total > PAGE_SIZE && (
            <nav
              className={`${e.actions} ${s.pagination}`}
              aria-label="Interviewer pages"
            >
              <span>
                Page {Math.floor(offset / PAGE_SIZE) + 1} of{" "}
                {Math.ceil(team.data.pagination.total / PAGE_SIZE)}
              </span>
              <button
                disabled={!offset}
                onClick={() =>
                  setOffset((value) => Math.max(0, value - PAGE_SIZE))
                }
              >
                Previous page
              </button>
              <button
                disabled={offset + PAGE_SIZE >= team.data.pagination.total}
                onClick={() => setOffset((value) => value + PAGE_SIZE)}
              >
                Next page
              </button>
            </nav>
          )}
        </section>
      )}
      <div className={e.actions}>
        <Link href="/employer/interviews">Manage interviews</Link>
        <Link href="/employer/grading">Review scorecards</Link>
      </div>
      <WorkspaceFooter />
    </>
  );
}
