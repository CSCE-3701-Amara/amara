"use client";

import { employmentChoice, employmentOptions } from "@/features/job/lib/employment-options";
import { useState } from "react";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { apiRequest } from "@/shared/lib/api-client";
import type { ManagedAccountPage } from "@/shared/lib/contract.types";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { ConfirmDialog, EmptyState, ProductHeading, WorkspaceFooter } from "@/shared/ui/product-ui";
import styles from "./entities.module.css";

type Posting = { id: string; title: string; status?: string; location?: string | null };
type Module = { id: string; name: string; description?: string; type: string; published: boolean };
type PostingList = { items: Posting[] };
type EntityKind = "jobs" | "modules" | "candidate" | "company" | "interviewer";
type Profile = Record<string, string | number | boolean | null | undefined>;
type PendingMutation = {
  path: string;
  method: "POST" | "PUT" | "PATCH";
  body: unknown;
  title: string;
  description: string;
  confirmLabel: string;
  success: string;
  reset?: "posting" | "module" | "editing";
};

export function SystemEntities() {
  const [kind, setKind] = useState<EntityKind>("jobs");
  const targetType = kind === "candidate" ? "candidate" : kind === "interviewer" ? "interviewer" : "company";
  const [accountSearch, setAccountSearch] = useState("");
  const accounts = useApiResource<ManagedAccountPage>(`/v1/admin/accounts?accountType=${targetType}&limit=100&offset=0${accountSearch.trim() ? `&search=${encodeURIComponent(accountSearch.trim())}` : ""}`);
  const accountTargets = accounts.data?.data ?? [];
  const [companyId, setCompanyId] = useState("");
  const matchingTargets = accountTargets;
  const selectedAccount = matchingTargets.find((account) => account.id === companyId) ?? matchingTargets[0];
  const selectedAccountId = selectedAccount?.id ?? "";
  const selectedCompanyId = selectedAccount?.accountType === "company" ? selectedAccount.id : "";
  const [refresh, setRefresh] = useState(0);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<Error>();
  const [notice, setNotice] = useState("");
  const [title, setTitle] = useState("");
  const [seniority, setSeniority] = useState("");
  const [employment, setEmployment] = useState("full-time");
  const [workMode, setWorkMode] = useState("");
  const [amarat, setAmarat] = useState("");
  const [moduleName, setModuleName] = useState("");
  const [moduleType, setModuleType] = useState("coding");
  const [moduleDescription, setModuleDescription] = useState("");
  const [editingId, setEditingId] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<{ id: string; label: string } | null>(null);
  const [pendingMutation, setPendingMutation] = useState<PendingMutation | null>(null);

  const base = selectedCompanyId ? `/v1/admin/companies/${encodeURIComponent(selectedCompanyId)}` : null;
  const profilePath = selectedAccount
    ? `/v1/admin/${selectedAccount.accountType === "company" ? "companies" : selectedAccount.accountType === "interviewer" ? "interviewers" : "candidates"}/${encodeURIComponent(selectedAccount.id)}`
    : null;
  const profile = useApiResource<Profile>(kind === "candidate" || kind === "company" || kind === "interviewer" ? profilePath : null, String(refresh));
  const postings = useApiResource<PostingList>(
    kind === "jobs" && base ? `${base}/jobs` : null,
    String(refresh),
  );
  const modules = useApiResource<Module[]>(
    kind === "modules" && base ? `${base}/modules` : null,
    String(refresh),
  );
  const entityDetail = useApiResource<Record<string, unknown>>(
    editingId && base && (kind === "jobs" || kind === "modules")
      ? `${base}/${kind}/${encodeURIComponent(editingId)}`
      : null,
    String(refresh),
  );
  const rows: Array<{ id: string; label: string; detail: string; status: string }> =
    kind === "jobs"
      ? (postings.data?.items ?? []).map((item) => ({ id: item.id, label: item.title, detail: item.location || "Location not set", status: item.status || "draft" }))
      : kind === "modules"
        ? (modules.data ?? []).map((item) => ({ id: item.id, label: item.name, detail: item.type.replaceAll("_", " "), status: item.published ? "Published" : "Draft" }))
        : [];
  const loading = accounts.loading || (kind === "jobs" ? postings.loading : kind === "modules" ? modules.loading : profile.loading) || (!!editingId && entityDetail.loading);
  const error = accounts.error || (kind === "jobs" ? postings.error : kind === "modules" ? modules.error : profile.error) || entityDetail.error;

  async function createPosting(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!base) return;
    const form = new FormData(event.currentTarget);
    setPendingMutation({
      path: `${base}/jobs`, method: "POST",
      body: { title, seniority_level: seniority, employment_type: employment, work_mode: workMode, open_positions: Number(form.get("open_positions")), application_opening: new Date(String(form.get("application_opening"))).toISOString(), amarat: amarat.split("\n").map((skill) => skill.trim()).filter(Boolean).map((skill) => ({ title: skill })) },
      title: "Create this draft posting?", description: "The posting will be created as a draft for the selected company.", confirmLabel: "Create draft", success: "Draft posting created.", reset: "posting",
    });
  }

  async function createModule(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!base) return;
    setPendingMutation({
      path: `${base}/modules`, method: "POST", body: { name: moduleName, type: moduleType, description: moduleDescription },
      title: "Create this assessment module?", description: "The new module will be saved as an unpublished draft.", confirmLabel: "Create module", success: "Draft assessment module created.", reset: "module",
    });
  }

  async function saveEntity(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!base || !editingId || !entityDetail.data) return;
    const form = new FormData(event.currentTarget);
    let body: Record<string, unknown>;
    if (kind === "jobs") {
      const fields = ["description", "language", "currency", "location", "tags", "salary_min", "salary_max", "salary_visible", "max_applications", "minimum_years_of_experience", "application_opening", "application_deadline", "finalist_target", "requirements"];
      const oldAmarat = Array.isArray(entityDetail.data.amarat) ? entityDetail.data.amarat as Array<Record<string, unknown>> : [];
      const skills = String(form.get("amarat") ?? "").split("\n").map((skill) => skill.trim()).filter(Boolean);
      body = { title: String(form.get("title") ?? "").trim(), seniority_level: String(form.get("seniority_level") ?? "").trim(), employment_type: String(form.get("employment_type") ?? ""), work_mode: String(form.get("work_mode") ?? ""), open_positions: Number(form.get("open_positions")), amarat: skills.map((title) => ({ ...oldAmarat.find((skill) => skill.title === title), title })) };
      for (const field of fields) if (entityDetail.data[field] !== undefined) body[field] = entityDetail.data[field];
    } else {
      body = { name: String(form.get("name") ?? "").trim(), type: String(form.get("type") ?? ""), description: String(form.get("description") ?? "") };
      for (const field of ["behavioral", "active_minutes", "threshold", "minimum_tests_passed", "questions", "amarat", "rubric"]) if (entityDetail.data[field] !== undefined) body[field] = entityDetail.data[field];
    }
    setPendingMutation({
      path: `${base}/${kind}/${encodeURIComponent(editingId)}`, method: "PUT", body,
      title: `Save this ${kind === "jobs" ? "posting" : "module"}?`, description: "Review the changes before saving them to the selected company.", confirmLabel: "Save changes", success: `${kind === "jobs" ? "Posting" : "Module"} updated.`, reset: "editing",
    });
  }

  async function saveProfile(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!profilePath || !profile.data) return;
    const form = new FormData(event.currentTarget);
    const fields = kind === "company"
      ? ["legalName", "displayName", "description", "websiteLink", "logoUrl", "contactPhone", "contactEmail", "linkedinProfile"]
      : kind === "interviewer"
        ? ["name"]
        : ["name", "phoneNumber", "githubProfile", "linkedinProfile", "portfolioLink", "gender", "birthDate", "nationality", "address", "biography", "yearsOfExperience"];
    const body: Record<string, unknown> = {};
    for (const key of fields) {
      const value = String(form.get(key) ?? "").trim();
      if (kind === "company" && key !== "legalName") body[key] = value || null;
      else if (value !== "") body[key] = key === "yearsOfExperience" ? Number(value) : value;
    }
    if (kind === "candidate") body.available = form.get("available") === "on";
    setPendingMutation({
      path: profilePath, method: "PATCH", body,
      title: `Save this ${kind} profile?`, description: "Review the profile changes before saving.", confirmLabel: "Save profile", success: "Profile updated.",
    });
  }

  async function confirmPendingMutation() {
    if (!pendingMutation) return;
    setBusy(true);
    try {
      await apiRequest(pendingMutation.path, { method: pendingMutation.method, body: pendingMutation.body });
      setNotice(pendingMutation.success);
      if (pendingMutation.reset === "posting") {
        setTitle("");
        setSeniority("");
        setAmarat("");
      } else if (pendingMutation.reset === "module") {
        setModuleName("");
        setModuleDescription("");
      } else if (pendingMutation.reset === "editing") setEditingId("");
      setRefresh((value) => value + 1);
      setPendingMutation(null);
    } catch (cause) {
      throw cause instanceof Error ? cause : new Error("Could not save the changes.");
    } finally {
      setBusy(false);
    }
  }

  async function deleteEntity(id: string) {
    if (!base) return;
    setBusy(true);
    setActionError(undefined);
    setNotice("");
    try {
      await apiRequest(`${base}/${kind}/${encodeURIComponent(id)}`, { method: "DELETE" });
      setNotice(`${kind === "jobs" ? "Posting" : "Module"} deleted.`);
      setRefresh((value) => value + 1);
    } catch (cause) {
      setActionError(cause instanceof Error ? cause : new Error("Could not delete the entity."));
      throw (cause instanceof Error ? cause : new Error("Could not delete the entity."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <ProductHeading title="System entities" description="System administration · Manage candidate and company records" gradient compact artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }} />
      <p className={styles.intro}>Choose a profile to review it, or select a company to manage its job postings and assessment modules.</p>
      <ApiFeedback error={actionError} />
      <ApiFeedback error={error} retry={() => { accounts.reload(); postings.reload(); modules.reload(); entityDetail.reload(); profile.reload(); }} />
      {notice && <p role="status" className={styles.notice}>{notice}</p>}
      <div className={styles.controls}>
        <label>{kind === "candidate" ? "Candidate" : kind === "interviewer" ? "Interviewer" : "Company"}
        <select value={selectedAccountId} onChange={(event) => { setCompanyId(event.target.value); setEditingId(""); }}>
            <option value="">Select an account</option>
            {matchingTargets.map((account) => <option key={account.id} value={account.id}>{account.name}</option>)}
          </select>
        </label>
        <label>Entity type
          <select value={kind} onChange={(event) => { setKind(event.target.value as EntityKind); setEditingId(""); setCompanyId(""); }}>
            <option value="candidate">Candidate profile</option>
            <option value="company">Company profile</option>
            <option value="interviewer">Interviewer profile</option>
            <option value="jobs">Job postings</option>
            <option value="modules">Assessment modules</option>
          </select>
        </label>
      </div>
      <label className={styles.search}>Search accounts by name or email<input value={accountSearch} onChange={(event) => { setAccountSearch(event.target.value); setCompanyId(""); setEditingId(""); }} placeholder="Name or email" /></label>
      {!accounts.loading && !accounts.error && matchingTargets.length === 0 && <EmptyState title={`No ${targetType} accounts found`} description={`${targetType === "candidate" ? "Candidate" : "Company"} accounts will appear here when available.`} />}
      <BusyState loading={loading} />
      {selectedCompanyId && (kind === "jobs" || kind === "modules") && !loading && !error && rows.length === 0 && <EmptyState title={`No ${kind === "jobs" ? "job postings" : "assessment modules"}`} description="This company has no entities of this type yet." />}
      {selectedCompanyId && (kind === "jobs" || kind === "modules") && rows.length > 0 && (
        <section className={styles.panel} aria-label={kind === "jobs" ? "Job postings" : "Assessment modules"}>
          <ul className={styles.list}>
            {rows.map((row) => <li key={row.id}>
              <div><strong>{row.label}</strong><span>{row.detail} · {row.status.replaceAll("_", " ")}</span></div>
              <button type="button" disabled={busy} onClick={() => setEditingId(row.id)}>Edit</button>
              <button type="button" disabled={busy} onClick={() => setDeleteTarget({ id: row.id, label: row.label })}>Delete</button>
            </li>)}
          </ul>
        </section>
      )}
      {selectedCompanyId && kind === "jobs" && <form className={styles.panel} onSubmit={createPosting}>
        <h2>Create a draft posting</h2>
        <label>Job title<input required value={title} onChange={(event) => setTitle(event.target.value)} /></label>
        <label>Seniority level<input required value={seniority} onChange={(event) => setSeniority(event.target.value)} /></label>
        <label>Required skills, one per line<textarea required value={amarat} onChange={(event) => setAmarat(event.target.value)} /></label>
        <label>Employment type<select required value={employment} onChange={(event) => setEmployment(event.target.value)}>{employmentOptions.map(({ code, label }) => <option key={code} value={code}>{label}</option>)}</select></label>
        <label>Work mode<select required value={workMode} onChange={(event) => setWorkMode(event.target.value)}><option value="" disabled>Select a work mode</option><option value="onsite">On-site</option><option value="hybrid">Hybrid</option><option value="remote">Remote</option></select></label>
        <label>Open positions<input name="open_positions" type="number" min="1" max="2147483647" required /></label>
        <label>Application start date<input name="application_opening" type="datetime-local" required /></label>
        <button type="submit" disabled={busy || !title.trim() || !seniority.trim() || !amarat.trim()}>Create draft</button>
      </form>}
      {selectedCompanyId && kind === "modules" && <form className={styles.panel} onSubmit={createModule}>
        <h2>Create a draft assessment module</h2>
        <label>Module name<input required value={moduleName} onChange={(event) => setModuleName(event.target.value)} /></label>
        <label>Module type<select value={moduleType} onChange={(event) => setModuleType(event.target.value)}><option value="coding">Coding</option><option value="programming_language">Programming language</option><option value="behavioral">Behavioral</option><option value="recorded_video">Recorded video</option></select></label>
        <label>Description<textarea value={moduleDescription} onChange={(event) => setModuleDescription(event.target.value)} /></label>
        <button type="submit" disabled={busy || !moduleName.trim()}>Create module</button>
      </form>}
      {editingId && entityDetail.data && (kind === "jobs" || kind === "modules") && <form key={`${kind}-${editingId}`} className={styles.panel} onSubmit={saveEntity}>
        <h2>Edit {kind === "jobs" ? "job posting" : "assessment module"}</h2>
        {kind === "jobs" ? <>
          <label>Job title<input name="title" required defaultValue={String(entityDetail.data.title ?? "")} /></label>
          <label>Seniority level<input name="seniority_level" required defaultValue={String(entityDetail.data.seniority_level ?? "")} /></label>
          <label>Required skills, one per line<textarea name="amarat" required defaultValue={Array.isArray(entityDetail.data.amarat) ? entityDetail.data.amarat.map((skill) => String((skill as { title?: string }).title ?? "")).join("\n") : ""} /></label>
          <label>Employment type<select name="employment_type" required defaultValue={employmentChoice(String(entityDetail.data.employment_type ?? ""))}><option value="" disabled>Select an option</option>{employmentOptions.map(({ code, label }) => <option key={code} value={code}>{label}</option>)}</select></label>
          <label>Work mode<select name="work_mode" required defaultValue={String(entityDetail.data.work_mode ?? "")}><option value="" disabled>Select a work mode</option><option value="onsite">On-site</option><option value="hybrid">Hybrid</option><option value="remote">Remote</option></select></label>
          <label>Open positions<input name="open_positions" type="number" min="1" max="2147483647" required defaultValue={entityDetail.data.open_positions == null ? "" : Number(entityDetail.data.open_positions)} /></label>
        </> : <>
          <label>Module name<input name="name" required defaultValue={String(entityDetail.data.name ?? "")} /></label>
          <label>Module type<select name="type" defaultValue={String(entityDetail.data.type ?? "coding")}><option value="coding">Coding</option><option value="programming_language">Programming language</option><option value="behavioral">Behavioral</option><option value="recorded_video">Recorded video</option></select></label>
          <label>Description<textarea name="description" defaultValue={String(entityDetail.data.description ?? "")} /></label>
        </>}
        <button type="submit" disabled={busy}>Save changes</button>
        <button type="button" disabled={busy} onClick={() => setEditingId("")}>Cancel</button>
      </form>}
      {(kind === "candidate" || kind === "company" || kind === "interviewer") && profile.data && <form key={`${kind}-${selectedAccountId}`} className={styles.panel} onSubmit={saveProfile}>
        <h2>Edit {kind} profile</h2>
        {(kind === "company" ? ["legalName", "displayName", "description", "websiteLink", "logoUrl", "contactPhone", "contactEmail", "linkedinProfile"] : kind === "interviewer" ? ["name"] : ["name", "phoneNumber", "githubProfile", "linkedinProfile", "portfolioLink", "gender", "birthDate", "nationality", "address", "biography", "yearsOfExperience"]).map((field) => <label key={field}>{field.replaceAll(/[A-Z]/g, (letter) => ` ${letter.toLowerCase()}`).replace(/^./, (letter) => letter.toUpperCase())}{field === "description" || field === "biography" || field === "address" ? <textarea name={field} defaultValue={String(profile.data?.[field] ?? "")} /> : <input name={field} type={field === "birthDate" ? "date" : field === "yearsOfExperience" ? "number" : field.toLowerCase().includes("email") ? "email" : "text"} defaultValue={String(profile.data?.[field] ?? "")} />}</label>)}
        {kind === "candidate" && <label className={styles.checkbox}>Available<input name="available" type="checkbox" defaultChecked={profile.data.available === true} /></label>}
        <button type="submit" disabled={busy}>Save profile</button>
      </form>}
      {deleteTarget && <ConfirmDialog
        title={`Delete “${deleteTarget.label}”?`}
        description={kind === "jobs" ? "This soft-deletes the selected posting and preserves related records." : "Only an unused unpublished module can be deleted. Published or referenced modules cannot be removed."}
        confirmLabel="Delete"
        intent="danger"
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => deleteEntity(deleteTarget.id)}
      />}
      {pendingMutation && <ConfirmDialog
        title={pendingMutation.title}
        description={pendingMutation.description}
        confirmLabel={pendingMutation.confirmLabel}
        intent="success"
        onClose={() => setPendingMutation(null)}
        onConfirm={confirmPendingMutation}
      />}
      <WorkspaceFooter />
    </>
  );
}
