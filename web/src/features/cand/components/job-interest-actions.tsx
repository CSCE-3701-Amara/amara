"use client";

import { useRef, useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";

type Interest = "save" | "follow";

export interface JobInterests {
  saved_posting_ids: string[];
  followed_company_ids: string[];
  followed_companies?: { id: string; name: string }[];
}

export function JobInterestActions({
  postingId,
  companyId,
}: {
  postingId?: string;
  companyId: string;
}) {
  const interests = useApiResource<JobInterests>("/v1/candidate/job-interests");
  const [pendingAction, setPendingAction] = useState<Interest>();
  const pending = useRef(false);
  const [error, setError] = useState<Error>();
  const [confirmation, setConfirmation] = useState("");
  const [local, setLocal] = useState<{
    snapshot: JobInterests;
    changes: Partial<Record<Interest, boolean>>;
  }>();
  const snapshot = interests.data;
  const changes = local?.snapshot === snapshot ? local?.changes : undefined;
  const saved = changes?.save ?? (postingId !== undefined && snapshot?.saved_posting_ids.includes(postingId)) ?? false;
  const followed = changes?.follow ?? snapshot?.followed_company_ids.includes(companyId) ?? false;

  async function update(
    path: string,
    active: boolean,
    action: Interest,
    message: string,
  ) {
    if (!snapshot || pending.current) return;
    pending.current = true;
    setPendingAction(action);
    setError(undefined);
    setConfirmation("");
    try {
      await apiRequest<void>(`/v1/candidate/${path}`, {
        method: active ? "DELETE" : "PUT",
      });
      setConfirmation(message);
      setLocal({ snapshot, changes: { ...changes, [action]: !active } });
    } catch (cause) {
      setError(toError(cause));
    } finally {
      pending.current = false;
      setPendingAction(undefined);
    }
  }

  return (
    <div>
      <BusyState loading={interests.loading} />
      <ApiFeedback error={interests.error} retry={interests.reload} />
      <ApiFeedback error={error} />
      {interests.data && (
        <div className={s.actions}>
          {postingId && <button
            type="button"
            disabled={!!pendingAction}
            onClick={() =>
              update(
                `saved-postings/${resourceId(postingId)}`,
                saved,
                "save",
                saved ? "Job removed from saved jobs." : "Job saved.",
              )
            }
          >
            {pendingAction === "save"
              ? "Updating…"
              : saved
                ? "Unsave job"
                : "Save job"}
          </button>}
          <button
            type="button"
            disabled={!!pendingAction}
            onClick={() =>
              update(
                `followed-companies/${resourceId(companyId)}`,
                followed,
                "follow",
                followed ? "Company unfollowed." : "Company followed.",
              )
            }
          >
            {pendingAction === "follow"
              ? "Updating…"
              : followed
                ? "Unfollow company"
                : "Follow company"}
          </button>
        </div>
      )}
      {confirmation && <div role="status">{confirmation}</div>}
    </div>
  );
}
