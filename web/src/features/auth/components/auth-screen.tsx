"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import {
  AuthError,
  completePasswordReset,
  createSession,
  registerAccount,
  requestPasswordReset,
  verifyAccount,
} from "../api/auth.api";
import { sessionHome } from "../lib/session-home";
import type { AccountKind, AuthState } from "../types/auth.types";
import { apiRequest } from "@/shared/lib/api-client";
import { oauthProviders, oauthStartPath, type OAuthProvider, type OAuthProviderStatus } from "../lib/oauth";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { AuthShell } from "./auth-shell";
import { FormField } from "./form-field";
import { InterviewerMFASetup } from "./interviewer-mfa-setup";
import styles from "./auth.module.css";

const states: Record<
  Exclude<AuthState, "form">,
  { title: string; description: string }
> = {
  mfa: {
    title: "Verify your sign-in",
    description: "Enter the multi-factor code for your account.",
  },
  "code-rejected": {
    title: "Try your code again",
    description:
      "That code couldn’t be verified. Check the code and try again.",
  },
  "credentials-rejected": {
    title: "Check your sign-in details",
    description: "The email or password didn’t match. Try again.",
  },
  "rate-limited": {
    title: "Too many sign-in attempts",
    description: "Wait before trying to sign in again.",
  },
  expired: {
    title: "Sign in again",
    description: "Your session ended. Sign in to continue.",
  },
  "verification-pending": {
    title: "Verification pending",
    description:
      "Your registration was received. Your account is awaiting verification.",
  },
  "review-pending": {
    title: "Registration under review",
    description:
      "Your company registration was received. Sign-in is available after approval.",
  },
  "forgot-password": {
    title: "Reset your password",
    description: "Enter the email address associated with your account.",
  },
  "reset-requested": {
    title: "Check your email",
    description:
      "If an account exists for that email, password reset instructions will be sent.",
  },
  "reset-password": {
    title: "Choose a new password",
    description: "Enter the one-time code from your password reset email.",
  },
  "reset-complete": {
    title: "Password updated",
    description: "Your password has been changed. Sign in with your new password.",
  },
};

/** Reads only allowlisted URL state; passwords stay in memory throughout MFA. */
export function AuthRoute({
  registration = false,
  initialState: requestedInitialState,
}: {
  registration?: boolean;
  initialState?: AuthState;
}) {
  const params = useSearchParams();
  const kind =
    params.get("account") === "company"
      ? "company"
      : params.get("account") === "interviewer"
        ? "interviewer"
        : "candidate";
  const requestedState = requestedInitialState || params.get("state") || "form";
  const initialState: AuthState = Object.hasOwn(states, requestedState)
    ? (requestedState as AuthState)
    : "form";
  return (
    <AuthScreen
      key={`${initialState}:${registration}`}
      kind={kind}
      registration={registration}
      initialState={initialState}
      oauthOutcome={params.get("oauth")}
    />
  );
}

