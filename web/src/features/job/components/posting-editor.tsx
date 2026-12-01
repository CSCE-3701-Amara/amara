"use client";
import { toDateTimeLocal } from "@/shared/lib/date-time";
import { toError } from "@/shared/lib/errors";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { PostingPreview } from "./posting-preview";
import { useRouter } from "next/navigation";
import { useCallback, useId, useRef, useState, type FormEvent } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { useUnsavedChanges } from "@/shared/lib/use-unsaved-changes";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import { ConfirmDialog, ProductHeading } from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import {
  activeTaxonomyPath,
  createPosting,
  updatePosting,
  transitionPosting,
  deletePosting,
} from "../api/job.api";
import type { Posting, PostingInput, TaxonomyList, TaxonomyValue } from "../types/job.types";

function TaxonomyOptions({ values, current }: { values: TaxonomyValue[]; current?: string }) {
  return (
    <>
      <option value="" disabled>Select an option</option>
      {current && !values.some(({ code }) => current === code) && (
        <option value={current}>{current} (current)</option>
      )}
      {values.map(({ code, label }) => <option key={code} value={code}>{label}</option>)}
    </>
  );
}

function PostingForm({
  initial,
  onSaved,
  onDirtyChange,
}: {
  initial?: Posting;
  onSaved?: () => void;
  onDirtyChange?: (dirty: boolean) => void;
}) {
  const router = useRouter();
  const grades = useApiResource<TaxonomyList>(activeTaxonomyPath("job-grades"));
  const types = useApiResource<TaxonomyList>(activeTaxonomyPath("job-types"));
  const [grade, setGrade] = useState(initial?.seniority_level ?? "");
  const [employmentType, setEmploymentType] = useState(initial?.employment_type ?? "");
  const taxonomyLoading = grades.loading || types.loading;
  const taxonomyReady = !!grades.data && !!types.data;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error>();
  const [message, setMessage] = useState("");
  const pending = useRef(false);
  const errorId = useId();
  const skillsHelpId = useId();
  const [invalidField, setInvalidField] = useState("");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending.current || !taxonomyReady) return;
    const data = new FormData(event.currentTarget);
    const text = (name: string) => String(data.get(name) || "").trim();
    const number = (name: string) =>
      text(name) === "" ? null : Number(text(name));
    const date = (name: string) =>
      text(name) ? new Date(text(name)).toISOString() : null;
    const lines = (name: string) =>
      text(name)
        .split("\n")
        .map((line) => line.trim())
        .filter(Boolean);
    const body: PostingInput = {
      title: text("title"),
      description: text("description") || null,
      seniority_level: text("seniority_level"),
      employment_type: text("employment_type"),
      work_mode: text("work_mode") as PostingInput["work_mode"],
      language: text("language") || null,
      location: text("location") || null,
      tags: lines("tags"),
      currency: text("currency") || null,
      salary_min: number("salary_min"),
      salary_max: number("salary_max"),
      salary_visible: data.has("salary_visible"),
      open_positions: number("open_positions"),
      max_applications: number("max_applications"),
      minimum_years_of_experience: number("minimum_years_of_experience"),
      finalist_target: number("finalist_target"),
      application_opening: date("application_opening"),
      application_deadline: date("application_deadline"),
      requirements: [
        ...lines("nice_to_have").map((value) => ({
          text: value,
          requirement_type: "nice_to_have" as const,
        })),
      ],
      amarat: lines("amarat").map((title) => ({
        title,
        description: initial?.amarat.find((item) => item.title === title)
          ?.description,
      })),
    };
    setError(undefined);
    setInvalidField("");
    setMessage("");
    if (
      body.salary_min !== null &&
      body.salary_max !== null &&
      body.salary_min! > body.salary_max!
    ) {
      setError(new Error("Minimum salary cannot exceed maximum salary."));
      setInvalidField("salary_max");
      event.currentTarget
        .querySelector<HTMLInputElement>('[name="salary_max"]')
        ?.focus();
      return;
    }
    if (
      body.application_opening &&
      body.application_deadline &&
      body.application_deadline <= body.application_opening
    ) {
      setInvalidField("application_deadline");
      event.currentTarget
        .querySelector<HTMLInputElement>('[name="application_deadline"]')
        ?.focus();
      setError(
        new Error("The application deadline must be after the opening time."),
      );
      return;
    }
    if (!initial && !body.application_opening) {
      setInvalidField("application_opening");
      event.currentTarget
        .querySelector<HTMLInputElement>('[name="application_opening"]')
        ?.focus();
      setError(new Error("Choose an application start date."));
      return;
    }
    if (!body.title || !body.seniority_level) {
      setError(
        new Error(
          "Enter a title and seniority level.",
        ),
      );
      return;
    }
    if ((body.tags?.length ?? 0) > 10) {
      setInvalidField("tags");
      setError(new Error("A posting can have at most 10 tags."));
      event.currentTarget
        .querySelector<HTMLTextAreaElement>('[name="tags"]')
        ?.focus();
      return;
    }
    pending.current = true;
    setBusy(true);
    try {
      const saved = initial
        ? await updatePosting(initial.id, body)
        : await createPosting(body);
      if (!initial) router.push(`/employer/jobs/${resourceId(saved.id)}`);
      else {
        setMessage("Posting saved.");
        onDirtyChange?.(false);
        onSaved?.();
      }
    } catch (cause) {
      setError(toError(cause));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  return (
    <form
      onSubmit={submit}
      onChange={() => {
        setMessage("");
        onDirtyChange?.(true);
      }}
      className={`${e.section} ${s.form}`}
      aria-busy={busy}
    >
      <p>
        Title, seniority level, employment type, and application start date are
        required.
      </p>
      <h2>Role details</h2>
      <label className={e.field}>
        Job title
        <input name="title" required defaultValue={initial?.title} />
      </label>
      <label className={e.field}>
        Description
        <textarea
          name="description"
          defaultValue={initial?.description ?? ""}
        />
      </label>
      <div className={e.grid}>
        <label className={e.field}>
          Seniority level
          <select
            name="seniority_level"
            required
            disabled={!grades.data}
            value={grade}
            onChange={(event) => setGrade(event.target.value)}
          >
            <TaxonomyOptions values={grades.data?.values ?? []} current={initial?.seniority_level} />
          </select>
        </label>
        <label className={e.field}>
          Employment type
          <select
            name="employment_type"
            required
            disabled={!types.data}
            value={employmentType}
            onChange={(event) => setEmploymentType(event.target.value)}
          >
            <TaxonomyOptions values={types.data?.values ?? []} current={initial?.employment_type} />
          </select>
        </label>
        <label className={e.field}>
          Work mode
          <select name="work_mode" defaultValue={initial?.work_mode ?? ""}>
            <option value="">Unspecified</option>
            <option value="onsite">On-site</option>
            <option value="hybrid">Hybrid</option>
            <option value="remote">Remote</option>
          </select>
        </label>
        <label className={e.field}>
          Location
          <input name="location" defaultValue={initial?.location ?? ""} />
        </label>
        <label className={e.field}>
          Language
          <input name="language" defaultValue={initial?.language ?? ""} />
        </label>
        <label className={e.field}>
          Currency
          <input name="currency" defaultValue={initial?.currency ?? ""} />
        </label>
        {(
          [
            ["salary_min", "Minimum salary", 0],
            ["salary_max", "Maximum salary", 0],
            ["open_positions", "Open positions", 1],
            ["minimum_years_of_experience", "Minimum years of experience", 0],
            ["max_applications", "Application limit", 1],
            ["finalist_target", "Finalist target (optional)", 1],
          ] as const
        ).map(([name, label, min]) => (
          <label key={name} className={e.field}>
            {label}
            <input
              name={name}
              aria-invalid={invalidField === name || undefined}
              aria-describedby={invalidField === name ? errorId : undefined}
              type="number"
              min={min}
              max="2147483647"
              defaultValue={initial?.[name] ?? ""}
            />
            {name === "finalist_target" && (
              <small>Used to plan score thresholds in the pipeline dashboard.</small>
            )}
          </label>
        ))}
        <label className={e.field}>
          Application start date
          <input
            name="application_opening"
            type="datetime-local"
            required={!initial}
            aria-invalid={invalidField === "application_opening" || undefined}
            aria-describedby={
              invalidField === "application_opening" ? errorId : undefined
            }
            defaultValue={toDateTimeLocal(initial?.application_opening)}
          />
        </label>
        <label className={e.field}>
          Application deadline
          <input
            name="application_deadline"
            aria-invalid={invalidField === "application_deadline" || undefined}
            aria-describedby={
              invalidField === "application_deadline" ? errorId : undefined
            }
            type="datetime-local"
            defaultValue={toDateTimeLocal(initial?.application_deadline)}
          />
        </label>
      </div>
      <p>The minimum years of experience is the automatic Must-have criterion. It locks after the first application.</p>
      <label className={s.check}>
        <input
          name="salary_visible"
          type="checkbox"
          defaultChecked={initial?.salary_visible ?? false}
        />
        Show salary to candidates
      </label>
      <label className={e.field}>
        Amarat (optional), one per line
        <textarea
          name="amarat"
          aria-describedby={skillsHelpId}
          defaultValue={initial?.amarat.map((item) => item.title).join("\n")}
          placeholder={"React\nTypeScript"}
        />
        <span id={skillsHelpId} className={s.muted}>
          A skill must match by name, regardless of capitalization, to pass
          automatic screening.
        </span>
      </label>
      <label className={e.field}>
        Tags (up to 10, one per line)
        <textarea
          name="tags"
          aria-invalid={invalidField === "tags" || undefined}
          aria-describedby={invalidField === "tags" ? errorId : undefined}
          defaultValue={initial?.tags?.join("\n")}
          placeholder={"FinTech\nEntry level"}
        />
      </label>
      <div className={e.grid}>
        <label className={e.field}>
          Additional criteria for manual review, one per line
          <textarea
            name="nice_to_have"
            defaultValue={initial?.requirements
              .map((item) => item.text)
              .join("\n")}
          />
        </label>
      </div>
      {invalidField && error ? (
        <p id={errorId} className={s.error} role="alert">
          {error.message}
        </p>
      ) : (
        <ApiFeedback error={error} />
      )}
      {message && (
        <p className={s.success} role="status">
          {message}
        </p>
      )}
      <BusyState loading={taxonomyLoading} />
      <ApiFeedback error={grades.error} retry={grades.reload} />
      <ApiFeedback error={types.error} retry={types.reload} />
      <button type="submit" className={s.primary} disabled={busy || !taxonomyReady}>
        {busy ? "Saving…" : initial ? "Save posting" : "Create draft"}
      </button>
    </form>
  );
}
function PostingActions({
  posting,
  reload,
  unsaved,
}: {
  posting: Posting;
  reload: () => void;
  /** The form has edits that are not saved yet. */
  unsaved: boolean;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error>();
  const [confirm, setConfirm] = useState<
    "publish" | "republish" | "archive" | "delete"
  >();
  const router = useRouter();
  async function act(action: "publish" | "republish" | "archive" | "delete") {
    if (busy) return;
    setBusy(true);
    setError(undefined);
    try {
      if (action === "delete") {
        await deletePosting(posting.id);
        router.push("/employer/jobs");
      } else {
        await transitionPosting(posting.id, action);
        reload();
      }
    } catch (cause) {
      setError(toError(cause));
      throw cause;
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className={s.actions}>
        {posting.status !== "published" && (
          <button
            className={s.primary}
            disabled={busy || unsaved}
            onClick={() =>
              setConfirm(
                posting.status === "archived" ? "republish" : "publish",
              )
            }
          >
            {posting.status === "archived"
              ? "Republish posting"
              : "Publish posting"}
          </button>
        )}
        {posting.status === "published" && (
          <button
            disabled={busy || unsaved}
            onClick={() => setConfirm("archive")}
          >
            Archive posting
          </button>
        )}
        <button
          className={s.danger}
          disabled={busy}
          onClick={() => setConfirm("delete")}
        >
          Delete posting
        </button>
      </div>
      {unsaved && (
        <p className={e.note} role="status">
          Save your changes before publishing or archiving. Publishing uses the
          saved posting.
        </p>
      )}
      <ApiFeedback error={error} />
      {confirm && (
        <ConfirmDialog
          title={`${confirm[0].toUpperCase() + confirm.slice(1)} this posting?`}
          description={`Review “${posting.title}” before continuing. This changes the posting’s availability to candidates.`}
          confirmLabel={confirm === "delete" ? "Delete posting" : "Confirm"}
          intent={confirm === "delete" ? "danger" : "warning"}
          onClose={() => setConfirm(undefined)}
          onConfirm={async () => {
            await act(confirm);
            setConfirm(undefined);
          }}
        />
      )}
    </>
  );
}
export function PostingEditor({ id }: { id?: string }) {
  const params = useSearchParams();
  const posting = useApiResource<Posting>(
    id ? `/v1/jobs/${resourceId(id)}` : null,
  );
  const [unsaved, setUnsaved] = useState(false);
  const [formRevision, setFormRevision] = useState(0);
  const discardEdits = useCallback(() => {
    setUnsaved(false);
    setFormRevision((revision) => revision + 1);
  }, []);
  useUnsavedChanges(unsaved, discardEdits);
  // Keep showing the last loaded posting while it reloads after a save or a
  // status change; unmounting the form would discard what the user typed.
  const [lastPosting, setLastPosting] = useState<Posting>();
  if (posting.data && posting.data !== lastPosting)
    setLastPosting(posting.data);
  const current =
    posting.data ?? (lastPosting?.id === id ? lastPosting : undefined);
  if (id && params.get("state") === "publication-review")
    return <PostingPreview id={id} review />;
  return (
    <>
      <ProductHeading
        title={id ? "Edit job posting" : "Create job posting"}
        description={
          current
            ? `${current.title} · ${current.status}`
            : "Build a clear role and choose the skills you need."
        }
        className={e.titleBanner}
      />
      <BusyState loading={posting.loading} />
      <ApiFeedback error={posting.error} retry={posting.reload} />
      {(!id || current) && (
        <PostingForm
          key={`${current?.id || "new"}:${formRevision}`}
          initial={current}
          onSaved={posting.reload}
          onDirtyChange={setUnsaved}
        />
      )}
      {id && (
        <div className={e.actions}>
          <Link href={`/employer/jobs/${resourceId(id)}/preview`}>Preview</Link>
          <Link
            href={`/employer/jobs/${resourceId(id)}?state=publication-review`}
          >
            Review publication
          </Link>
        </div>
      )}
      {current && (
        <PostingActions
          posting={current}
          reload={posting.reload}
          unsaved={unsaved}
        />
      )}
      <section className={e.section}>
        <h2>Hiring pipeline</h2>
        <p>Set up assessments and interviews in Pipeline studio.</p>
        <Link
          href={
            id ? `/employer/pipelines/${resourceId(id)}` : "/employer/pipelines"
          }
          className={s.button}
        >
          Open Pipeline studio
        </Link>
      </section>
    </>
  );
}
