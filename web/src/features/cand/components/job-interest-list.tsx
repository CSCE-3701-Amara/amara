"use client";

import { useState } from "react";
import Link from "next/link";
import { queryString, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ProductHeading } from "@/shared/ui/product-ui";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import type { FeedPage } from "../types/cand.types";
import { JobCard } from "./job-card";
import type { JobInterests } from "./job-interest-actions";
import styles from "./candidate.module.css";

const views = {
  saved: {
    title: "Saved jobs",
    description: "Revisit opportunities you’ve saved.",
    empty: "You don’t have any saved opportunities available to view.",
  },
  following: {
    title: "Followed companies",
    description: "Explore current opportunities from the companies you follow.",
    empty: "The companies you follow have no current opportunities.",
  },
};

export function JobInterestList({ source }: { source: keyof typeof views }) {
  const [pages, setPages] = useState<(string | undefined)[]>([undefined]);
  const cursor = pages.at(-1);
  const feed = useApiResource<FeedPage>(
    `/v1/jobs/${source}${queryString({ limit: 20, cursor })}`,
  );
  const view = views[source];
  const interests = useApiResource<JobInterests>(source === "following" ? "/v1/candidate/job-interests" : null);
  const nextCursor = feed.data?.next_cursor;
  return (
    <section>
      <ProductHeading title={view.title} description={view.description} />
      {source === "following" && (
        <>
          <BusyState loading={interests.loading} />
          <ApiFeedback error={interests.error} retry={interests.reload} />
          {!!interests.data?.followed_companies?.length && (
            <ul>
              {interests.data.followed_companies.map((company) => (
                <li key={company.id}>
                  <Link href={`/candidate/companies/${resourceId(company.id)}`}>{company.name}</Link>
                </li>
              ))}
            </ul>
          )}
          <h2>Current opportunities</h2>
        </>
      )}
      <BusyState loading={feed.loading} />
      <ApiFeedback error={feed.error} retry={feed.reload} />
      {feed.data && (
        <>
          {feed.data.items.length > 0 ? (
            <div className={styles.jobs}>
              {feed.data.items.map((job) => (
                <JobCard key={job.id} job={job} source={source} />
              ))}
            </div>
          ) : (
            <p role="status">{cursor ? "No more opportunities." : view.empty}</p>
          )}
          <div className={styles.pagination}>
            {pages.length > 1 && (
              <button type="button" onClick={() => setPages(pages.slice(0, -1))}>
                Previous page
              </button>
            )}
            {nextCursor && (
              <button
                type="button"
                onClick={() => setPages([...pages, nextCursor])}
              >
                Next page
              </button>
            )}
          </div>
        </>
      )}
    </section>
  );
}
