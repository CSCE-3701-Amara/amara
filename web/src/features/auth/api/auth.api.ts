import { apiRequest, ApiError } from "@/shared/lib/api-client";
import type {
  AccountKind,
  CurrentSessionResponse,
  LoginRequest,
  LoginResponse,
  RegistrationRequest,
  RegistrationResponse,
} from "../types/auth.types";
import { sessionHome } from "../lib/session-home";
export { ApiError as AuthError } from "@/shared/lib/api-client";

export function createSession(input: LoginRequest, signal?: AbortSignal) {
  return apiRequest<LoginResponse>("/v1/auth/sessions", {
    method: "POST",
    body: input,
    signal,
  });
}
export function registerAccount(
  kind: AccountKind,
  input: RegistrationRequest,
  signal?: AbortSignal,
) {
  return apiRequest<RegistrationResponse>(
    kind === "company"
      ? "/v1/auth/company-registrations"
      : "/v1/auth/registrations",
    {
      method: "POST",
      body: kind === "company" ? input : { ...input, accountType: kind },
      signal,
    },
  );
}
export function verifyAccount(
  input: { email: string; code: string },
  signal?: AbortSignal,
) {
  return apiRequest<RegistrationResponse>("/v1/auth/verifications", {
    method: "POST",
    body: input,
    signal,
  });
}
export function requestPasswordReset(email: string, signal?: AbortSignal) {
  return apiRequest<{ message: string }>("/v1/auth/password-reset-requests", {
    method: "POST",
    body: { email },
    signal,
  });
}
export function completePasswordReset(
  input: { code: string; newPassword: string },
  signal?: AbortSignal,
) {
  return apiRequest<void>("/v1/auth/credential-verifications", {
    method: "POST",
    body: input,
    signal,
  });
}
export function deleteCurrentSession() {
  return apiRequest<void>("/v1/auth/sessions/current", { method: "DELETE" });
}
export function performAccountAction(action: "deactivate" | "delete") {
  return apiRequest<void>("/v1/auth/account-actions", {
    method: "POST",
    body: { action },
  });
}

export function getMFAStatus(signal?: AbortSignal) {
  return apiRequest<{ enabled: boolean }>("/v1/auth/mfa", { signal });
}

export function beginMFAEnrollment(signal?: AbortSignal) {
  return apiRequest<{ provisioningUri: string }>("/v1/auth/mfa/enrollments", {
    method: "POST",
    body: {},
    signal,
  });
}

export function confirmMFAEnrollment(code: string, signal?: AbortSignal) {
  return apiRequest<void>("/v1/auth/mfa/enrollments/confirm", {
    method: "POST",
    body: { code },
    signal,
  });
}

export function beginInterviewerMFAEnrollment(input: {
  email: string;
  password: string;
  emailCode?: string;
}) {
  return apiRequest<{
    provisioningUri: string;
    enrollmentToken: string;
  } | undefined>("/v1/auth/interviewer-mfa/enrollments", {
    method: "POST",
    body: input,
  });
}

export function confirmInterviewerMFAEnrollment(input: {
  enrollmentToken: string;
  code: string;
}) {
  return apiRequest<void>("/v1/auth/interviewer-mfa/enrollments/confirm", {
    method: "POST",
    body: input,
  });
}

/** A revoked cookie means guest; service failures must not masquerade as sign-out. */
export async function getCurrentSession(
  signal?: AbortSignal,
): Promise<CurrentSessionResponse | null> {
  let current: CurrentSessionResponse;
  try {
    current = await apiRequest<CurrentSessionResponse>(
      "/v1/auth/sessions/current",
      { signal },
    );
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) return null;
    throw error;
  }
  const expiry = Date.parse(current?.session?.expiresAt ?? "");
  if (
    !sessionHome(current?.user?.role) ||
    typeof current?.user?.id !== "string" ||
    !current.user.id ||
    !Number.isFinite(expiry)
  ) {
    throw new ApiError(
      "The session service returned an unexpected response. Please try again.",
      "invalid_response",
      200,
    );
  }
  return expiry > Date.now() ? current : null;
}
