/** Candidate offer and assessment API projections. */
export interface Offer {
  id: string;
  applicationId: string;
  jobTitle: string;
  candidateLabel: string;
  compensationSummary: string;
  proposedStartDate: string;
  responseDeadline: string;
  message?: string | null;
  status: "pending" | "accepted" | "declined" | "expired" | "withdrawn";
  createdAt: string;
  response?: "accepted" | "declined" | null;
  respondedAt?: string | null;
  withdrawnAt?: string | null;
  updatedAt?: string | null;
  deadlineHistory?: { oldDeadline: string; newDeadline: string; actorId: string; changedAt: string; reason: string }[];
}
export interface OfferPage {
  data: Offer[];
  pagination: { limit: number; offset: number; total: number };
  context?: {
    candidateLabel: string;
    jobTitle: string;
    applicationStatus: string;
    identityRevealed: boolean;
  };
}
export interface CandidateQuestion {
  id: string;
  prompt: string;
  responseFormat:
    "multiple_choice" | "short_text" | "long_text" | "code" | "video";
  options?: string[] | null;
  position: number;
  maxResponseLength?: number;
  sampleInput?: string;
  sampleOutput?: string;
}
export interface AssessmentAttempt {
  savedResponses?: Record<string, CandidateSubmission["response"]>;
  id: string;
  instanceId: string;
  stageExecutionId: string;
  status: string;
  deadline: string;
  startedAt?: string | null;
  submittedAt?: string | null;
  autoSubmitted: boolean;
  questions: CandidateQuestion[];
}
export interface AssessmentInstance {
  id: string;
  attemptId?: string | null;
  applicationId: string;
  stageId: string;
  jobTitle?: string | null;
  stageName?: string | null;
  anonymousIdentifier?: string | null;
  status: string;
  startedAt?: string | null;
  deadline?: string | null;
  extensionHistory?: { oldDeadline: string; requestedDeadline?: string | null; additionalActiveSeconds?: number; newDeadline: string; actorId: string; changedAt: string; reason: string }[];
}
export interface AssessmentInstancePage {
  data: AssessmentInstance[];
  pagination: { limit: number; offset: number; total: number };
}
export interface AssessmentDeadlineExtensionResult {
  attemptId: string;
  applicationId: string;
  stageId: string;
  status: "in_progress";
  startedAt: string;
  deadline: string;
  extensionHistory: NonNullable<AssessmentInstance["extensionHistory"]>;
}
export interface Interview {
  id: string;
  stageExecutionId: string;
  applicationId?: string;
  anonymousIdentifier?: string;
  jobTitle?: string;
  stageName?: string;
  calendarReady?: boolean;
  bookingStatus?: "pending" | "choose_another_slot" | "cancelled" | null;
  scheduledStartAt: string;
  scheduledEndAt: string;
  status: string;
  rescheduleCount: number;
  joinUrl?: string | null;
  provider?: string | null;
}
export interface TimeSlot {
  startAt: string;
  endAt: string;
}
export interface CandidateSubmission {
  id: string;
  attemptId: string;
  questionId: string;
  response?:
    | string
    | number[]
    | { language: string; code: string }
    | { videoUrl: string }
    | null;
  savedAt: string;
}
export interface AssessmentResult {
  assessment_id: string;
  status: "pending" | "evaluated";
  released: boolean;
  score?: number | null;
  outcome?: { passed: boolean };
  feedback?: {
    text?: string;
    strengths: string[];
    areas_for_improvement: string[];
    ai_generated: boolean;
  };
}
export interface AssessmentResultPage {
  items: AssessmentResult[];
}
