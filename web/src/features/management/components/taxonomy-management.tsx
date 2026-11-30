"use client";

import { useRef, useState, type FormEvent } from "react";
import {
  adminTaxonomyPath,
  createTaxonomyValue,
  renameTaxonomyValue,
  retireTaxonomyValue,
} from "@/features/job/api/job.api";
import type {
  TaxonomyKind,
  TaxonomyList,
  TaxonomyValue,
} from "@/features/job/types/job.types";
import e from "@/shared/ui/editor.module.css";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ConfirmDialog,
  ProductHeading,
  StatusBadge,
  WorkspaceFooter,
} from "@/shared/ui/product-ui";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";

type Change =
  | { action: "add"; code: string; label: string }
  | { action: "rename"; id: string; label: string }
  | { action: "retire"; value: TaxonomyValue };

function TaxonomyValues({ kind }: { kind: TaxonomyKind }) {
  const values = useApiResource<TaxonomyList>(adminTaxonomyPath(kind));
  const form = useRef<HTMLFormElement>(null);
  const [editing, setEditing] = useState<TaxonomyValue>();
  const [change, setChange] = useState<Change>();
  const [message, setMessage] = useState("");

  function prepareChange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    const label = String(fields.get("label") ?? "").trim();
    const code = String(fields.get("code") ?? "").trim();
    if (label && (editing || code)) {
      setChange(
        editing
          ? { action: "rename", id: editing.id, label }
          : { action: "add", code, label },
      );
    }
  }

  async function save() {
    if (!change) return;
    switch (change.action) {
      case "add":
        await createTaxonomyValue(kind, { code: change.code, label: change.label });
        setMessage("Value added.");
        break;
      case "rename":
        await renameTaxonomyValue(kind, change.id, change.label);
        setMessage("Label updated.");
        break;
      case "retire":
        await retireTaxonomyValue(kind, change.value.id);
        setMessage("Value retired.");
    }
    form.current?.reset();
    setEditing(undefined);
    values.reload();
  }

  return (
    <>
      <BusyState loading={values.loading} />
      <ApiFeedback error={values.error} retry={values.reload} />
      {message && <p className={s.success} role="status">{message}</p>}
      {values.data && (
        <>
          <div className={e.tableWrap}>
            <table className={e.table}>
              <thead>
                <tr>
                  <th scope="col">Label</th>
                  <th scope="col">Code</th>
                  <th scope="col">Status</th>
                  <th scope="col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {values.data.values.map((value) => (
                  <tr key={value.id}>
                    <td>{value.label}</td>
                    <td>{value.code}</td>
                    <td>
                      <StatusBadge tone={value.retiredAt ? "neutral" : "success"}>
                        {value.retiredAt ? "Retired" : "Active"}
                      </StatusBadge>
                    </td>
                    <td>
                      <div className={s.actions}>
                        <button
                          type="button"
                          onClick={() => setEditing(value)}
                          aria-label={`Rename ${value.label}`}
                        >
                          Rename
                        </button>
                        {!value.retiredAt && (
                          <button
                            type="button"
                            onClick={() => setChange({ action: "retire", value })}
                            aria-label={`Retire ${value.label}`}
                          >
                            Retire
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
                {values.data.values.length === 0 && <tr><td colSpan={4}>No values yet.</td></tr>}
              </tbody>
            </table>
          </div>
          <form
            className={s.form}
            key={editing?.id ?? "new"}
            onSubmit={prepareChange}
            ref={form}
          >
            <h2>{editing ? `Rename ${editing.label}` : "Add value"}</h2>
            {!editing && (
              <label className={s.field}>
                Code
                <input name="code" required maxLength={128} pattern={String.raw`.*\S.*`} />
              </label>
            )}
            <label className={s.field}>
              Label
              <input
                name="label"
                required
                maxLength={128}
                pattern={String.raw`.*\S.*`}
                defaultValue={editing?.label}
              />
            </label>
            <div className={s.actions}>
              <button className={s.primary} type="submit">{editing ? "Save label" : "Add value"}</button>
              {editing && <button type="button" onClick={() => setEditing(undefined)}>Cancel</button>}
            </div>
          </form>
        </>
      )}
      {change && (
        <ConfirmDialog
          title={change.action === "retire" ? `Retire ${change.value.label}?` : change.action === "add" ? "Add value?" : "Save label?"}
          description={change.action === "retire"
            ? "This removes the option from new posting selections and preserves its use on existing postings."
            : `Save “${change.label}” to this taxonomy.`}
          confirmLabel={change.action === "retire" ? "Retire value" : "Confirm"}
          onConfirm={save}
          onClose={() => setChange(undefined)}
        />
      )}
    </>
  );
}

export function TaxonomyManagement() {
  const [kind, setKind] = useState<TaxonomyKind>("job-grades");
  return (
    <>
      <ProductHeading
        title="Taxonomies"
        description="Manage the job grades and types available when creating postings."
        gradient
        compact
        artwork={{ src: "/figma/admin.svg", width: 200.16, height: 138.96 }}
      />
      <section className={e.section}>
        <div className={s.form}>
          <label className={s.field}>
            Taxonomy
            <select value={kind} onChange={(event) => setKind(event.target.value === "job-types" ? "job-types" : "job-grades")}>
              <option value="job-grades">Job grades</option>
              <option value="job-types">Job types</option>
            </select>
          </label>
        </div>
        <TaxonomyValues key={kind} kind={kind} />
      </section>
      <WorkspaceFooter />
    </>
  );
}
