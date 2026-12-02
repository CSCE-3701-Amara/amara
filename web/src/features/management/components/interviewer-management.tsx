"use client";
import Link from "next/link";
import { useState } from "react";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { apiRequest } from "@/shared/lib/api-client";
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
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [codeError, setCodeError] = useState<Error>();
  const [copyStatus, setCopyStatus] = useState("");
  const team = useApiResource<InterviewerPage>(
    `/v1/companies/me/interviewers?limit=${PAGE_SIZE}&offset=${offset}`,
  );

  async function generateCode() {
    if (busy) return;
    setBusy(true);
    setCodeError(undefined);
    setCopyStatus("");
    try {
      const result = await apiRequest<{ code: string }>(
        "/v1/companies/me/interviewer-code",
        { method: "POST" },
      );
      setCode(result.code);
    } catch (error) {
      setCodeError(
        error instanceof Error
          ? error
          : new Error("The invitation code could not be created."),
      );
    } finally {
      setBusy(false);
    }
  }

  async function copyCode() {
    try {
      await navigator.clipboard.writeText(code);
      setCopyStatus("Invitation code copied.");
    } catch {
      setCopyStatus("Select and copy the invitation code above.");
    }
  }

  return (
    <>
      <ProductHeading
        title="Interviewer management"
        description="Invite interviewers and review your company’s interview team and account access."
      />
      <section
        className={s.invitation}
        aria-labelledby="interviewer-invitation-title"
      >
        <h2 id="interviewer-invitation-title">Invite interviewers</h2>
        <p>
          Create a company invitation code and share it privately with your
          interviewers. They select Interviewer during sign-up and enter this
          code to join your company.
        </p>
        <p>
          Keep a copy before leaving this page. Creating a new code replaces the
          previous code; existing interviewer accounts keep their company access.
        </p>
        <div className={e.actions}>
          <button type="button" disabled={busy} onClick={() => void generateCode()}>
            {busy ? "Creating code…" : "Create invitation code"}
          </button>
          <Link href="/register?account=interviewer">Interviewer sign-up</Link>
        </div>
        <ApiFeedback error={codeError} />
        {code && (
          <div className={s.invitationCode}>
            <label htmlFor="interviewer-invitation-code">
              Company invitation code
            </label>
            <input
              id="interviewer-invitation-code"
              value={code}
              readOnly
              spellCheck={false}
              autoComplete="off"
              onFocus={(event) => event.target.select()}
            />
            <button type="button" onClick={() => void copyCode()}>
              Copy invitation code
            </button>
            {copyStatus && <p role="status">{copyStatus}</p>}
          </div>
        )}
      </section>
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
