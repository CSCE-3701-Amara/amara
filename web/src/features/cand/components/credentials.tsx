import { useApiResource } from "@/shared/lib/use-api-resource";
import { ApiFeedback, BusyState } from "@/shared/ui/workspace";

interface Credential {
  id: string;
  name: string;
  crest?: string;
  skill: string;
  issuer?: string;
  level?: string;
  definitionVersion?: number;
  awardedAt: string;
}

export function CandidateCredentials({ showAmaraHeading = false }: { showAmaraHeading?: boolean }) {
  const { data, loading, error, reload } = useApiResource<{ data: Credential[] }>("/v1/candidates/me/credentials");
  const credentials = data?.data ?? [];

  return (
    <>
      <BusyState loading={loading} />
      <ApiFeedback error={error} retry={reload} />
      {data && (
        <>
          {showAmaraHeading && <h3>Earned Amarat</h3>}
          {credentials.length ? (
            <ul>
              {credentials.map((credential) => (
                <li key={credential.id}>
                  <strong>{credential.name}</strong>
                  <p>{credential.skill}{credential.crest && ` · Crest ${credential.crest}`}</p>
                  <p>
                    Awarded <time dateTime={credential.awardedAt}>{new Date(credential.awardedAt).toLocaleDateString()}</time>
                    {credential.issuer && ` · ${credential.issuer}`}
                    {credential.level && ` · ${credential.level}`}
                    {credential.definitionVersion != null && ` · Version ${credential.definitionVersion}`}
                  </p>
                </li>
              ))}
            </ul>
          ) : <p>No Amarat earned yet.</p>}
        </>
      )}
    </>
  );
}
