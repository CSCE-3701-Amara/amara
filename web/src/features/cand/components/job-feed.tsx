"use client";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useId, useState, type FormEvent } from "react";
import { queryString, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import type { FeedFilters, FeedJob, FeedPage } from "../types/cand.types";
import styles from "./candidate.module.css";
const employmentTypes = [
  "on-site full-time",
  "on-site part-time",
  "remote full-time",
  "remote part-time",
] as const;

function isEmploymentType(
  value: string | null,
): value is (typeof employmentTypes)[number] {
  return value !== null && employmentTypes.some((type) => type === value);
}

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
function readFilters(params: Pick<URLSearchParams, "get">): FeedFilters {
  const filters: FeedFilters = { limit: 20 };
  const title = params.get("title")?.trim();
  const location = params.get("location")?.trim();
  const language = params.get("language")?.trim();
  const currency = params.get("currency")?.trim();
  const seniority = params.get("seniority_level")?.trim();
  if (title) filters.title = title;
  if (location) filters.location = location;
  if (language) filters.language = language;
  if (currency) filters.currency = currency;
  if (seniority) filters.seniority_level = seniority;
  const employmentType = params.get("employment_type");
  if (isEmploymentType(employmentType))
    filters.employment_type = employmentType;
  for (const key of ["salary_min", "salary_max"] as const) {
    const raw = params.get(key);
    const value = raw === null || raw === "" ? undefined : Number(raw);
    if (value !== undefined && Number.isFinite(value) && value >= 0)
      filters[key] = value;
  }
  const cursor = params.get("cursor");
  if (cursor) filters.cursor = cursor;
  return filters;
}

function feedHref(path: string, filters: FeedFilters) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value !== undefined && value !== "") params.set(key, String(value));
  }
  const query = params.toString();
  return query ? `${path}?${query}` : path;
}

function feedPageKey(filters: FeedFilters) {
  const criteria = { ...filters };
  delete criteria.cursor;
  delete criteria.limit;
  return JSON.stringify([criteria, filters.cursor ?? null]);
}

