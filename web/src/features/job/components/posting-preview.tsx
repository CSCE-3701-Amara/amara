"use client";
import Link from "next/link";
import { useState } from "react";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import {
  ConfirmDialog,
  ProductHeading,
  StatusBadge,
} from "@/shared/ui/product-ui";
import { transitionPosting } from "../api/job.api";
import type { Posting } from "../types/job.types";
import e from "@/shared/ui/editor.module.css";
export function PostingPreview({
  id,
  review = false,
}: {
  id: string;
  review?: boolean;
}) {
  const posting = useApiResource<
    Omit<Posting, "status" | "amarat"> & {
      status?: Posting["status"];
      amarat?: Posting["amarat"];
    }
  >(`/v1/jobs/${resourceId(id)}${review ? "" : "/preview"}`);
  const [confirm, setConfirm] = useState(false);
  return (
    <>
      <ProductHeading
        title={
          review
            ? "Ready to publish?"
            : posting.data?.title || "Job posting details"
        }
        description={posting.data?.title}
        className={`${e.titleBanner} ${e.previewBanner}`}
      />
      <BusyState loading={posting.loading} />
      <ApiFeedback error={posting.error} retry={posting.reload} />
      {posting.data && (
        <article className={e.panel}>
          <h2>{review ? "Posting summary" : posting.data.title}</h2>
          {posting.data.status && (
            <StatusBadge>{posting.data.status}</StatusBadge>
          )}
          <h3>
            {posting.data.seniority_level} · {posting.data.employment_type} ·{" "}
            {posting.data.work_mode === "onsite"
              ? "On-site"
              : posting.data.work_mode || "Work mode not specified"}{" "}
            · {posting.data.location}
          </h3>
          {!!posting.data.tags?.length && (
            <p>Tags: {posting.data.tags.join(", ")}</p>
          )}
          <p>{posting.data.description}</p>
          {(review || posting.data.salary_visible) && (
            <p>
              {posting.data.salary_min ?? "—"}–{posting.data.salary_max ?? "—"}{" "}
              {posting.data.currency} ·{" "}
              {posting.data.open_positions ?? "Unspecified"} openings
            </p>
          )}
          <h3>Amarat</h3>
          {(posting.data.minimum_years_of_experience ?? 0) > 0 && (
            <p>Minimum years of experience: {posting.data.minimum_years_of_experience}</p>
          )}
          <ul>
            {posting.data.amarat?.map((amara, index) => (
              <li key={amara.id || index}>
                {amara.title}
                {amara.description ? ` · ${amara.description}` : ""}
              </li>
            ))}
          </ul>
          <h3>Requirements</h3>
          <ul>
            {posting.data.requirements.map((requirement, index) => (
              <li key={requirement.id || index}>
                {requirement.text} ·{" "}
                {requirement.requirement_type.replaceAll("_", " ")}
              </li>
            ))}
          </ul>
          <p>
            Applications:{" "}
            {posting.data.application_opening
              ? new Date(posting.data.application_opening).toLocaleString()
              : "Open date unspecified"}{" "}
            –{" "}
            {posting.data.application_deadline
              ? new Date(posting.data.application_deadline).toLocaleString()
              : "No deadline specified"}
          </p>
          <p className={e.note}>
            This preview uses the saved posting. Save your changes before
            reviewing publication.
          </p>
          {posting.data.status === "archived" && (
            <p className={e.note} role="note">
              Archived postings are closed to new applications. If a company ban caused this archive, reinstating the company restores this posting and resumes its applications and assessment time. Interviews may need a new agreed slot; postings past their application deadline stay closed.
            </p>
          )}
          <div className={e.actions}>
            {review && posting.data.status !== "published" && (
              <button className={e.primary} onClick={() => setConfirm(true)}>
                Confirm publication
              </button>
            )}
            <Link href={`/employer/jobs/${resourceId(id)}`}>
              Back to editor
            </Link>
            <Link href={`/employer/jobs/${resourceId(id)}/applications`}>
              Applications
            </Link>
            <Link href={`/employer/jobs/${resourceId(id)}/finalists`}>
              Finalists
            </Link>
          </div>
        </article>
      )}
      {confirm && posting.data && (
        <ConfirmDialog
          title="Publish this posting?"
          description="Publishing makes the saved posting available to eligible candidates. The server checks all publication requirements."
          confirmLabel="Publish posting"
          onClose={() => setConfirm(false)}
          onConfirm={async () => {
            await transitionPosting(
              id,
              posting.data!.status === "archived" ? "republish" : "publish",
            );
            posting.reload();
            setConfirm(false);
          }}
        />
      )}
    </>
  );
}
