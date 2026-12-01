"use client";

import { useState, type FormEvent } from "react";
import { ApiError } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  beginMFAEnrollment,
  confirmMFAEnrollment,
} from "../api/auth.api";
import styles from "./account-security.module.css";

export function AccountMFA() {
  const status = useApiResource<{ enabled: boolean }>("/v1/auth/mfa");
  const [provisioningUri, setProvisioningUri] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function start() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await beginMFAEnrollment();
      setProvisioningUri(result.provisioningUri);
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === "mfa_already_enabled") {
        setNotice("An authenticator is already enabled for this account.");
        status.reload();
      } else {
        setError(cause instanceof Error ? cause.message : "Could not start authenticator setup.");
      }
    } finally {
      setBusy(false);
    }
  }

  async function confirm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await confirmMFAEnrollment(code.trim());
      setProvisioningUri("");
      setCode("");
      setNotice("Authenticator enabled. Use its current code at your next sign-in.");
      status.reload();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not confirm this code.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={styles.panel} aria-labelledby="account-mfa-title">
      <h2 id="account-mfa-title">Sign-in security</h2>
      <p>
        Add an authenticator app to protect this account with a time-based code.
        Company sign-in can continue using an email code until an authenticator is enabled.
      </p>
      {status.error && <p role="alert">Authenticator status couldn’t be loaded.</p>}
      {status.data?.enabled ? (
        <p role="status">An authenticator is enabled for this account.</p>
      ) : (
        <button type="button" disabled={busy || status.loading} onClick={start}>
          {busy ? "Starting…" : "Set up an authenticator"}
        </button>
      )}
      {provisioningUri && (
        <form className={styles.form} onSubmit={confirm}>
          <p>
            Add the AMARA account in your authenticator app using this setup link,
            then enter the six-digit code it displays.
          </p>
          <code className={styles.uri}>{provisioningUri}</code>
          <label>
            Authenticator code
            <input
              autoComplete="one-time-code"
              inputMode="numeric"
              maxLength={6}
              minLength={6}
              name="mfaEnrollmentCode"
              pattern="[0-9]{6}"
              required
              value={code}
              onChange={(event) => setCode(event.target.value)}
            />
          </label>
          <button type="submit" disabled={busy || code.length !== 6}>
            {busy ? "Verifying…" : "Confirm authenticator"}
          </button>
        </form>
      )}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
    </section>
  );
}
