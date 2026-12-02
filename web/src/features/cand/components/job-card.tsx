import Link from "next/link";
import { queryString, resourceId } from "@/shared/lib/api-client";
import { workspaceStyles as s } from "@/shared/ui/workspace";
import type { FeedJob } from "../types/cand.types";
import styles from "./candidate.module.css";
export function salaryLabel(job: FeedJob) {
  if (
    !job.salary_visible ||
    (job.salary_min === null && job.salary_max === null)
  )
    return "Salary not disclosed";
  const format = new Intl.NumberFormat("en", {
    notation: "compact",
    maximumFractionDigits: 1,
  });
  return `${job.currency || ""} ${job.salary_min === null ? "—" : format.format(job.salary_min)}–${job.salary_max === null ? "—" : format.format(job.salary_max)}`.trim();
}
export function employmentLabel(value: string | null) {
  if (!value) return "Employment type not specified";
  return (
    value
      ?.replace("on-site ", "")
      .replace("remote ", "")
      .replace("full-time", "Full-time")
      .replace("part-time", "Part-time") +
      (value?.startsWith("remote")
        ? " · Remote"
        : value?.startsWith("on-site")
          ? " · On-site"
          : "") || "Employment type not specified"
  );
}
export function workModeLabel(value: string | null | undefined) {
  if (value === "onsite") return "On-site work mode";
  if (value === "hybrid") return "Hybrid";
  if (value === "remote") return "Remote work mode";
  return null;
}
export function JobCard({
  job,
  source,
}: {
  job: FeedJob;
  source?: "saved" | "following";
}) {
  const Heading = source ? "h2" : "h3";
  return (
    <article className={styles.jobCard} data-figma-node="363:584">
      <header>
        <Heading>{job.title}</Heading>
        <span>{job.location}</span>
      </header>
      <p className={styles.companyName}>
        {job.company_name || "Company profile unavailable"}
      </p>
      <p className={styles.salary}>{salaryLabel(job)}</p>
      {job.application_opening && (
        <p className={s.muted}>
          Applications open: <time dateTime={job.application_opening}>
            {new Date(job.application_opening).toLocaleString()}
          </time>
        </p>
      )}
      <div className={styles.jobTags}>
        <span>{employmentLabel(job.employment_type)}</span>
        {workModeLabel(job.work_mode) && <span>{workModeLabel(job.work_mode)}</span>}
        {job.seniority_level && <span>{job.seniority_level}</span>}
        {job.language && <span>{job.language}</span>}
        {job.tags?.map((tag) => <span key={tag}>{tag}</span>)}
      </div>
      <Link
        href={`/candidate/jobs/${resourceId(job.id)}${queryString({ title: job.title, source })}`}
        className={s.button}
      >
        View opportunity
      </Link>
    </article>
  );
}
