"use client";

import { useState } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";

export function EvaluationReportDownload({ applicationId }: { applicationId: string }) {
  const endpoint = `/v1/applications/${resourceId(applicationId)}/evaluation-report`;
  const notification = useApiResource<{ failedAt: string | null }>(
    `${endpoint}/notification`,
  );
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");

  async function download() {
    if (busy) return;
    setBusy(true);
    setMessage("");
    try {
      const response = await fetch(endpoint, {
        method: "POST",
        credentials: "include",
        cache: "no-store",
        headers: { Accept: "application/pdf, application/json" },
      });
      if (!response.ok) {
        const problem = await response.json().catch(() => null);
        const messages: Record<string, string> = {
          metrics_pending: "The submitted coding assessments must be scored before export.",
          integrity_review_required: "Complete the assessment integrity review before export.",
          report_generation_failed: "The report could not be generated. Try again.",
        };
        const code = problem?.error?.code;
        setMessage(
          typeof code === "string" && Object.hasOwn(messages, code)
            ? messages[code]
            : "The evaluation report is unavailable.",
        );
        notification.reload();
        return;
      }
      if (response.headers.get("content-type")?.split(";")[0] !== "application/pdf") {
        setMessage("The service did not return a PDF.");
        return;
      }
      const url = URL.createObjectURL(await response.blob());
      const link = document.createElement("a");
      link.href = url;
      link.download = "candidate-evaluation.pdf";
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      notification.reload();
    } catch {
      setMessage("The report could not be downloaded. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <button type="button" disabled={busy} onClick={() => void download()}>
        {busy ? "Preparing report…" : "Download evaluation PDF"}
      </button>
      {message ? (
        <p role="status">{message}</p>
      ) : notification.data?.failedAt ? (
        <p role="status">The previous evaluation report failed to generate. You can try again.</p>
      ) : null}
    </div>
  );
}
