"use client";

import { useState, type FormEvent } from "react";
import { apiRequest } from "@/shared/lib/api-client";
import styles from "./account-security.module.css";

export function ReportEntity({
  targetType,
  targetId,
  targetLabel,
}: {
  targetType: "candidate" | "company";
  targetId: string;
  targetLabel: string;
}) {
  const [reason, setReason] = useState("");
  const [evidenceUrl, setEvidenceUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/v1/entity-reports", {
        method: "POST",
        body: { targetType, targetId, reason: reason.trim(), evidenceUrl: evidenceUrl.trim() },
      });
      setReason("");
      setEvidenceUrl("");
      setNotice("Your report was sent to the AMARA review team.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not submit the report.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <details className={styles.report}>
      <summary>Report {targetLabel} as fake or misleading</summary>
      <form className={styles.form} onSubmit={submit}>
        <label>
          What should the review team check?
          <textarea required minLength={10} maxLength={4000} value={reason} onChange={(event) => setReason(event.target.value)} />
        </label>
        <label>
          Evidence link (optional)
          <input type="url" maxLength={2000} value={evidenceUrl} onChange={(event) => setEvidenceUrl(event.target.value)} />
        </label>
        <button type="submit" disabled={busy || reason.trim().length < 10}>
          {busy ? "Sending…" : "Submit report"}
        </button>
        {error && <p role="alert">{error}</p>}
        {notice && <p role="status">{notice}</p>}
      </form>
    </details>
  );
}