function AuthScreen({
  kind,
  registration,
  initialState,
  oauthOutcome,
}: {
  kind: AccountKind;
  registration: boolean;
  initialState: AuthState;
  oauthOutcome: string | null;
}) {
  const stateTitleId = useId();
  const company = kind === "company";
  const interviewer = kind === "interviewer";
  const [state, setState] = useState<AuthState>(initialState);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [verificationCode, setVerificationCode] = useState("");
  const [resetCode, setResetCode] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [verified, setVerified] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [retryAt, setRetryAt] = useState(0);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const previousState = useRef(initialState);
  const requestRef = useRef<AbortController | null>(null);
  const inFlight = useRef(false);
  const screenRef = useRef<HTMLElement>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const router = useRouter();
  const providerStatus = useApiResource<OAuthProviderStatus>(
    !registration && !company && !interviewer ? "/v1/auth/oauth/providers" : null,
  );
  const [oauthCode, setOAuthCode] = useState("");
  const [oauthError, setOAuthError] = useState("");
  const [oauthBusy, setOAuthBusy] = useState(false);
  const oauthMessage =
    oauthOutcome === "unlinked"
      ? "Sign in with your password, then connect this provider in your candidate profile."
      : oauthOutcome === "expired"
        ? "Provider sign-in expired. Start again with your provider."
        : oauthOutcome === "failed"
          ? "Provider sign-in could not be completed. Try again."
          : "";
  const [emailMfa, setEmailMfa] = useState(false);
  const isMfa = state === "mfa" || state === "code-rejected";
  const awaitingVerification =
    registration && state === "verification-pending" && !company;
  const accountQuery = company
    ? "?account=company"
    : interviewer
      ? "?account=interviewer"
      : "";
  const loginHref = `/login${accountQuery}`;
  const registerHref = `/register${accountQuery}`;

  useEffect(() => {
    return () => {
      requestRef.current?.abort();
      inFlight.current = false;
    };
  }, [kind]);

  useEffect(() => {
    if (previousState.current === state) return;
    previousState.current = state;
    screenRef.current
      ?.querySelector<HTMLElement>(
        state === "form"
          ? '[name="email"]'
          : isMfa
            ? '[name="mfaCode"]'
            : "[data-state-title]",
      )
      ?.focus();
  }, [state, isMfa]);

  useEffect(() => {
    if (verified)
      screenRef.current
        ?.querySelector<HTMLElement>("[data-state-title]")
        ?.focus();
  }, [verified]);

  function backToForm() {
    setState("form");
    setError("");
    setFieldErrors({});
    setCode("");
    setResetCode("");
    setNewPassword("");
  }

  async function submitVerification(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    setError("");
    const verificationEmail = email.trim().toLowerCase();
    const code = verificationCode.trim();
    const emailInput = event.currentTarget.elements.namedItem("verificationEmail");
    if (!verificationEmail || (emailInput instanceof HTMLInputElement && emailInput.validity.typeMismatch)) {
      setFieldErrors({ verificationEmail: "Enter the email address you registered with." });
      if (emailInput instanceof HTMLInputElement) emailInput.focus();
      return;
    }
    const codeInput = event.currentTarget.elements.namedItem("verificationCode");
    if (!/^[0-9a-f]{64}$/i.test(code)) {
      setFieldErrors({
        verificationCode: code
          ? "Enter the full 64-character code from your verification email."
          : "Paste the code from your AMARA verification email.",
      });
      if (codeInput instanceof HTMLInputElement) codeInput.focus();
      return;
    }
    setFieldErrors({});
    const request = new AbortController();
    requestRef.current = request;
    inFlight.current = true;
    setBusy(true);
    try {
      const result = await verifyAccount(
        { email: verificationEmail, code },
        request.signal,
      );
      if (request.signal.aborted) return;
      if (result.status !== "active")
        throw new Error("Unexpected verification response");
      setVerificationCode("");
      setVerified(true);
    } catch (cause) {
      if (request.signal.aborted) return;
      if (cause instanceof AuthError) {
        if (cause.code === "invalid_verification_code") {
          setFieldErrors({ verificationCode: cause.message });
          screenRef.current
            ?.querySelector<HTMLElement>('[name="verificationCode"]')
            ?.focus();
        } else setError(cause.message);
      } else setError("We couldn’t verify this account. Please try again.");
    } finally {
      if (requestRef.current === request) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }

  async function submitPasswordResetRequest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    setError("");
    const resetEmail = email.trim().toLowerCase();
    const emailInput = event.currentTarget.elements.namedItem("resetEmail");
    if (
      !resetEmail ||
      (emailInput instanceof HTMLInputElement && emailInput.validity.typeMismatch)
    ) {
      setFieldErrors({ resetEmail: "Enter a valid email address." });
      if (emailInput instanceof HTMLInputElement) emailInput.focus();
      return;
    }
    setFieldErrors({});
    const request = new AbortController();
    requestRef.current = request;
    inFlight.current = true;
    setBusy(true);
    try {
      await requestPasswordReset(resetEmail, request.signal);
      if (!request.signal.aborted) setState("reset-requested");
    } catch (cause) {
      if (request.signal.aborted) return;
      setError(
        cause instanceof Error
          ? cause.message
          : "We couldn’t request a password reset. Please try again.",
      );
    } finally {
      if (requestRef.current === request) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }

  async function submitPasswordReset(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    setError("");
    const trimmedCode = resetCode.trim();
    const nextPassword = newPassword;
    const errors: Record<string, string> = {};
    if (!/^[0-9a-f]{64}$/i.test(trimmedCode))
      errors.resetCode = trimmedCode
        ? "Enter the full 64-character code from your password reset email."
        : "Paste the code from your password reset email.";
    if (nextPassword.length < 8 || nextPassword.length > 128)
      errors.newPassword = "Use a password between 8 and 128 characters.";
    if (Object.keys(errors).length) {
      setFieldErrors(errors);
      screenRef.current
        ?.querySelector<HTMLElement>(`[name="${Object.keys(errors)[0]}"]`)
        ?.focus();
      return;
    }
    setFieldErrors({});
    const request = new AbortController();
    requestRef.current = request;
    inFlight.current = true;
    setBusy(true);
    try {
      await completePasswordReset(
        { code: trimmedCode, newPassword: nextPassword },
        request.signal,
      );
      if (request.signal.aborted) return;
      setResetCode("");
      setNewPassword("");
      setState("reset-complete");
    } catch (cause) {
      if (request.signal.aborted) return;
      if (cause instanceof AuthError && cause.code === "invalid_credential_code") {
        setFieldErrors({ resetCode: cause.message });
        screenRef.current?.querySelector<HTMLElement>('[name="resetCode"]')?.focus();
      } else if (cause instanceof AuthError && cause.code === "invalid_password") {
        setFieldErrors({ newPassword: cause.message });
        screenRef.current
          ?.querySelector<HTMLElement>('[name="newPassword"]')
          ?.focus();
      } else {
        setError(
          cause instanceof Error
            ? cause.message
            : "We couldn’t update your password. Please try again.",
        );
      }
    } finally {
      if (requestRef.current === request) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    setError("");
    setFieldErrors({});
    if (Date.now() < retryAt) {
      setState("rate-limited");
      return;
    }
    if (!email.trim() || !password.trim()) {
      const id = !email.trim() ? "email" : "password";
      setFieldErrors({ [id]: `Enter your ${id} to continue.` });
      screenRef.current?.querySelector<HTMLElement>(`[name="${id}"]`)?.focus();
      if (isMfa) setState("form");
      return;
    }
    const data = new FormData(event.currentTarget);
    const request = new AbortController();
    requestRef.current = request;
    inFlight.current = true;
    setBusy(true);
    try {
      if (registration) {
        const name = company
          ? {
              companyName: String(data.get("companyName") || "").trim(),
              registrationNumber: String(
                data.get("registrationNumber") || "",
              ).trim(),
            }
          : {
              firstName: String(data.get("firstName") || "").trim(),
              lastName: String(data.get("lastName") || "").trim(),
              ...(interviewer
                ? { companySecret: String(data.get("companySecret") || "").trim() }
                : {}),
            };
        if (Object.values(name).some((value) => !value)) {
          const errors = Object.fromEntries(
            Object.entries(name)
              .filter(([, value]) => !value)
              .map(([key]) => [
                key,
                "Enter a value; spaces alone aren’t accepted.",
              ]),
          );
          setFieldErrors(errors);
          screenRef.current
            ?.querySelector<HTMLElement>(`[name="${Object.keys(errors)[0]}"]`)
            ?.focus();
          return;
        }
        const result = await registerAccount(
          kind,
          {
            email: email.trim(),
            password,
            ...name,
            ...(company && String(data.get("requesterName") || "").trim()
              ? { requesterName: String(data.get("requesterName") || "").trim() }
              : {}),
          },
          request.signal,
        );
        if (request.signal.aborted) return;
        setPassword("");
        if (company && result.status === "active") {
          router.push(loginHref);
          return;
        }
        setState(company ? "review-pending" : "verification-pending");
      } else {
        const result = await createSession(
          {
            email: email.trim(),
            password,
            ...(isMfa ? { mfaCode: code.trim() } : {}),
          },
          request.signal,
        );
        if (request.signal.aborted) return;
        const destination = sessionHome(result.user?.role);
        if (!destination || !Number.isFinite(Date.parse(result.session?.expiresAt)))
          throw new Error("Unexpected session response");
        setPassword("");
        router.replace(destination);
        router.refresh();
      }
    } catch (cause) {
      if (request.signal.aborted) return;
      if (cause instanceof AuthError) {
        if (
          cause.code === "mfa_required" ||
          cause.code === "email_mfa_required"
        ) {
          setEmailMfa(cause.code === "email_mfa_required");
          setState("mfa");
        } else if (cause.code === "invalid_mfa_code") {
          setCode("");
          setState("code-rejected");
          screenRef.current
            ?.querySelector<HTMLElement>('[name="mfaCode"]')
            ?.focus();
        } else if (cause.code === "invalid_credentials")
          setState("credentials-rejected");
        else if (cause.status === 429) {
          const seconds = Number(cause.retryAfter);
          setRetryAt(
            Number.isFinite(seconds) && seconds > 0
              ? Date.now() + seconds * 1000
              : Date.parse(cause.retryAfter || "") || Date.now() + 60000,
          );
          setState("rate-limited");
        } else setError(cause.message);
      } else
        setError(
          "We couldn’t reach amara. Check your connection and try again.",
        );
    } finally {
      if (requestRef.current === request) {
        inFlight.current = false;
        setBusy(false);
      }
    }
  }

  async function submitOAuthCode(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setOAuthBusy(true);
    setOAuthError("");
    try {
      await apiRequest("/v1/auth/oauth/mfa/verify", {
        method: "POST",
        body: { code: oauthCode },
      });
      window.location.replace("/candidate/dashboard");
    } catch (cause) {
      setOAuthError(cause instanceof Error ? cause.message : "Provider sign-in could not be verified. Start again with your provider.");
      setOAuthBusy(false);
    }
  }

  if (!registration && !company && !interviewer && oauthOutcome === "mfa") {
    return (
      <AuthShell company={false} registration={false}>
        <section className={styles.stateCard} aria-labelledby={stateTitleId}>
          <h1 id={stateTitleId}>Verify your provider sign-in</h1>
          <p>Enter the current code from your authenticator app.</p>
          <form className={styles.card} onSubmit={submitOAuthCode}>
            <FormField
              label="Authenticator code"
              name="oauthMfaCode"
              autoComplete="one-time-code"
              inputMode="numeric"
              pattern="[0-9]{6}"
              maxLength={6}
              required
              value={oauthCode}
              onChange={(event) => setOAuthCode(event.target.value)}
              error={oauthError}
            />
            <button
              className={styles.primary}
              type="submit"
              disabled={oauthBusy || oauthCode.length !== 6 || Boolean(oauthError)}
            >
              {oauthBusy ? "Verifying…" : "Verify sign-in"}
            </button>
          </form>
          <Link className={styles.loginLink} href="/login">Back to sign-in</Link>
        </section>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      contentRef={screenRef}
      company={company}
      registration={registration && state === "form"}
    >
      {state === "form" ? (
        <>
          <header className={styles.heading} key={kind}>
            <h1 className={registration ? styles.registrationTitle : undefined}>
              {registration
                ? `Create ${interviewer ? "an" : "a"} ${company ? "company" : interviewer ? "interviewer" : "candidate"} account`
                : company
                  ? "Log in to your company"
                  : interviewer
                    ? "Log in as an interviewer"
                    : "Log in to your account"}
            </h1>
            <p>
              {registration
                ? company
                  ? "Set up your company workspace to post roles and assess talent."
                  : interviewer
                    ? "Join your company’s hiring team and complete secure sign-in setup."
                    : "Create an account to discover roles and show what you can do."
                : company
                  ? "Access your hiring workspace, postings, and assessments."
                  : interviewer
                    ? "Sign in to your company’s assigned interview and assessment work."
                    : "Pick up where you left off with jobs, applications, and assessments."}
            </p>
          </header>
          <form
            ref={formRef}
            onSubmit={submit}
            className={styles.card}
            aria-busy={busy}
          >
            <nav
              className={styles.selector}
              aria-label="Account type"
              data-account={kind}
            >
              <Link
                href={`${registration ? "/register" : "/login"}?account=company`}
                aria-disabled={busy || undefined}
                onClick={(event) => {
                  if (inFlight.current) event.preventDefault();
                }}
                aria-current={company ? "page" : undefined}
              >
                <span
                  className={`${styles.optionIcon} ${styles.hiringIcon}`}
                  aria-hidden="true"
                />
                Hiring team
              </Link>
              <Link
                href={`${registration ? "/register" : "/login"}?account=interviewer`}
                aria-disabled={busy || undefined}
                onClick={(event) => {
                  if (inFlight.current) event.preventDefault();
                }}
                aria-current={interviewer ? "page" : undefined}
              >
                Interviewer
              </Link>
              <Link
                href={registration ? "/register" : "/login"}
                aria-disabled={busy || undefined}
                onClick={(event) => {
                  if (inFlight.current) event.preventDefault();
                }}
                aria-current={!company && !interviewer ? "page" : undefined}
              >
                <span
                  className={`${styles.optionIcon} ${styles.candidateIcon}`}
                  aria-hidden="true"
                />
                Candidate
              </Link>
            </nav>
            <p className={styles.requiredNote}>
              {company && registration
                ? "All fields except requester name are required."
                : "All fields are required."}
            </p>
            <div
              className={registration && company ? styles.row : styles.fields}
            >
              <FormField
                id="email"
                error={fieldErrors.email}
                name="email"
                label="Email"
                type="email"
                autoComplete="email"
                required
                placeholder={
                  company && registration
                    ? "you@company.com"
                    : "you@example.com"
                }
                icon="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
              <FormField
                id="password"
                error={fieldErrors.password}
                name="password"
                label="Password"
                type="password"
                autoComplete={
                  registration ? "new-password" : "current-password"
                }
                required
                minLength={registration ? 8 : undefined}
                maxLength={registration ? 128 : undefined}
                hint={registration ? "Use 8–128 characters." : undefined}
                placeholder={
                  registration ? "Create password" : "Enter password"
                }
                icon="lock"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            {registration && (
              <div className={styles.row} key={kind}>
                {company ? (
                  <>
                    <FormField
                      id="companyName"
                      error={fieldErrors.companyName}
                      name="companyName"
                      label="Company name"
                      required
                      maxLength={200}
                      autoComplete="organization"
                      placeholder="Enter company name"
                    />
                    <FormField
                      id="registrationNumber"
                      error={fieldErrors.registrationNumber}
                      name="registrationNumber"
                      label="Tax registration number"
                      required
                      maxLength={100}
                      placeholder="Enter tax number"
                    />
                    <FormField
                      id="requesterName"
                      name="requesterName"
                      label="Requester name (optional)"
                      maxLength={200}
                      autoComplete="name"
                      placeholder="Name of the person submitting"
                    />
                  </>
                ) : (
                  <>
                    <FormField
                      id="firstName"
                      error={fieldErrors.firstName}
                      name="firstName"
                      label="First name"
                      required
                      maxLength={100}
                      autoComplete="given-name"
                      placeholder="First name"
                    />
                    <FormField
                      id="lastName"
                      error={fieldErrors.lastName}
                      name="lastName"
                      label="Last name"
                      required
                      maxLength={100}
                      autoComplete="family-name"
                      placeholder="Last name"
                    />
                    {interviewer && (
                      <FormField
                        id="companySecret"
                        error={fieldErrors.companySecret}
                        name="companySecret"
                        label="Company invitation code"
                        required
                        maxLength={255}
                        autoComplete="off"
                        placeholder="Code provided by your company"
                      />
                    )}
                  </>
                )}
              </div>
            )}
            {error && (
              <p role="alert" className={styles.error}>
                {error}
              </p>
            )}
            <div className={styles.actions}>
              <button className={styles.primary} disabled={busy} type="submit">
                {busy
                  ? "Please wait…"
                  : registration
                    ? "Create account"
                    : "Log in to amara"}
              </button>
              {!registration && (
                <Link
                  className={styles.secondary}
                  href={registerHref}
                  aria-disabled={busy || undefined}
                  onClick={(event) => {
                    if (inFlight.current) event.preventDefault();
                  }}
                >
                  Create an account
                </Link>
              )}
            </div>
          </form>
          {registration ? (
            <Link
              className={styles.loginLink}
              href={loginHref}
              aria-disabled={busy || undefined}
              onClick={(event) => {
                if (inFlight.current) event.preventDefault();
              }}
            >
              Already have an account? Log in
            </Link>
          ) : (
            <button
              disabled={busy}
              className={styles.mfaLink}
              onClick={() => {
                if (formRef.current?.reportValidity()) {
                  setError("");
                  setState("mfa");
                }
              }}
            >
              Enter an MFA code
            </button>
          )}
          {!registration && !isMfa && (
            <button
              disabled={busy}
              className={styles.mfaLink}
              onClick={() => {
                setPassword("");
                setFieldErrors({});
                setError("");
                setState("forgot-password");
              }}
            >
              Forgot password?
            </button>
          )}
          {!registration && !company && !interviewer && (
            <section className={styles.oauthProviders} aria-label="Other sign-in providers">
              <h2>Other sign-in options</h2>
              {oauthMessage && <p role="alert">{oauthMessage}</p>}
              <div>
                {Object.entries(oauthProviders).map(([key, label]) => {
                  const provider = key as OAuthProvider;
                  const status = providerStatus.data?.providers.find(
                    (item) => item.provider === provider,
                  );
                  return (
                    <button
                      key={provider}
                      type="button"
                      disabled={!status?.available || oauthBusy}
                      title={status?.message}
                      onClick={() => window.location.assign(oauthStartPath(provider))}
                    >
                      {label} {!status?.available && <span>Unavailable</span>}
                    </button>
                  );
                })}
              </div>
            </section>
          )}
          {!registration && interviewer && isMfa && !emailMfa && (
            <InterviewerMFASetup email={email} password={password} />
          )}
        </>
      ) : (
        <section
          className={styles.stateCard}
          aria-labelledby={stateTitleId}
          aria-live="polite"
        >
          <h1 id={stateTitleId} data-state-title tabIndex={-1}>
            {verified ? "Account verified" : states[state].title}
          </h1>
          <p>
            {verified
              ? "Your account is active. Sign in to continue."
              : awaitingVerification
                ? "Enter the code sent to your email to activate your account."
                : states[state].description}
          </p>
          {state === "forgot-password" ? (
            <form onSubmit={submitPasswordResetRequest} noValidate aria-busy={busy}>
              <FormField
                id="resetEmail"
                name="resetEmail"
                label="Email"
                error={fieldErrors.resetEmail}
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(event) => setEmail(event.target.value)}
              />
              {error && (
                <p role="alert" className={styles.error}>
                  {error}
                </p>
              )}
              <button className={styles.stateAction} type="submit" disabled={busy}>
                {busy ? "Sending…" : "Send reset instructions"}
              </button>
              <button
                className={styles.stateBack}
                type="button"
                disabled={busy}
                onClick={backToForm}
              >
                Back to sign-in
              </button>
            </form>
          ) : state === "reset-requested" || state === "reset-password" ? (
            <form onSubmit={submitPasswordReset} noValidate aria-busy={busy}>
              <FormField
                id="resetCode"
                name="resetCode"
                label="Password reset code"
                hint="Enter the 64-character code from your email."
                error={fieldErrors.resetCode}
                autoComplete="one-time-code"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                inputMode="text"
                required
                value={resetCode}
                onChange={(event) => setResetCode(event.target.value)}
              />
              <FormField
                id="newPassword"
                name="newPassword"
                label="New password"
                type="password"
                autoComplete="new-password"
                error={fieldErrors.newPassword}
                hint="Use 8–128 characters."
                minLength={8}
                maxLength={128}
                required
                value={newPassword}
                onChange={(event) => setNewPassword(event.target.value)}
              />
              {error && (
                <p role="alert" className={styles.error}>
                  {error}
                </p>
              )}
              <button className={styles.stateAction} type="submit" disabled={busy}>
                {busy ? "Updating…" : "Update password"}
              </button>
              <Link className={styles.stateBack} href={loginHref} onClick={backToForm}>
                Back to sign-in
              </Link>
            </form>
          ) : isMfa ? (
            <form onSubmit={submit} aria-busy={busy}>
              <FormField
                id="mfaCode"
                hint={
                  emailMfa
                    ? "Enter the six-digit code sent to your email. It expires after 10 minutes."
                    : "Enter the six-digit code from your authenticator."
                }
                error={
                  state === "code-rejected"
                    ? "That code couldn’t be verified. Try a new code."
                    : undefined
                }
                name="mfaCode"
                label="Multi-factor code"
                autoComplete="one-time-code"
                inputMode="numeric"
                pattern="[0-9]{6}"
                maxLength={6}
                minLength={6}
                required
                placeholder="Enter code"
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
              {error && (
                <p role="alert" className={styles.error}>
                  {error}
                </p>
              )}
              <button
                className={styles.stateAction}
                type="submit"
                disabled={busy}
              >
                {busy ? "Verifying…" : "Verify and sign in"}
              </button>
              <button
                disabled={busy}
                className={styles.stateBack}
                type="button"
                onClick={backToForm}
              >
                Back to sign-in
              </button>
            </form>
          ) : awaitingVerification && !verified ? (
            <form onSubmit={submitVerification} noValidate aria-busy={busy}>
              <FormField
                id="verificationEmail"
                name="verificationEmail"
                label="Email"
                error={fieldErrors.verificationEmail}
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(event) => setEmail(event.target.value)}
              />
              <FormField
                id="verificationCode"
                name="verificationCode"
                label="Verification code"
                hint="Enter the 64-character code from your verification email. It expires after 15 minutes."
                error={fieldErrors.verificationCode}
                autoComplete="one-time-code"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                inputMode="text"
                placeholder="Paste the code from your email"
                required
                value={verificationCode}
                onChange={(event) => setVerificationCode(event.target.value)}
              />
              {error && (
                <p role="alert" className={styles.error}>
                  {error}
                </p>
              )}
              <button
                className={styles.stateAction}
                type="submit"
                disabled={busy}
              >
                {busy ? "Verifying…" : "Verify account"}
              </button>
              <Link className={styles.stateBack} href={loginHref} onClick={backToForm}>
                Back to sign-in
              </Link>
            </form>
          ) : (
            <button
              className={styles.stateAction}
              onClick={() => {
                backToForm();
                if (registration || state === "reset-complete")
                  router.push(loginHref);
              }}
            >
              {verified || state === "reset-complete"
                ? "Continue to sign-in"
                : state === "review-pending"
                  ? "Back to company sign-in"
                  : "Back to sign-in"}
            </button>
          )}
        </section>
      )}
    </AuthShell>
  );
}
