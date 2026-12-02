"use client";

import Link from "next/link";
import { CandidateDocuments } from "@/features/auth/components/candidate-documents";
import { resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";
import { ProductHeading, UnavailableNotice } from "@/shared/ui/product-ui";
import e from "@/shared/ui/editor.module.css";
import styles from "./application-candidate-profile.module.css";

type EmployerCandidateProfile = {
  anonymousIdentifier: string;
  candidateId?: string | null;
  name?: string | null;
  biography?: string | null;
  yearsOfExperience?: number | null;
  githubProfile?: string | null;
  linkedinProfile?: string | null;
  portfolioLink?: string | null;
  amarat: string[];
  identityHidden: boolean;
};

export function ApplicationCandidateProfile({
  applicationId,
}: {
  applicationId: string;
}) {
  const profile = useApiResource<EmployerCandidateProfile>(
    `/v1/companies/me/applications/${resourceId(applicationId)}/candidate-profile`,
  );
  const value = profile.data;

  return (
    <>
      <ProductHeading
        title={value?.name || `Candidate ${value?.anonymousIdentifier || "profile"}`}
        description="Application profile"
      />
      <BusyState loading={profile.loading} />
      {profile.error?.status === 404 ? (
        <UnavailableNotice>
          This profile is unavailable to your company or has been removed.
        </UnavailableNotice>
      ) : (
        <ApiFeedback error={profile.error} retry={profile.reload} />
      )}
      {value && !profile.error && (
        <section className={e.section}>
          <p>
            {value.identityHidden
              ? "Candidate identity and personal links are hidden until the configured reveal point."
              : "Candidate identity has been released to this hiring team."}
          </p>
          <dl className={styles.profileDetails}>
            <div>
              <dt>Candidate</dt>
              <dd>{value.name || `Candidate ${value.anonymousIdentifier}`}</dd>
            </div>
            {value.yearsOfExperience !== undefined && value.yearsOfExperience !== null && (
              <div>
                <dt>Years of experience</dt>
                <dd>{value.yearsOfExperience}</dd>
              </div>
            )}
            <div>
              <dt>Profile summary</dt>
              <dd>{value.biography || "No profile summary is available."}</dd>
            </div>
            <div>
              <dt>Earned Amarat</dt>
              <dd>{value.amarat.length ? value.amarat.join(", ") : "No verified Amarat are available."}</dd>
            </div>
            {!value.identityHidden && (
              <div>
                <dt>Professional links</dt>
                <dd className={styles.profileLinks}>
                  {[value.githubProfile, value.linkedinProfile, value.portfolioLink]
                    .filter((link): link is string => !!link && /^https?:\/\//.test(link))
                    .map((link) => (
                      <a key={link} href={link} target="_blank" rel="noopener noreferrer">
                        {link}
                      </a>
                    ))}
                  {!value.githubProfile && !value.linkedinProfile && !value.portfolioLink && "No professional links are available."}
                </dd>
              </div>
            )}
          </dl>
          {!value.identityHidden && value.candidateId && <CandidateDocuments candidateId={value.candidateId} />}
          <div className={e.actions}>
            <Link href={`/employer/applications/${resourceId(applicationId)}/scorecard`}>
              Back to application
            </Link>
          </div>
        </section>
      )}
    </>
  );
}
