"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { ApiError, apiRequest } from "@/shared/lib/api-client";
import styles from "@/shared/ui/editor.module.css";

export function ChangePassword() {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const formElement = event.currentTarget;
    const form = new FormData(formElement);
    const currentPassword = String(form.get("currentPassword") || "");
    const newPassword = String(form.get("newPassword") || "");
    const confirmation = String(form.get("confirmation") || "");
    setError("");
    setMessage("");
    if (newPassword !== confirmation) {
      setError("The new passwords do not match.");
      return;
    }

    setBusy(true);
    try {
      await apiRequest("/v1/auth/password", {
        method: "PUT",
        body: { currentPassword, newPassword },
      });
      formElement.reset();
      setMessage("Password changed. Your existing sessions have been signed out.");
    } catch (cause) {
      setError(
        cause instanceof ApiError
          ? cause.message
          : "The password could not be changed. Try again.",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={styles.section}>
      <h2>Change password</h2>
      <form onSubmit={submit} aria-busy={busy}>
        <div className={styles.grid}>
          <label className={styles.field}>
            Current password
            <input
              name="currentPassword"
              type="password"
              autoComplete="current-password"
              required
              maxLength={128}
            />
          </label>
          <label className={styles.field}>
            New password
            <input
              name="newPassword"
              type="password"
              autoComplete="new-password"
              required
              minLength={8}
              maxLength={128}
            />
          </label>
          <label className={styles.field}>
            Confirm new password
            <input
              name="confirmation"
              type="password"
              autoComplete="new-password"
              required
              minLength={8}
              maxLength={128}
            />
          </label>
        </div>
        <div className={styles.actions}>
          <button className={styles.primary} type="submit" disabled={busy}>
            {busy ? "Saving…" : "Change password"}
          </button>
        </div>
      </form>
      {error && <p role="alert">{error}</p>}
      {message && (
        <p role="status">
          {message} <Link href="/login">Sign in again</Link>
        </p>
      )}
    </section>
  );
}
