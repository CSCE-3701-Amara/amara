"use client";

import { useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import styles from "@/shared/ui/editor.module.css";

type IntegrityReview = {
  attemptId: string;
  score: number;
  reviewedAt: string | null;
  evidence: { kind: "paste" | "focus_loss"; occurredAt: string; pasteSize?: number }[];
};

const endpoint = "/v1/assessment-integrity-reviews";

export function IntegrityReviewList() {
  const reviews = useApiResource<IntegrityReview[]>(endpoint);
  const [pending, setPending] = useState("");
  const [error, setError] = useState("");

  async function markReviewed(attemptId: string) {
    setPending(attemptId);
    setError("");
    try {
      await apiRequest(`${endpoint}/${resourceId(attemptId)}/review`, {
        method: "POST",
      });
      reviews.reload();
    } catch {
      setError("The review could not be saved. Try again.");
    } finally {
      setPending("");
    }
  }

  return (
    <section className={styles.panel}>
      <h2>Assessment integrity reviews</h2>
      <p>
        Review the recorded context before drawing conclusions. The score does
        not change hiring status.
      </p>
      {reviews.loading && <p role="status">Loading integrity reviews…</p>}
      {reviews.error && <p role="alert">Integrity reviews are unavailable.</p>}
      {error && <p role="alert">{error}</p>}
      {reviews.data?.length === 0 && <p>No integrity reviews are available.</p>}
      {reviews.data?.map((review) => (
        <details key={review.attemptId}>
          <summary>
            {review.score}/100 · {review.reviewedAt ? "Reviewed" : "Review required"}
          </summary>
          <p>Attempt {review.attemptId}</p>
          <ul>
            {review.evidence.map((item, index) => (
              <li key={`${item.kind}-${item.occurredAt}-${index}`}>
                <time dateTime={item.occurredAt}>
                  {new Date(item.occurredAt).toLocaleString()}
                </time>
                {" · "}
                {item.kind === "paste"
                  ? `Paste size: ${item.pasteSize} UTF-16 code units`
                  : "Assessment lost focus"}
              </li>
            ))}
          </ul>
          {!review.reviewedAt && (
            <button
              type="button"
              disabled={pending !== ""}
              onClick={() => void markReviewed(review.attemptId)}
            >
              {pending === review.attemptId ? "Saving…" : "Mark reviewed"}
            </button>
          )}
        </details>
      ))}
    </section>
  );
}