function JobCard({ job }: { job: FeedJob }) {
  return (
    <article className={styles.jobCard} data-figma-node="363:584">
      <header>
        <h3>{job.title}</h3>
        <span>{job.location}</span>
      </header>
      {job.company_name && (
        <p className={styles.companyName}>{job.company_name}</p>
      )}
      {job.description?.trim() && (
        <p className={styles.jobDescription}>{job.description.trim()}</p>
      )}
      <p className={styles.salary}>{salaryLabel(job)}</p>
      <div className={styles.jobTags}>
        <span>{employmentLabel(job.employment_type)}</span>
        {job.seniority_level && <span>{job.seniority_level}</span>}
        {job.language && <span>{job.language}</span>}
      </div>
      <Link
        href={`/candidate/jobs/${resourceId(job.id)}${queryString({ title: job.title })}`}
        className={s.button}
      >
        View opportunity
      </Link>
    </article>
  );
}
/** Candidate feed uses only the registered candidate endpoint and its cursor. */
export function JobFeed() {
  const searchId = useId();
  const path = usePathname();
  const router = useRouter();
  const params = useSearchParams();
  const filter = readFilters(params);
  const [previousByPage, setPreviousByPage] = useState<
    Record<string, string | null>
  >({});
  const feed = useApiResource<FeedPage>(`/v1/jobs/feed${queryString(filter)}`);
  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const values = new FormData(event.currentTarget);
    const next: FeedFilters = {
      limit: 20,
      title: String(values.get("title") || "").trim(),
      location: String(values.get("location") || "").trim(),
      employment_type: String(
        values.get("employment_type") || "",
      ) as FeedFilters["employment_type"],
      language: String(values.get("language") || "").trim(),
      currency: String(values.get("currency") || "").trim(),
      seniority_level: String(values.get("seniority_level") || "").trim(),
    };
    for (const key of ["salary_min", "salary_max"] as const) {
      const raw = String(values.get(key) || "").trim();
      const value = raw ? Number(raw) : undefined;
      if (value !== undefined && Number.isFinite(value) && value >= 0)
        next[key] = value;
    }
    setPreviousByPage({});
    router.push(feedHref(path, next));
  }
  const previousPageKey = feedPageKey(filter);
  const hasPreviousPage = Object.hasOwn(previousByPage, previousPageKey);
  const hasFilters = Object.entries(filter).some(
    ([key, value]) =>
      key !== "limit" &&
      key !== "cursor" &&
      value !== undefined &&
      value !== "",
  );
  function goToPreviousPage() {
    const previous = previousByPage[previousPageKey];
    router.push(
      feedHref(path, { ...filter, cursor: previous || undefined }),
      { scroll: false },
    );
  }
  function goToNextPage() {
    const nextCursor = feed.data?.next_cursor;
    if (!nextCursor) return;
    const nextFilter = { ...filter, cursor: nextCursor };
    setPreviousByPage((previous) => ({
      ...previous,
      [feedPageKey(nextFilter)]: filter.cursor || null,
    }));
    router.push(feedHref(path, nextFilter), { scroll: false });
  }
  return (
    <section data-figma-node="363:495">
      <header className={styles.feedHeader}>
        <h1>Find your next opportunity</h1>
        <p>
          Explore open roles and find a position that matches your experience.
        </p>
      </header>
      <form key={params.toString()} onSubmit={search} aria-label="Filter roles">
        <label htmlFor={searchId} className={styles.searchLabel}>
          Search
        </label>
        <div className={styles.searchRow}>
          <input
            id={searchId}
            name="title"
            type="search"
            defaultValue={filter.title || ""}
            placeholder="Search job titles…"
          />
          <button className={s.primary} type="submit">
            Search jobs
          </button>
        </div>
        <div className={styles.feedLayout}>
          <aside className={styles.filterPanel} aria-label="Job filters">
            <div className={styles.filterHeading}>
              <h2>Filters</h2>
              {hasFilters && (
                <button
                  type="button"
                  className={styles.clearFilters}
                  onClick={() => {
                    setPreviousByPage({});
                    router.push(path);
                  }}
                >
                  Clear filters
                </button>
              )}
            </div>
            <label>
              Language
              <input
                name="language"
                defaultValue={filter.language || ""}
                placeholder="Any language"
              />
            </label>
            <label>
              Currency
              <input
                name="currency"
                defaultValue={filter.currency || ""}
                placeholder="Any currency"
              />
            </label>
            <label>
              Seniority level
              <input
                name="seniority_level"
                defaultValue={filter.seniority_level || ""}
                placeholder="Any level"
              />
            </label>
            <label>
              Employment type
              <select
                name="employment_type"
                defaultValue={filter.employment_type || ""}
              >
                <option value="">Any type</option>
                {employmentTypes.map((type) => (
                  <option key={type}>{type}</option>
                ))}
              </select>
            </label>
            <label>
              Location
              <input
                name="location"
                defaultValue={filter.location || ""}
                placeholder="City or remote"
              />
            </label>
            <label>
              Minimum salary
              <input
                name="salary_min"
                type="number"
                min="0"
                max="2147483647"
                defaultValue={filter.salary_min ?? ""}
                placeholder="No minimum"
              />
            </label>
            <label>
              Maximum salary
              <input
                name="salary_max"
                type="number"
                min="0"
                max="2147483647"
                defaultValue={filter.salary_max ?? ""}
                placeholder="No maximum"
              />
            </label>
          </aside>
          <div className={styles.results}>
            <BusyState loading={feed.loading} />
            <ApiFeedback error={feed.error} retry={feed.reload} />
            {feed.data && (
              <>
                <h2>Available roles</h2>
                <p className={styles.resultSummary} role="status">
                  Showing {feed.data.items.length}{" "}
                  {feed.data.items.length === 1 ? "role" : "roles"}
                  {feed.data.next_cursor
                    ? " on this page. More roles are available."
                    : "."}
                </p>
                <div className={styles.jobs}>
                  {feed.data.items.map((job) => (
                    <JobCard key={job.id} job={job} />
                  ))}
                </div>
                {!feed.data.items.length && (
                  <p role="status">
                    No roles match these filters. Try a different search.
                  </p>
                )}
                <div className={styles.pagination}>
                  {hasPreviousPage && (
                    <button
                      type="button"
                      onClick={goToPreviousPage}
                    >
                      Previous page
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={!feed.data.next_cursor}
                    onClick={goToNextPage}
                  >
                    Next page
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      </form>
    </section>
  );
}
