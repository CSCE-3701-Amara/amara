"use client";
import { useState } from "react";
import { apiRequest } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type {
  CompanyRegistrationPage,
  ManagedAccountPage,
} from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  UnavailableNotice,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
/** Administrator projections only; no credentials or private candidate records are inferred. */
export function Administration({ accounts = false }: { accounts?: boolean }) {
  const [dialog, setDialog] = useState<string | null>(null);
  const [selected, setSelected] = useState("");
  const [offset, setOffset] = useState(0);
  const [notice, setNotice] = useState("");
  const [verificationSource, setVerificationSource] = useState("");
  const [verificationReference, setVerificationReference] = useState("");
  const [requesterIdentityMethod, setRequesterIdentityMethod] = useState("");
  const [requesterIdentityVerified, setRequesterIdentityVerified] = useState(false);
  const requests = useApiResource<CompanyRegistrationPage>(
    !accounts
      ? `/v1/admin/company-registration-requests?limit=20&offset=${offset}`
      : null,
  );
  const requestDetail = useApiResource<CompanyRegistrationPage["data"][number]>(
    !accounts && selected ? `/v1/admin/company-registration-requests/${encodeURIComponent(selected)}` : null,
  );
  const managed = useApiResource<ManagedAccountPage>(
    accounts ? `/v1/admin/accounts?limit=20&offset=${offset}` : null,
  );
  const rows = accounts
    ? managed.data?.data.map((x) => ({
        id: x.id,
        name: x.name,
        type: x.accountType,
        status: x.banned
          ? "Banned"
          : x.deactivatedAt
            ? "Deactivated"
            : x.accountStatus || "Unknown",
      }))
    : requests.data?.data.map((x) => ({
        id: x.id,
        name: x.companyName,
        type: "Registration",
        status: x.status,
      }));
  const active = rows?.find((x) => x.id === selected);
  const error = managed.error || requests.error;
  const hasResponse = accounts ? !!managed.data : !!requests.data;
  const page = accounts ? managed.data?.pagination : requests.data?.pagination;
  const titles: Record<string, string> = {
    approve: "Approve company registration?",
    reject: "Reject company registration?",
    request_more_info: "Request more information?",
    ban: "Ban this account?",
    unban: "Unban this account?",
    deactivate: "Deactivate this account?",
    reactivate: "Reactivate this account?",
    delete: "Delete this account?",
  };
  return (
    <>
      <ProductHeading
        title={accounts ? "Manage accounts" : "Company registration review"}
        description="System administration"
        gradient
        compact
        artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }}
      />
      {accounts && <UnavailableNotice>
        Account changes are not available yet.
      </UnavailableNotice>}
      <BusyState loading={requests.loading || managed.loading} />
      {error?.status !== 404 && (
        <ApiFeedback
          error={error}
          retry={() => {
            requests.reload();
            managed.reload();
          }}
        />
      )}
      <div className={e.tableWrap}>
        <table className={e.table}>
          <thead>
            <tr>
              <th scope="col">{accounts ? "Account" : "Request"}</th>
              <th scope="col">{accounts ? "Type" : "Company"}</th>
              <th scope="col">Status</th>
            </tr>
          </thead>
          <tbody>
            {rows?.map((row) => (
              <tr key={row.id}>
                <td>
                  <button
                    onClick={() => {
                      setSelected(row.id);
                      setVerificationSource("");
                      setVerificationReference("");
                      setRequesterIdentityMethod("");
                      setRequesterIdentityVerified(false);
                    }}
                    aria-pressed={selected === row.id}
                  >
                    {accounts ? row.name : row.id}
                  </button>
                </td>
                <td>{accounts ? row.type : row.name}</td>
                <td>{row.status.replaceAll("_", " ")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {hasResponse && !rows?.length && !requests.loading && !managed.loading && (
        <EmptyState
          title="No records available"
          description={accounts
            ? "Records will appear here when account administration becomes available."
            : "Company registrations awaiting review will appear here."}
        />
      )}
      {notice && <p role="status" aria-live="polite">{notice}</p>}
      <section className={e.section}>
        <h2>{accounts ? "Selected account" : "Selected request"}</h2>
        <p>{active ? `${active.name} · ${active.status}` : "Select a record to review its details."}</p>
        {!accounts && requestDetail.data && (
          <dl>
            <dt>Company name</dt><dd>{requestDetail.data.companyName}</dd>
            <dt>Registration number</dt><dd>{requestDetail.data.registrationNumber}</dd>
            {requestDetail.data.requesterName && <><dt>Requester name</dt><dd>{requestDetail.data.requesterName}</dd></>}
            <dt>Requester email</dt><dd>{requestDetail.data.email}</dd>
            <dt>Submitted</dt><dd>{new Date(requestDetail.data.createdAt).toLocaleString()}</dd>
            {requestDetail.data.reviewedAt && <><dt>Reviewed</dt><dd>{new Date(requestDetail.data.reviewedAt).toLocaleString()}</dd></>}
            {requestDetail.data.reviewReason && <><dt>Review reason</dt><dd>{requestDetail.data.reviewReason}</dd></>}
            {requestDetail.data.verificationSource && <><dt>Verification source</dt><dd>{requestDetail.data.verificationSource}</dd></>}
            {requestDetail.data.verificationReference && <><dt>Verification reference</dt><dd>{requestDetail.data.verificationReference}</dd></>}
            {requestDetail.data.requesterIdentityVerified && <><dt>Requester identity verification</dt><dd>{requestDetail.data.requesterIdentityMethod || "Verified"}</dd></>}
          </dl>
        )}
        {!accounts && requestDetail.data?.status === "pending_review" && (
          <fieldset className={e.grid}>
            <legend>Approval verification</legend>
            <label className={e.field}>
              Registry or reliable source (optional)
              <input value={verificationSource} onChange={(event) => setVerificationSource(event.target.value)} maxLength={300} placeholder="Official registry or trusted source" />
            </label>
            <label className={e.field}>
              Source URL or registry reference (optional)
              <input value={verificationReference} onChange={(event) => setVerificationReference(event.target.value)} maxLength={1000} placeholder="URL or registry record number" />
            </label>
            <label className={e.field}>
              Requester identity verification method (optional)
              <input value={requesterIdentityMethod} onChange={(event) => setRequesterIdentityMethod(event.target.value)} maxLength={300} placeholder="For example, callback to published company number" />
            </label>
            <label>
              <input type="checkbox" checked={requesterIdentityVerified} onChange={(event) => setRequesterIdentityVerified(event.target.checked)} />
              I verified the requester’s identity
            </label>
          </fieldset>
        )}
        {!accounts && requestDetail.error?.status === 404 && (
          <div role="status">
            <p>This registration request was not found. Return to the queue to choose another request.</p>
            <button onClick={() => { setSelected(""); requests.reload(); }}>Return to queue</button>
          </div>
        )}
        {!accounts && requestDetail.error && requestDetail.error.status !== 404 && (
          <ApiFeedback error={requestDetail.error} retry={requestDetail.reload} />
        )}
        {accounts && (
          <>
            <h3>Ban effect</h3>
            <p>Banning a company archives its published postings.</p>
          </>
        )}
        <div className={e.actions}>
          {(accounts
            ? ["ban", "unban", "deactivate", "reactivate"]
            : ["request_more_info", "reject", "approve"]
          ).map((action) => (
            <button
              key={action}
              disabled={!active || (!accounts && (requestDetail.loading || requestDetail.data?.status !== "pending_review")) || (!accounts && action === "approve" && !requesterIdentityVerified)}
              onClick={() => { setNotice(""); setDialog(action); }}
            >
              {action === "request_more_info" ? "Request more information" : action[0].toUpperCase() + action.slice(1)}{" "}
              {accounts ? "account" : "request"}
            </button>
          ))}
        </div>
      </section>
      {page && (
        <div className={e.actions}>
          <button
            disabled={!offset}
            onClick={() => setOffset((x) => Math.max(0, x - 20))}
          >
            Previous page
          </button>
          <span>
            {offset + 1}–{Math.min(offset + 20, page.total)} of {page.total}
          </span>
          <button
            disabled={offset + 20 >= page.total}
            onClick={() => setOffset((x) => x + 20)}
          >
            Next page
          </button>
        </div>
      )}
      <WorkspaceFooter />
      {dialog && (
        <ConfirmDialog
          title={titles[dialog] || "Review this action?"}
          description={
            active
              ? dialog === "approve"
                ? `Approve ${active.name} after verifying the requester’s identity.`
                : `This changes the status of ${active.name}. Review the reason before continuing.`
              : "Select and review a record before making this decision."
          }
          confirmLabel={dialog === "request_more_info" ? "Request more information" : dialog[0].toUpperCase() + dialog.slice(1)}
          intent={
            ["reject", "ban", "delete"].includes(dialog) ? "danger" : "success"
          }
          reason={dialog !== "approve"}
          reasonMaxLength={2000}
          unavailable={accounts ? "This account action is not available yet." : undefined}
          onConfirm={accounts ? undefined : async (decisionReason) => {
            if (!active) throw new Error("Select a registration request first.");
            await apiRequest(`/v1/admin/company-registration-requests/${encodeURIComponent(active.id)}/review`, {
              method: "POST",
              body: {
                decision: dialog,
                reason: decisionReason,
                ...(dialog === "approve"
                  ? {
                      verificationSource: verificationSource.trim(),
                      verificationReference: verificationReference.trim(),
                      requesterIdentityVerified,
                      requesterIdentityMethod: requesterIdentityMethod.trim(),
                    }
                  : {}),
              },
            });
            requests.reload();
            requestDetail.reload();
            setSelected("");
            setNotice(dialog === "approve"
              ? "Company registration approved. An approval email has been queued; the requester can now sign in with MFA."
              : dialog === "reject"
                ? "Company registration rejected. A notification email has been queued."
                : "More information requested. The request remains pending.");
          }}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  );
}
