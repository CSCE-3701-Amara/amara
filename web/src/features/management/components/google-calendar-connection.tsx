"use client";
import { useState } from "react";
import { apiRequest } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import e from "@/shared/ui/editor.module.css";
import { ApiFeedback } from "@/shared/ui/workspace";

type GoogleStatus = { configured: boolean; connected: boolean; email?: string };
export function GoogleCalendarConnection() {
  const status = useApiResource<GoogleStatus>("/v1/google-calendar/status");
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState("");
  if (status.loading) return <p>Checking calendar connection…</p>;
  if (status.error) return <ApiFeedback error={status.error} retry={status.reload} />;
  if (!status.data?.configured) return <p role="status">Google Calendar hasn’t been configured for this environment yet. An administrator needs to add the Google OAuth settings before interviews can be booked.</p>;
  return <section className={e.section} aria-label="Google Calendar connection">
    <h2>Calendar and Meet</h2>
    {actionError && <p role="alert" className={e.error}>{actionError}</p>}
    {status.data.connected ? <>
      <p>Connected as {status.data.email}.</p>
      <button disabled={busy} onClick={async () => { setBusy(true); setActionError(""); try { await apiRequest("/v1/google-calendar/connection", { method: "DELETE" }); await status.reload(); } catch (cause) { setActionError(cause instanceof Error ? cause.message : "Google Calendar could not be disconnected."); } finally { setBusy(false); } }}>{busy ? "Disconnecting…" : "Disconnect Google account"}</button>
    </> : <>
      <p>Connect a Google account to host interview meetings in Google Calendar and Meet.</p>
      <a className={e.primary} href="/v1/google-calendar/connect">Connect Google account</a>
    </>}
  </section>;
}
