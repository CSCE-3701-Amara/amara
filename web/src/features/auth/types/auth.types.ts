export type AccountKind = "candidate" | "company" | "interviewer";
export type AuthState =
  | "form"
  | "mfa"
  | "code-rejected"
  | "credentials-rejected"
  | "rate-limited"
  | "expired"
  | "verification-pending"
  | "review-pending"
  | "forgot-password"
  | "reset-requested"
  | "reset-password"
  | "reset-complete";
export interface LoginRequest {
  email: string;
  password: string;
  mfaCode?: string;
}
export interface LoginResponse {
  user: {
    id: string;
    email: string;
    role: "candidate" | "interviewer" | "company_representative" | "system_admin";
  };
  session: { expiresAt: string };
}
export interface CurrentSessionResponse {
  user: Pick<LoginResponse["user"], "id" | "role">;
  session: LoginResponse["session"];
}

export interface RegistrationRequest {
  email: string;
  password: string;
  firstName?: string;
  lastName?: string;
  companyName?: string;
  registrationNumber?: string;
  requesterName?: string;
  companySecret?: string;
}
export interface RegistrationResponse {
  id: string;
  accountType: "candidate" | "company" | "interviewer";
  email: string;
  status: "pending_verification" | "pending_review" | "active";
  createdAt: string;
}
