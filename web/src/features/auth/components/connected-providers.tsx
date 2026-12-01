"use client";

import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { apiRequest } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import {
  oauthProviders,
  oauthStartPath,
  type OAuthProvider,
  type OAuthProviderStatus,
} from "../lib/oauth";
import styles from "./account-security.module.css";

export function ConnectedProviders() {
  const outcome = useSearchParams().get("oauth");
  const status = useApiResource<OAuthProviderStatus>("/v1/auth/oauth/providers");
  const links = useApiResource<{ providers: OAuthProvider[] }>("/v1/auth/oauth/links");
  const [loading, setLoading] = useState<OAuthProvider>();
  const [error, setError] = useState("");
  const available = status.data?.providers.filter((provider) => provider.available) ?? [];

  async function connect(provider: OAuthProvider) {
    setLoading(provider);
    setError("");
    try {
      const { authorizationUrl } = await apiRequest<{ authorizationUrl: string }>(
        oauthStartPath(provider),
        { method: "POST" },
      );
      window.location.assign(authorizationUrl);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "The provider could not be connected.");
      setLoading(undefined);
    }
  }

  if (!available.length && !links.data?.providers.length && !outcome) return null;

  return (
    <section className={styles.panel} aria-labelledby="connected-providers-title">
      <h2 id="connected-providers-title">Connected sign-in providers</h2>
      <p>Connect a provider to use it the next time you sign in to this candidate account.</p>
      {outcome === "linked" && <p role="status">Your sign-in provider was connected.</p>}
      {outcome === "in-use" && <p role="alert">This provider identity is already connected, or your account has a different identity for this provider.</p>}
      {outcome === "failed" && <p role="alert">The provider connection could not be completed. Try again.</p>}
      {(error || links.error) && <p role="alert">{error || "Connected providers couldn’t be loaded."}</p>}
      {Object.entries(oauthProviders).map(([key, label]) => {
        const provider = key as OAuthProvider;
        if (links.data?.providers.includes(provider)) {
          return <p key={provider}>{label} connected</p>;
        }
        if (!links.data || !available.some((entry) => entry.provider === provider)) return null;
        return (
          <button
            key={provider}
            type="button"
            disabled={Boolean(loading)}
            onClick={() => void connect(provider)}
          >
            {loading === provider ? "Opening provider…" : `Connect ${label}`}
          </button>
        );
      })}
    </section>
  );
}
