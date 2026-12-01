"use client";

import { useState, type FormEvent } from "react";
import {
  beginInterviewerMFAEnrollment,
  confirmInterviewerMFAEnrollment,
} from "../api/auth.api";
import styles from "./account-security.module.css";

export function InterviewerMFASetup({
  email,
  password,
}: {
  email: string;
  password: string;
}) {
  const [step, setStep] = useState<"idle" | "email-code" | "authenticator" | "complete">("idle");
  const [emailCode, setEmailCode] = useState("");
  const [code, setCode] = useState("");
  const [enrollmentToken, setEnrollmentToken] = useState("");
  const [provisioningUri, setProvisioningUri] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function requestEmailCode() {
    setBusy(true);
    setError("");
    try {
      await beginInterviewerMFAEnrollment({ email: email.trim(), password });
      setStep("email-code");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not send the verification code.");
    } finally {
      setBusy(false);
    }
  }

  async function verifyEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const result = await beginInterviewerMFAEnrollment({
        email: email.trim(),
        password,
        emailCode: emailCode.trim(),
      });
      if (!result?.enrollmentToken || !result.provisioningUri)
        throw new Error("The enrollment response was incomplete. Request a new code and try again.");
      setEnrollmentToken(result.enrollmentToken);
      setProvisioningUri(result.provisioningUri);
      setStep("authenticator");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "The email code couldn’t be verified.");
    } finally {
      setBusy(false);
    }
  }

  async function verifyAuthenticator(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await confirmInterviewerMFAEnrollment({
        enrollmentToken,
        code: code.trim(),
      });
      setStep("complete");
      setCode("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "The authenticator code couldn’t be verified.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={styles.panel} aria-labelledby="interviewer-mfa-title">
      <h2 id="interviewer-mfa-title">First sign-in? Set up an authenticator</h2>
      <p>
        Interviewer accounts use an authenticator code at every sign-in. Verify
        your company email first, then add AMARA to an authenticator app.
      </p>
      {step === "idle" && (
        <button type="button" disabled={busy || !email.trim() || !password} onClick={requestEmailCode}>
          {busy ? "Sending…" : "Send email verification code"}
        </button>
      )}
      {step === "email-code" && (
        <form className={styles.form} onSubmit={verifyEmail}>
          <label>
            Six-digit email code
            <input
              autoComplete="one-time-code"
              inputMode="numeric"
              maxLength={6}
              minLength={6}
              pattern="[0-9]{6}"
              required
              value={emailCode}
              onChange={(event) => setEmailCode(event.target.value)}
            />
          </label>
          <button type="submit" disabled={busy || emailCode.length !== 6}>
            {busy ? "Verifying…" : "Verify email"}
          </button>
        </form>
      )}
      {step === "authenticator" && (
        <form className={styles.form} onSubmit={verifyAuthenticator}>
          <p>Add this account to your authenticator app, then enter its current code.</p>
          <code className={styles.uri}>{provisioningUri}</code>
          <label>
            Authenticator code
            <input
              autoComplete="one-time-code"
              inputMode="numeric"
              maxLength={6}
              minLength={6}
              pattern="[0-9]{6}"
              required
              value={code}
              onChange={(event) => setCode(event.target.value)}
            />
          </label>
          <button type="submit" disabled={busy || code.length !== 6}>
            {busy ? "Verifying…" : "Enable authenticator"}
          </button>
        </form>
      )}
      {step === "complete" && (
        <p role="status">Authenticator enabled. Enter its current code above to finish signing in.</p>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
