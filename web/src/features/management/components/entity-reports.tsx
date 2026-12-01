"use client";

import { useState } from "react";
import { apiRequest } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { EmptyState, ProductHeading, WorkspaceFooter } from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";

type EntityReport = {
  id: string;
  reporterType: string;
  targetType: string;
  targetId: string;
  targetLabel: string;
  reason: string;
  evidenceUrl?: string;
  status: string;
  resolutionNotes?: string;
  createdAt: string;
};
type EntityReportPage = {
  data: EntityReport[];
  pagination: { total: number; limit: number; offset: number };
};

export function EntityReports() {
  const [status, setStatus] = useState("pending");
  const [offset, setOffset] = useState(0);
  const [selected, setSelected] = useState("");
  const [notes, setNotes] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error>();
  const [notice, setNotice] = useState("");
  const resource = useApiResource<EntityReportPage>(
    `/v1/admin/entity-reports?status=${encodeURIComponent(status)}&limit=20&offset=${offset}`,
  );
  const active = resource.data?.data.find((row) => row.id === selected);

  async function update(nextStatus: "in_review" | "resolved" | "dismissed") {
    if (!active) return;
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      await apiRequest(`/v1/admin/entity-reports/${encodeURIComponent(active.id)}`, {
        method: "PATCH",
        body: { status: nextStatus, notes: notes.trim() },
      });
      setNotice(`Report ${nextStatus.replaceAll("_", " ")}.`);
      setSelected("");
      setNotes("");
      resource.reload();
    } catch (cause) {
      setError(cause instanceof Error ? cause : new Error("Could not update the report."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <ProductHeading title="Account reports" description="System administration · Review fake account reports" gradient compact />
      <label className={e.field}>
        Report status
        <select value={status} onChange={(event) => { setStatus(event.target.value); setOffset(0); setSelected(""); }}>
          <option value="pending">Pending</option>
          <option value="in_review">In review</option>
          <option value="resolved">Resolved</option>
          <option value="dismissed">Dismissed</option>
        </select>
      </label>
      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error} retry={resource.reload} />
      <ApiFeedback error={error} />
      {notice && <p role="status">{notice}</p>}
      <div className={e.tableWrap}>
        <table className={e.table}>
          <thead><tr><th scope="col">Target</th><th scope="col">Reported by</th><th scope="col">Reason</th><th scope="col">Date</th></tr></thead>
          <tbody>
            {resource.data?.data.map((row) => (
              <tr key={row.id}>
                <td><button type="button" aria-pressed={selected === row.id} onClick={() => { setSelected(row.id); setNotes(row.resolutionNotes || ""); }}>{row.targetLabel} · {row.targetType}</button></td>
                <td>{row.reporterType}</td>
                <td>{row.reason}</td>
                <td>{new Date(row.createdAt).toLocaleString()}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {resource.data && resource.data.data.length === 0 && !resource.loading && (
        <EmptyState title="No account reports" description="Reports in this status will appear here." />
      )}
      {active && (
        <section className={e.section}>
          <h2>Report details</h2>
          <p>{active.reason}</p>
          {active.evidenceUrl && <p><a href={active.evidenceUrl} target="_blank" rel="noopener noreferrer">Open submitted evidence</a></p>}
          <label className={e.field}>
            Reviewer notes
            <textarea maxLength={2000} required={active.status !== "pending"} value={notes} onChange={(event) => setNotes(event.target.value)} />
          </label>
          <div className={e.actions}>
            {active.status === "pending" && <button type="button" disabled={busy} onClick={() => update("in_review")}>Start review</button>}
            {active.status !== "resolved" && active.status !== "dismissed" && <>
              <button type="button" disabled={busy || !notes.trim()} onClick={() => update("resolved")}>Resolve report</button>
              <button type="button" disabled={busy || !notes.trim()} onClick={() => update("dismissed")}>Dismiss report</button>
            </>}
          </div>
        </section>
      )}
      {resource.data?.pagination && (
        <div className={e.actions}>
          <button type="button" disabled={!offset} onClick={() => setOffset((value) => Math.max(0, value - 20))}>Previous</button>
          <span>{offset + 1}–{Math.min(offset + 20, resource.data.pagination.total)} of {resource.data.pagination.total}</span>
          <button type="button" disabled={offset + 20 >= resource.data.pagination.total} onClick={() => setOffset((value) => value + 20)}>Next</button>
        </div>
      )}
      <WorkspaceFooter />
    </>
  );
}
