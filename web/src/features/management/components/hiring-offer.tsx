"use client";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { Offer, OfferPage } from "@/features/cand/types/product.types";
import {
  ConfirmDialog,
  ProductHeading,
  UnavailableNotice,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import { PlannedRead } from "./planned-read";

const art = { src: "/figma/hiring-dag.svg", width: 200.16, height: 138.96 };
export function HiringOffer({ id }: { id?: string }) {
  const params = useSearchParams();
  const router = useRouter();
  const applicationId = params.get("application");
  const [dialog, setDialog] = useState<string | null>(null);
  const [terms, setTerms] = useState<{
    compensationSummary: string;
    proposedStartDate: string;
    responseDeadline: string;
    message: string;
  }>();
  const [capacityPostingId, setCapacityPostingId] = useState("");
  const [capacityExceeded, setCapacityExceeded] = useState(false);
  const [extensionDeadline, setExtensionDeadline] = useState("");
  const [notice, setNotice] = useState("");
  const [existingOffer, setExistingOffer] = useState<{ id: string; status: string }>();
  const detail = useApiResource<Offer>(
    id ? `/v1/offers/${resourceId(id)}` : null,
  );
  const list = useApiResource<OfferPage>(
    !id && !params.has("application") ? "/v1/offers?limit=20&offset=0" : null,
  );
  const create = !id;
  const capacity = capacityExceeded;
  const pending = detail.data?.status === "pending";
  return (
    <>
      <ProductHeading
        title={create ? "Create finalist offer" : "Manage offer"}
        description={detail.data?.jobTitle}
        compact
        artwork={art}
      />
      {notice && <p role="status">{notice}</p>}
      {create && !applicationId && <UnavailableNotice>Select a finalist from their application to send an offer.</UnavailableNotice>}
      <PlannedRead
        loading={detail.loading || list.loading}
        error={detail.error || list.error}
        retry={() => {
          detail.reload();
          list.reload();
        }}
      />
      {list.data?.data.map((offer) => (
        <article key={offer.id} className={e.panel}>
          <h2>{offer.jobTitle}</h2>
          <p>
            {offer.status} · {offer.compensationSummary}
          </p>
          <Link href={`/employer/offers/${resourceId(offer.id)}`}>
            Manage offer
          </Link>
        </article>
      ))}
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const deadline = new Date(String(form.get("responseDeadline") || ""));
          if (Number.isNaN(deadline.getTime())) return;
          setNotice("");
          if (create) {
            setCapacityExceeded(false);
            setExistingOffer(undefined);
            setTerms({
              compensationSummary: String(form.get("compensationSummary") || "").trim(),
              proposedStartDate: String(form.get("proposedStartDate") || ""),
              responseDeadline: deadline.toISOString(),
              message: String(form.get("message") || "").trim(),
            });
          } else if (pending) {
            setExtensionDeadline(deadline.toISOString());
          } else return;
          setDialog(create ? "send" : "extend");
        }}
      >
        <section className={e.section}>
          <h2>
            {create
              ? "Offer details"
              : detail.data?.status || "Pending response"}
          </h2>
          {create ? (
            <div className={e.grid}>
              <label className={e.field}>
                Compensation summary (required)
                <textarea name="compensationSummary" required />
              </label>
              <label className={e.field}>
                Proposed start date (required)
                <input name="proposedStartDate" type="date" required />
              </label>
              <label className={e.field}>
                Response deadline (required)
                <input name="responseDeadline" type="datetime-local" required />
              </label>
              <label className={e.field}>
                Message
                <textarea name="message" />
              </label>
            </div>
          ) : (
            <>
              <p>
                {detail.data?.compensationSummary ||
                  "No offer details available"}
              </p>
              <p>Proposed start: {detail.data?.proposedStartDate || "—"}</p>
              <p>
                Response deadline:{" "}
                {detail.data?.responseDeadline
                  ? new Date(detail.data.responseDeadline).toLocaleString()
                  : "—"}
              </p>
              {pending && <label className={e.field}>
                New response deadline
                <input name="responseDeadline" type="datetime-local" required />
              </label>}
            </>
          )}
        </section>
        <section className={e.section}>
          <h2>{create ? "Capacity" : "Deadline extension"}</h2>
          <p>
            {create
              ? "If the posting limit is exceeded, confirmation is required before sending."
              : "A new deadline does not change the other terms of this offer."}
          </p>
          {capacity && (
            <p className={e.error} role="alert">
              Capacity must be verified before sending. This offer has not been
              sent.
            </p>
          )}
        </section>
        <div className={e.actions}>
          <Link href="/employer/jobs">Cancel</Link>
          {id && pending && (
            <button type="button" onClick={() => setDialog("withdraw")}>
              Review withdrawal
            </button>
          )}
          {(create || pending) && <button type="submit" className={e.primary} disabled={create && !applicationId}>
            {create ? "Send offer" : "Review deadline extension"}
          </button>}
        </div>
      </form>
      <WorkspaceFooter />
      {dialog && (
        <ConfirmDialog
          title={
            dialog === "withdraw"
              ? "Withdraw this offer?"
              : dialog === "extend"
                ? "Extend offer deadline?"
                : capacity
                  ? "Send offer above posting capacity?"
                  : "Send this offer?"
          }
          description={dialog === "withdraw"
            ? "The offer will be withdrawn, the application will return to Finalist, and the candidate will be notified."
            : dialog === "extend"
              ? `The candidate will be notified of the new deadline, ${new Date(extensionDeadline).toLocaleString()}.`
              : capacity
                ? "Confirm sending this offer above the posting’s configured capacity."
                : "Confirm the terms before sending this offer to the finalist."}
          confirmLabel={
            dialog === "withdraw"
              ? "Withdraw offer"
              : dialog === "extend"
                ? "Extend deadline"
                : "Send offer"
          }
          intent={dialog === "withdraw" ? "danger" : "warning"}
          reason={dialog === "extend"}
          reasonMaxLength={2000}
          onConfirm={dialog !== "send" && id ? async (reason) => {
            const extend = dialog === "extend";
            try {
              await apiRequest<Offer>(`/v1/offers/${resourceId(id)}/${extend ? "deadline-extensions" : "withdrawal"}`, {
                method: "POST",
                ...(extend ? { body: { responseDeadline: extensionDeadline, reason } } : {}),
              });
              setNotice(extend ? "Offer deadline extended." : "Offer withdrawn.");
            } finally {
              detail.reload();
            }
          } : dialog === "send" && applicationId && terms ? async () => {
            try {
              const offer = await apiRequest<Offer>(`/v1/applications/${resourceId(applicationId)}/offers`, {
                method: "POST",
                body: { ...terms, confirmCapacityExceeded: capacity },
              });
              router.push(`/employer/offers/${resourceId(offer.id)}`);
            } catch (error) {
              if (error instanceof ApiError && error.code === "offer_capacity_unavailable") {
                const postingId = error.problem?.postingId;
                if (typeof postingId === "string") setCapacityPostingId(postingId);
              }
              if (error instanceof ApiError && error.code === "offer_capacity_exceeded") {
                setCapacityExceeded(true);
              }
              if (error instanceof ApiError && error.code === "offer_conflict") {
                const existing = error.problem?.existingOffer;
                if (existing && typeof existing === "object" &&
                  "id" in existing && typeof existing.id === "string" &&
                  "status" in existing && typeof existing.status === "string") {
                  setExistingOffer({ id: existing.id, status: existing.status });
                }
              }
              throw error;
            }
          } : undefined}
          onClose={() => setDialog(null)}
        >
          {capacityPostingId && (
            <p><Link href={`/employer/jobs/${resourceId(capacityPostingId)}`}>Set open positions on the posting</Link></p>
          )}
          {existingOffer && (
            <p>
              <Link href={`/employer/offers/${resourceId(existingOffer.id)}`}>
                Open existing offer ({existingOffer.status})
              </Link>
            </p>
          )}
        </ConfirmDialog>
      )}
    </>
  );
}
