"use client";

import Link from "next/link";
import { useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { ApiError, apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import type { Offer, OfferPage } from "@/features/cand/types/product.types";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import e from "@/shared/ui/editor.module.css";

const art = { src: "/figma/hiring-dag.svg", width: 200.16, height: 138.96 };

function offerStatus(status: Offer["status"]) {
  return status
    .replaceAll("_", " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export function HiringOffer({ id }: { id?: string }) {
  const params = useSearchParams();
  const applicationId = params.get("application") || "";
  return (
    <HiringOfferWorkspace
      key={id ? `offer:${id}` : applicationId ? `application:${applicationId}` : "offers"}
      id={id}
      applicationId={applicationId}
    />
  );
}

function HiringOfferWorkspace({
  id,
  applicationId,
}: {
  id?: string;
  applicationId: string;
}) {
  const formRef = useRef<HTMLFormElement>(null);
  const [dialog, setDialog] = useState<string | null>(null);
  const [capacityConfirmation, setCapacityConfirmation] = useState(false);
  const [createdOffer, setCreatedOffer] = useState<Offer>();
  const [operationMessage, setOperationMessage] = useState("");
  const [actionError, setActionError] = useState<Error>();
  const [formDirty, setFormDirty] = useState(false);
  useUnsavedChanges(formDirty);
  const detail = useApiResource<Offer>(id ? `/v1/offers/${resourceId(id)}` : null);
  const list = useApiResource<OfferPage>(
    !id && !applicationId ? "/v1/offers?limit=20&offset=0" : null,
  );
  const applicationContext = useApiResource<OfferPage>(
    !id && applicationId
      ? `/v1/applications/${resourceId(applicationId)}/offers?limit=20&offset=0`
      : null,
  );
  const create = !id;
  const offer = detail.data;
  const context = applicationContext.data?.context;
  const pendingOffer = applicationContext.data?.data.find((item) => item.status === "pending");
  const error = detail.error || list.error || applicationContext.error;

  async function confirmOperation() {
    setActionError(undefined);
    setOperationMessage("");
    try {
      if (dialog === "send") {
        if (!formRef.current || !applicationId) throw new Error("Choose a finalist before creating an offer.");
        const values = new FormData(formRef.current);
        const localDeadline = String(values.get("responseDeadline") || "");
        const deadline = new Date(localDeadline);
        if (Number.isNaN(deadline.getTime())) throw new Error("Enter a valid response deadline.");
        const created = await apiRequest<Offer>(`/v1/applications/${resourceId(applicationId)}/offers`, {
          method: "POST",
          body: {
            compensationSummary: values.get("compensationSummary"),
            proposedStartDate: values.get("proposedStartDate"),
            responseDeadline: deadline.toISOString(),
            message: values.get("message") || null,
            confirmCapacityExceeded: capacityConfirmation,
          },
        });
        setCreatedOffer(created);
        setFormDirty(false);
        list.reload();
        return;
      }
      if (!id) throw new Error("This offer is no longer available.");
      if (dialog === "extend") {
        if (!formRef.current) throw new Error("Enter the new deadline and reason.");
        const values = new FormData(formRef.current);
        const deadline = new Date(String(values.get("responseDeadline") || ""));
        if (Number.isNaN(deadline.getTime())) throw new Error("Enter a valid response deadline.");
        await apiRequest<Offer>(`/v1/offers/${resourceId(id)}/deadline-extensions`, {
          method: "POST",
          body: { responseDeadline: deadline.toISOString(), reason: values.get("reason") },
        });
        setFormDirty(false);
        setOperationMessage("The response deadline was extended. The candidate’s AMARA inbox was updated; email delivery is queued when an address is available.");
        detail.reload();
      } else if (dialog === "withdraw") {
        await apiRequest<Offer>(`/v1/offers/${resourceId(id)}/withdrawal`, { method: "POST" });
        setFormDirty(false);
        setOperationMessage("The offer was withdrawn. The candidate’s AMARA inbox was updated; email delivery is queued when an address is available.");
        detail.reload();
      }
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === "offer_capacity_exceeded" && !capacityConfirmation) {
        setCapacityConfirmation(true);
        const message = new Error("This offer exceeds the posting’s available positions. Confirm the capacity warning to send it anyway.");
        setActionError(message);
        throw message;
      }
      const error = cause instanceof Error ? cause : new Error("The offer could not be updated.");
      if (cause instanceof ApiError && cause.status === 409) {
        setDialog(null);
        if (dialog === "send") applicationContext.reload();
        else detail.reload();
      }
      setActionError(error);
      throw error;
    }
  }

  return (
    <>
      <ProductHeading
        title={create ? "Create finalist offer" : "Manage offer"}
        description={offer?.jobTitle || context?.jobTitle}
        compact
        artwork={art}
      />
      <BusyState loading={detail.loading || list.loading || applicationContext.loading} />
      <ApiFeedback error={error} retry={() => { detail.reload(); list.reload(); applicationContext.reload(); }} />
      {actionError && !dialog && <ApiFeedback error={actionError} />}
      {operationMessage && <p role="status" className={e.success}>{operationMessage}</p>}

      {createdOffer && (
        <section className={e.panel} aria-live="polite">
          <StatusBadge tone="success">Offer created</StatusBadge>
          <h2>{createdOffer.jobTitle}</h2>
          <p>The candidate’s AMARA inbox was updated. Email delivery is queued when an address is available.</p>
          <Link className={e.pill} href={`/employer/offers/${resourceId(createdOffer.id)}`}>Manage this offer</Link>
        </section>
      )}

      {!id && !applicationId && list.data && (
        <>
          {list.data.data.map((item) => (
            <article key={item.id} className={e.panel}>
              <div className={e.actions}>
                <h2>{item.jobTitle}</h2>
                <StatusBadge
                  tone={item.status === "accepted" ? "success" : item.status === "pending" ? "warning" : "neutral"}
                >
                  {offerStatus(item.status)}
                </StatusBadge>
              </div>
              <p>{item.compensationSummary} · Respond by {new Date(item.responseDeadline).toLocaleString()}</p>
              <Link href={`/employer/offers/${resourceId(item.id)}`}>Manage offer</Link>
            </article>
          ))}
          {!list.data.data.length && (
            <EmptyState title="Choose a finalist" description="Open a finalist from a job posting to create an offer with the right candidate and role already selected.">
              <Link className={e.pill} href="/employer/jobs">Review job finalists</Link>
            </EmptyState>
          )}
        </>
      )}

      {!id && applicationId && !createdOffer && context && (
        <section className={e.panel} aria-label="Offer recipient">
          <p>Offer recipient</p>
          <h2>{context.candidateLabel}</h2>
          <p>{context.jobTitle} · Application {applicationId.slice(0, 8)}</p>
          {!context.identityRevealed && <p>The pipeline is keeping this finalist anonymous until identity release.</p>}
        </section>
      )}

      {!id && applicationId && pendingOffer && !createdOffer && (
        <section className={e.panel}>
          <h2>An offer is already awaiting a response</h2>
          <p>{context?.candidateLabel} already has a pending offer for {pendingOffer.jobTitle}.</p>
          <Link className={e.pill} href={`/employer/offers/${resourceId(pendingOffer.id)}`}>Manage pending offer</Link>
        </section>
      )}

      {!id && applicationId && context && context.applicationStatus !== "finalist" && !pendingOffer && !createdOffer && (
        <section className={e.panel}>
          <h2>This application is no longer a finalist</h2>
          <p>Offers can be created after an application reaches the finalist stage.</p>
          <Link className={e.pill} href="/employer/jobs">Review finalists</Link>
        </section>
      )}

      {!id && applicationId && context && context.applicationStatus === "finalist" && !pendingOffer && !createdOffer && (
        <form ref={formRef} onChange={() => setFormDirty(true)} onSubmit={(event) => { event.preventDefault(); setDialog("send"); }}>
          <section className={e.section}>
            <h2>Offer details</h2>
            <div className={e.grid}>
              <label className={e.field}>
                Compensation summary (required)
                <textarea name="compensationSummary" required maxLength={2000} />
              </label>
              <label className={e.field}>
                Proposed start date (required)
                <input name="proposedStartDate" type="date" required />
              </label>
              <label className={e.field}>
                Candidate response deadline (required)
                <input name="responseDeadline" type="datetime-local" required />
              </label>
              <label className={e.field}>
                Message to the candidate
                <textarea name="message" maxLength={5000} />
              </label>
            </div>
          </section>
          <div className={e.actions}>
            <Link href="/employer/jobs">Cancel</Link>
            <button type="submit" className={e.primary}>Review and send offer</button>
          </div>
        </form>
      )}

      {id && offer && (
        <>
          <section className={e.panel}>
            <div className={e.actions}>
              <div>
                {offer.candidateLabel && <p>Offer recipient: {offer.candidateLabel}</p>}
                <h2>{offer.jobTitle}</h2>
              </div>
              <StatusBadge tone={offer.status === "accepted" ? "success" : offer.status === "pending" ? "warning" : "neutral"}>{offerStatus(offer.status)}</StatusBadge>
            </div>
            <dl>
              <dt>Compensation</dt><dd>{offer.compensationSummary}</dd>
              <dt>Proposed start date</dt><dd>{offer.proposedStartDate}</dd>
              <dt>Candidate response deadline</dt><dd>{new Date(offer.responseDeadline).toLocaleString()}</dd>
              {offer.message && <><dt>Message to candidate</dt><dd>{offer.message}</dd></>}
            </dl>
          </section>
          {offer.status === "pending" && (
            <form ref={formRef} onChange={() => setFormDirty(true)} onSubmit={(event) => { event.preventDefault(); setDialog("extend"); }}>
              <section className={e.section}>
                <h2>Manage response deadline</h2>
                <p>Extend the deadline before it passes. A notice will be added to the candidate’s AMARA inbox, and email delivery will be queued when an address is available.</p>
                <div className={e.grid}>
                  <label className={e.field}>
                    New response deadline
                    <input name="responseDeadline" type="datetime-local" required />
                  </label>
                  <label className={e.field}>
                    Reason for extension
                    <textarea name="reason" required maxLength={2000} />
                  </label>
                </div>
              </section>
              <div className={e.actions}>
                <button type="button" className={e.danger} onClick={() => setDialog("withdraw")}>Withdraw offer</button>
                <button type="submit" className={e.primary}>Review deadline extension</button>
              </div>
            </form>
          )}
          {offer.deadlineHistory?.length ? (
            <section className={e.section}>
              <h2>Deadline history</h2>
              <ol>{offer.deadlineHistory.map((item, index) => <li key={`${item.newDeadline}-${index}`}>{new Date(item.oldDeadline).toLocaleString()} → {new Date(item.newDeadline).toLocaleString()} · {item.reason}</li>)}</ol>
            </section>
          ) : null}
        </>
      )}
      {!id && (
        <div className={e.actions}>
          <Link href="/employer/jobs">Back to job postings</Link>
        </div>
      )}
      <WorkspaceFooter />
      {dialog && (
        <ConfirmDialog
          title={dialog === "withdraw" ? "Withdraw this offer?" : dialog === "extend" ? "Extend the response deadline?" : capacityConfirmation ? "Confirm offer above posting capacity?" : "Send this offer?"}
          description={dialog === "withdraw" ? "The offer will close and a notice will be added to the candidate’s AMARA inbox. Email delivery will be queued when an address is available. This cannot be undone." : dialog === "extend" ? "A notice with the new response deadline will be added to the candidate’s AMARA inbox. Email delivery will be queued when an address is available." : capacityConfirmation ? `Capacity warning for ${context?.candidateLabel || "this candidate"} · ${context?.jobTitle || "this role"}. Pending and accepted offers currently exceed the posting’s open positions. Confirm only if the hiring team has approved this exception.` : `Send this offer to ${context?.candidateLabel || "this candidate"} for ${context?.jobTitle || "this role"}? A notice with the terms and response deadline will be added to their AMARA inbox. Email delivery will be queued when an address is available.`}
          confirmLabel={dialog === "withdraw" ? "Withdraw offer" : dialog === "extend" ? "Extend deadline" : capacityConfirmation ? "Confirm and send" : "Send offer"}
          intent={dialog === "withdraw" ? "danger" : "warning"}
          onConfirm={confirmOperation}
          onClose={() => {
            setDialog(null);
            setActionError(undefined);
            if (dialog === "send") setCapacityConfirmation(false);
          }}
        />
      )}
    </>
  );
}
