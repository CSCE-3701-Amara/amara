"use client";

import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import type { CandidateProfile } from "./profile";
import { CandidateCredentials } from "./credentials";
import styles from "./candidate.module.css";

export function DynamicResume() {
  const { data: profile, loading, error, reload } =
    useApiResource<CandidateProfile>("/v1/candidates/me");
  const links = [
    { label: "GitHub", url: profile?.githubProfile },
    { label: "LinkedIn", url: profile?.linkedinProfile },
    { label: "Portfolio", url: profile?.portfolioLink },
  ].filter(({ url }) => url && /^https?:\/\//.test(url));

  return (
    <section aria-labelledby="resume-heading">
      <h1 id="resume-heading">Dynamic resume</h1>
      <BusyState loading={loading} />
      <ApiFeedback error={error} retry={reload} />
      {profile && (
        <article className={styles.panel}>
          <h2>{profile.name}</h2>
          {profile.address && <p>{profile.address}</p>}
          {profile.biography && <p>{profile.biography}</p>}
          {profile.yearsOfExperience != null && (
            <p>{profile.yearsOfExperience} years of experience</p>
          )}
          {links.length > 0 && (
            <ul>
              {links.map(({ label, url }) => (
                <li key={label}>
                  <a href={url}>{label}</a>
                </li>
              ))}
            </ul>
          )}
          <CandidateCredentials showAmaraHeading />
        </article>
      )}
    </section>
  );
}
