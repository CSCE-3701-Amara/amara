"use client";

import { useEffect } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { AIReviewJob } from "../types/assessment-ai-review.types";

export function useAssessmentAIReviews(attemptId: string | null) {
  const reviews = useApiResource<{ data: AIReviewJob[] }>(
    attemptId
      ? `/v1/assessment-attempts/${resourceId(attemptId)}/ai-reviews`
      : null,
  );
  const reload = reviews.reload;
  const inFlight = reviews.data?.data.some(
    (job) => job.status === "queued" || job.status === "processing",
  ) ?? false;

  useEffect(() => {
    if (!inFlight) return;
    const timer = window.setTimeout(reload, 2500);
    return () => window.clearTimeout(timer);
  }, [attemptId, inFlight, reviews.data, reload]);

  return reviews;
}
