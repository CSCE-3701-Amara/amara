"use client";

import { useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import type { ManagedAccount, ManagedAccountPage } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  EmptyState,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";

type AccountType = ManagedAccount["accountType"];
type AccountAction =
  | "ban"
  | "unban"
  | "deactivate"
  | "reactivate"
  | "delete"
  | "reset_credentials";

const accountTypes: { value: AccountType; label: string }[] = [
  { value: "candidate", label: "Candidates" },
  { value: "interviewer", label: "Interviewers" },
  { value: "company", label: "Companies" },
];

const actionLabels: Record<AccountAction, string> = {
  ban: "Ban account",
  unban: "Reinstate account",
  deactivate: "Deactivate account",
  reactivate: "Reactivate account",
  delete: "Delete account",
  reset_credentials: "Send account code",
};

function accountStatus(account: ManagedAccount) {
  if (account.deletedAt) return "Deleted";
  if (account.banned) return "Banned";
  if (account.deactivatedAt) return "Deactivated";
  return account.accountStatus?.replaceAll("_", " ") || "Unknown";
}

function actionsFor(account: ManagedAccount): AccountAction[] {
  const actions: AccountAction[] = [];
  if (account.deletedAt) return actions;
  const canAdministerBan =
    account.accountType !== "company" || account.companyBanAvailable === true;
  if (canAdministerBan) {
    if (account.banned) actions.push("unban");
    else actions.push("ban");
  }
  if (account.deactivatedAt) actions.push("reactivate");
  else actions.push("deactivate");
  actions.push("reset_credentials", "delete");
  return actions;
}

function pendingActionMessage(action: AccountAction, name: string, email: string) {
  switch (action) {
    case "ban":
      return `${name} was banned.`;
    case "unban":
      return `${name} was reinstated.`;
    case "deactivate":
      return `${name} was deactivated.`;
    case "reactivate":
      return `${name} was reactivated.`;
    case "delete":
      return `${name} was deleted.`;
    case "reset_credentials":
      return `A one-time account code was sent to ${email}.`;
  }
}

/** Search, review, provision, and administer the API's safe account projection. */
export function AccountManagement() {
  const [accountType, setAccountType] = useState<AccountType>("candidate");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [selectedId, setSelectedId] = useState("");
  const [showCreate, setShowCreate] = useState(false);
  const [mutationError, setMutationError] = useState("");
  const [successMessage, setSuccessMessage] = useState("");
  const [pendingCreate, setPendingCreate] = useState<{
    accountType: AccountType;
    name: string;
    email: string;
    companyId?: string;
  } | null>(null);
  const [pendingAction, setPendingAction] = useState<AccountAction | null>(null);
  const query = new URLSearchParams({
    accountType,
    limit: "20",
    offset: String(offset),
  });
  if (search.trim()) query.set("search", search.trim());
  const accounts = useApiResource<ManagedAccountPage>(
    `/v1/admin/accounts?${query.toString()}`,
  );
  const selectedRow = accounts.data?.data.find((account) => account.id === selectedId);
  const detailPath = selectedId
    ? `/v1/admin/accounts/${resourceId(selectedRow?.accountType || accountType)}/${resourceId(selectedId)}`
    : null;
  const detail = useApiResource<ManagedAccount>(detailPath);
  const account = detail.data || selectedRow;
  const pagination = accounts.data?.pagination;

  function changeType(value: AccountType) {
    setAccountType(value);
    setOffset(0);
    setSelectedId("");
    setMutationError("");
    setSuccessMessage("");
  }

  function reviewAccount(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const body: {
      accountType: AccountType;
      name: string;
      email: string;
      companyId?: string;
    } = {
      accountType,
      name: String(form.get("name") || "").trim(),
      email: String(form.get("email") || "").trim(),
    };
    if (accountType === "interviewer")
      body.companyId = String(form.get("companyId") || "").trim();
    setPendingCreate(body);
  }

  async function createAccount() {
    if (!pendingCreate) return;
    const created = await apiRequest<ManagedAccount>("/v1/admin/accounts", {
      method: "POST",
      body: pendingCreate,
    });
    setShowCreate(false);
    setSelectedId(created.id);
    setSuccessMessage(
      `Account created for ${created.email}. An activation code was sent by email.`,
    );
    accounts.reload();
  }

  async function applyAction(action: AccountAction, reason: string) {
    if (!account) return;
    setMutationError("");
    setSuccessMessage("");
    try {
      const updated = await apiRequest<ManagedAccount>(
        `/v1/admin/accounts/${resourceId(account.accountType)}/${resourceId(account.id)}/actions`,
        { method: "POST", body: { action, reason } },
      );
      setSelectedId(updated.id);
      setSuccessMessage(
        pendingActionMessage(action, updated.name, updated.email),
      );
      accounts.reload();
      detail.reload();
    } catch (cause) {
      setMutationError(
        cause instanceof Error ? cause.message : "The account action could not be completed.",
      );
      throw cause;
    }
  }

  return (
    <>
      <ProductHeading
        title="Manage accounts"
        description="Search and review candidate, interviewer, and company accounts."
        gradient
        compact
        artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }}
      />

      <section className={e.panel} aria-labelledby="account-search-heading">
        <h2 id="account-search-heading">Find an account</h2>
        <div className={e.grid}>
          <label className={e.field}>
            Account type
            <select
              value={accountType}
              onChange={(event) => changeType(event.target.value as AccountType)}
            >
              {accountTypes.map((type) => (
                <option key={type.value} value={type.value}>
                  {type.label}
                </option>
              ))}
            </select>
          </label>
          <label className={e.field}>
            Search by name or email
            <input
              type="search"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setOffset(0);
                setSelectedId("");
              }}
              placeholder="Name or email"
            />
          </label>
        </div>
        <div className={e.actions}>
          <button type="button" className={e.primary} onClick={() => {
            setShowCreate((value) => !value);
            setSuccessMessage("");
          }}>
            {showCreate ? "Close account form" : "Create account"}
          </button>
        </div>
        {showCreate && (
          <form className={e.grid} onSubmit={reviewAccount} aria-label="Create account">
            <label className={e.field}>
              Name
              <input name="name" autoComplete="name" required maxLength={200} />
            </label>
            <label className={e.field}>
              Email
              <input name="email" type="email" autoComplete="email" required />
            </label>
            {accountType === "interviewer" && (
              <label className={e.field}>
                Approved company ID
                <input name="companyId" required aria-describedby="company-id-help" />
                <span id="company-id-help">Enter the UUID of the approved company this interviewer will join.</span>
              </label>
            )}
            <p className={e.note}>
              The account receives an activation code by email and chooses its own password.
              {accountType === "company" ? " Company accounts also complete MFA enrollment." : ""}
            </p>
            <div className={`${e.actions} ${e.full}`}>
              <button type="submit" className={e.primary}>
                Review account creation
              </button>
            </div>
          </form>
        )}
      </section>

      <BusyState loading={accounts.loading} />
      {successMessage && <p role="status">{successMessage}</p>}
      <ApiFeedback error={accounts.error} retry={accounts.reload} />
      {accounts.data && (
        <>
          <div className={e.tableWrap}>
            <table className={e.table}>
              <caption>{accountTypes.find((type) => type.value === accountType)?.label}</caption>
              <thead>
                <tr>
                  <th scope="col">Account</th>
                  <th scope="col">Email</th>
                  <th scope="col">Status</th>
                </tr>
              </thead>
              <tbody>
                {accounts.data.data.map((row) => (
                  <tr key={row.id}>
                    <td>
                      <button
                        type="button"
                        aria-pressed={row.id === selectedId}
                        onClick={() => {
                          setSelectedId(row.id);
                          setMutationError("");
                        }}
                      >
                        {row.name}
                      </button>
                    </td>
                    <td>{row.email}</td>
                    <td>{accountStatus(row)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {!accounts.data.data.length && !accounts.loading && (
            <EmptyState
              title="No matching accounts"
              description={search ? "Try another name or email." : "Create an account or choose another account type."}
            />
          )}
          {pagination && pagination.total > 0 && (
            <div className={e.actions} aria-label="Account pages">
              <button type="button" disabled={!offset} onClick={() => setOffset((value) => Math.max(0, value - 20))}>
                Previous page
              </button>
              <span>{offset + 1}–{Math.min(offset + pagination.limit, pagination.total)} of {pagination.total}</span>
              <button type="button" disabled={offset + pagination.limit >= pagination.total} onClick={() => setOffset((value) => value + 20)}>
                Next page
              </button>
            </div>
          )}
        </>
      )}

      <section className={e.section} aria-labelledby="account-detail-heading">
        <h2 id="account-detail-heading">Account details</h2>
        {detail.loading && <BusyState loading />}
        {detail.error && <ApiFeedback error={detail.error} retry={detail.reload} />}
        {!account && !detail.loading && (
          <p>Select an account to review its details and available actions.</p>
        )}
        {account && !detail.loading && (
          <>
            <div className={e.row}>
              <div>
                <h3>{account.name}</h3>
                <p>{account.email}</p>
              </div>
              <StatusBadge tone={account.banned || account.deletedAt ? "danger" : account.deactivatedAt ? "warning" : "neutral"}>
                {accountStatus(account)}
              </StatusBadge>
            </div>
            <dl className={e.grid}>
              <div><dt>Account type</dt><dd>{account.accountType}</dd></div>
              {account.accountType === "company" ? (
                <div><dt>Company ID</dt><dd>{account.id}</dd></div>
              ) : account.companyId ? (
                <div><dt>Company ID</dt><dd>{account.companyId}</dd></div>
              ) : null}
              {account.approved !== undefined && account.approved !== null && <div><dt>Company approval</dt><dd>{account.approved ? "Approved" : "Not approved"}</dd></div>}
              {account.banReason && <div className={e.full}><dt>Ban reason</dt><dd>{account.banReason}</dd></div>}
            </dl>
            {account.accountType === "company" && account.companyBanAvailable !== true && (
              <p role="status" className={e.note}>
                Company ban and reinstatement are currently unavailable.
              </p>
            )}
            {account.accountType === "company" && account.companyBanAvailable === true && (
              <p className={e.note}>
                Banning a company archives its published postings, pauses their active applications, and pauses assessment clocks. Reinstating it restores only postings archived because of that ban and resumes applications with their remaining assessment time. Interviews that need rescheduling require a newly agreed slot and meeting link. A restored posting past its application deadline stays closed to new applications.
              </p>
            )}
            {mutationError && <p role="alert">{mutationError}</p>}
            <div className={e.actions}>
              {actionsFor(account).map((action) => (
                <button
                  type="button"
                  key={action}
                  onClick={() => setPendingAction(action)}
                >
                  {actionLabels[action]}
                </button>
              ))}
            </div>
          </>
        )}
      </section>
      <WorkspaceFooter />

      {pendingCreate && (
        <ConfirmDialog
          title="Create this account?"
          description={`Create ${pendingCreate.accountType} account ${pendingCreate.name} (${pendingCreate.email}) and send an activation code by email. The recipient chooses their password.${pendingCreate.accountType === "company" ? " Company accounts also complete MFA enrollment." : ""}`}
          confirmLabel="Create and send activation code"
          intent="success"
          onClose={() => setPendingCreate(null)}
          onConfirm={createAccount}
        />
      )}
      {!pendingCreate && pendingAction && account && (
        <ConfirmDialog
          title={`${actionLabels[pendingAction]}?`}
          description={
            pendingAction === "ban" &&
            account.accountType === "company" &&
            account.companyBanAvailable === true
              ? `Banning ${account.name} archives its published postings, pauses active applications and assessment clocks, and may require new interview slots and meeting links after reinstatement.`
              : pendingAction === "unban" &&
                  account.accountType === "company" &&
                  account.companyBanAvailable === true
                ? `Reinstating ${account.name} restores only postings archived because of this ban, resumes applications with remaining assessment time, and keeps past-deadline postings closed. Interviews needing rescheduling require a newly agreed slot and meeting link.`
                : pendingAction === "reset_credentials"
                  ? `Send a one-time account code to ${account.email}. If the account is awaiting activation, this sends a replacement activation code.`
                  : `This action changes the status of ${account.name}. Review the reason before continuing.`
          }
          confirmLabel={actionLabels[pendingAction]}
          intent={pendingAction === "ban" || pendingAction === "delete" ? "danger" : "warning"}
          reason
          onClose={() => setPendingAction(null)}
          onConfirm={(reason) => applyAction(pendingAction, reason)}
        />
      )}
    </>
  );
}
