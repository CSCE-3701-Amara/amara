"use client";

import { CandidateDocuments } from "@/features/auth/components/candidate-documents";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { Brand } from "@/shared/ui/brand";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as s,
} from "@/shared/ui/workspace";
import styles from "./profile-sharing.module.css";

type SharedCandidateProfile = {
  name: string;
  biography?: string;
  yearsOfExperience?: number;
  githubProfile?: string;
  linkedinProfile?: string;
  portfolioLink?: string;
};

export function SharedCandidateProfileScreen({ token }: { token: string }) {
  const { data, error, loading, reload } = useApiResource<SharedCandidateProfile>(
    `/v1/candidates/shared/${resourceId(token)}`,
  );

  const links = [
    { label: "GitHub", url: data?.githubProfile },
    { label: "LinkedIn", url: data?.linkedinProfile },
    { label: "Portfolio", url: data?.portfolioLink },
  ].filter(({ url }) => url && /^https?:\/\//i.test(url));

  return (
    <main className={styles.sharedProfile}>
      <Brand />
      <BusyState loading={loading} />
      {error?.status === 404 ? (
        <h1>This shared profile is unavailable</h1>
      ) : (
        <ApiFeedback error={error} retry={reload} />
      )}
      {data && (
        <article className={s.card}>
          <h1>{data.name}</h1>
          {data.yearsOfExperience !== undefined && (
            <p>
              {data.yearsOfExperience}{" "}
              {data.yearsOfExperience === 1 ? "year" : "years"} of experience
            </p>
          )}
          {data.biography && <p className={styles.biography}>{data.biography}</p>}
          {links.length > 0 && (
            <ul className={styles.links} aria-label="Professional links">
              {links.map(({ label, url }) => (
                <li key={label}>
                  <a href={url} rel="noreferrer">
                    {label}
                  </a>
                </li>
              ))}
            </ul>
          )}
          <CandidateDocuments shareToken={token} />
        </article>
      )}
    </main>
  );
}
