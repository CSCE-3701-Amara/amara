export type AIReviewJob = {
  id: string;
  questionId: string;
  status: "queued" | "processing" | "completed" | "failed";
  observations: {
    criterion: string;
    evidence: string;
    suggested_feedback: string;
  }[];
  candidateFeedbackDraft: string;
  lastErrorCode?: string;
};

export type AIFeedbackDraft = {
  attemptId: string;
  anonymousIdentifier: string;
  draft: string;
  canRelease: boolean;
};
