"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiRequest, queryString, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
} from "@/shared/ui/product-ui";
import type { Offer, OfferPage } from "../types/product.types";
import styles from "./candidate.module.css";

function offerStatus(status: Offer["status"]) {
  return status
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export function CandidateOffers({ id }: { id?: string }) {
  const [dialog, setDialog] = useState<string | null>(null);
  const params = useSearchParams();
  const requestedOffset = Number(params.get("offset"));
  const offset = Number.isSafeInteger(requestedOffset) && requestedOffset >= 0 ? requestedOffset : 0;
  const applicationId = params.get("application");
  const list = useApiResource<OfferPage>(
    id ? null : `/v1/offers${queryString({ limit: 20, offset, applicationId })}`,
  );
  const detail = useApiResource<Offer>(
    id ? `/v1/offers/${resourceId(id)}` : null,
  );
  const [selected, setSelected] = useState<Offer>();
  const [actionError, setActionError] = useState<Error>();
  const [responseNotice, setResponseNotice] = useState<
    { offerId: string; message: string } | undefined
  >();
  const [responding, setResponding] = useState(false);
  const offer = detail.data || selected;
  const error = detail.error || list.error;
  const responseStateCopy = offer && offer.status !== "pending"
    ? {
        accepted: "You accepted this offer. The hiring team will follow up about next steps.",
        declined: "You declined this offer. The hiring team has been notified.",
        expired: "The response deadline passed before a response was recorded. Contact the hiring team if you need clarification.",
        withdrawn: "The hiring team withdrew this offer. Contact them if you have questions.",
      }[offer.status]
    : "";
  return (
    <section data-figma-node={id ? "375:1232" : "212:71"}>
      <ProductHeading
        title={id ? "Your offer" : "Offers"}
        description={
          offer
            ? `${offer.jobTitle} · Received ${new Date(offer.createdAt).toLocaleDateString()}`
            : undefined
        }
      />
      <BusyState loading={list.loading || detail.loading} />
      <ApiFeedback error={error} retry={id ? detail.reload : list.reload} />
      <ApiFeedback error={actionError} />
      {id && offer && responseNotice?.offerId === offer.id && (
        <p className={s.muted} role="status">
          {responseNotice.message}
        </p>
      )}
      {!id && list.data && (
        <>
          {list.data.data.map((item) => (
            <article className={styles.panel} key={item.id}>
              <div className={s.actions}>
                <h2>{item.jobTitle}</h2>
                <StatusBadge>{offerStatus(item.status)}</StatusBadge>
              </div>
              {responseNotice?.offerId === item.id && (
                <p className={s.muted} role="status">
                  {responseNotice.message}
                </p>
              )}
              <p>{item.compensationSummary}</p>
              {item.message && <p>{item.message}</p>}
              <p>
                Proposed · {item.proposedStartDate} · Deadline ·{" "}
                {new Date(item.responseDeadline).toLocaleString()}
              </p>
              <div className={s.actions}>
                {item.status === "pending" && (
                  <button
                    type="button"
                    className={s.primary}
                    disabled={responding}
                    onClick={() => {
                      setResponseNotice(undefined);
                      setSelected(item);
                      setDialog("accept");
                    }}
                  >
                    Accept offer
                  </button>
                )}
                <Link
                  className={s.button}
                  href={`/candidate/offers/${resourceId(item.id)}${offset ? `?returnOffset=${offset}` : ""}`}
                >
                  Details
                </Link>
                {item.status === "pending" && (
                  <button
                    type="button"
                    disabled={responding}
                    onClick={() => {
                      setResponseNotice(undefined);
                      setSelected(item);
                      setDialog("decline");
                    }}
                  >
                    Decline offer
                  </button>
                )}
              </div>
            </article>
          ))}
          {list.data.data.length === 0 && (
            <EmptyState
              title="No offers yet"
              description="Offers from hiring teams will appear here when they’re ready for your response."
            />
          )}
          <div className={s.actions}>
            {offset === 0 ? (
              <button type="button" disabled>Previous page</button>
            ) : (
              <Link href={`?offset=${Math.max(0, offset - 20)}`}>Previous page</Link>
            )}
            {offset + 20 >= list.data.pagination.total ? (
              <button type="button" disabled>Next page</button>
            ) : (
              <Link href={`?offset=${offset + 20}`}>Next page</Link>
            )}
          </div>
        </>
      )}
      {id && offer && (
        <div className={styles.detailGrid}>
          <section className={styles.panel}>
            <h2>{offer?.jobTitle || "Offer details"}</h2>
            <StatusBadge>
              {offer ? offerStatus(offer.status) : "Offer unavailable"}
            </StatusBadge>
            <h2>Offer details</h2>
            <dl>
              <dt>Compensation</dt>
              <dd>{offer?.compensationSummary || "Not provided"}</dd>
              <dt>Start date</dt>
              <dd>{offer?.proposedStartDate || "Not provided"}</dd>
              <dt>Response deadline</dt>
              <dd>
                {offer?.responseDeadline
                  ? new Date(offer.responseDeadline).toLocaleString()
                  : "Not provided"}
              </dd>
            </dl>
            <h2>A message from the hiring team</h2>
            <p>
              {offer?.message ||
                "The offer message will appear here when it becomes available."}
            </p>
          </section>
          <aside className={styles.statusPanel}>
            {offer.status === "pending" ? (
              <>
                <h2>Ready to respond?</h2>
                <p>
                  Accepting confirms your intention to join. You can also
                  decline the offer.
                </p>
                <div className={s.actions}>
                  <button
                    type="button"
                    disabled={responding}
                    onClick={() => {
                      setSelected(offer);
                      setResponseNotice(undefined);
                      setDialog("decline");
                    }}
                  >
                    Decline offer
                  </button>
                  <button
                    type="button"
                    className={s.primary}
                    disabled={responding}
                    onClick={() => {
                      setSelected(offer);
                      setResponseNotice(undefined);
                      setDialog("accept");
                    }}
                  >
                    Accept offer
                  </button>
                </div>
              </>
            ) : (
              <>
                <h2>Offer closed</h2>
                <p>{responseStateCopy}</p>
              </>
            )}
            <Link href="/candidate/offers">Back to offers</Link>
          </aside>
        </div>
      )}
      {dialog && selected && (
        <ConfirmDialog
          title={
            dialog === "decline" ? "Decline this offer?" : "Accept this offer?"
          }
          description={
            dialog === "decline"
              ? "Declining tells the hiring team that you will not be accepting this offer."
              : "Accepting confirms your intention to join under the terms shown in this offer."
          }
          confirmLabel={dialog === "decline" ? "Decline offer" : "Accept offer"}
          intent={dialog === "decline" ? "danger" : "success"}
          onConfirm={async () => {
            if (!offer) throw new Error("This offer is no longer available.");
            setResponding(true);
            setActionError(undefined);
            try {
              await apiRequest<Offer>(`/v1/offers/${resourceId(offer.id)}/response`, {
                method: "POST",
                body: { response: dialog === "decline" ? "declined" : "accepted" },
              });
              setSelected(undefined);
              if (id) detail.reload();
              else list.reload();
            } catch (cause) {
              if (cause instanceof ApiError && cause.status === 409) {
                setActionError(undefined);
                setSelected(undefined);
                setDialog(null);
                setResponseNotice({
                  offerId: offer.id,
                  message:
                    cause.code === "offer_expired"
                      ? "This offer expired before your response was recorded. The latest status is shown below."
                      : "This offer changed before your response was recorded. The latest status is shown below.",
                });
                if (id) detail.reload();
                else list.reload();
                return;
              }
              const error = toError(cause);
              setActionError(error);
              throw error;
            } finally {
              setResponding(false);
            }
          }}
          onClose={() => {
            setSelected(undefined);
            setDialog(null);
          }}
        />
      )}
    </section>
  );
}
