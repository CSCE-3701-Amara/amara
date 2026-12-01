export const oauthProviders = {
  google: "Google",
  github: "GitHub",
  linkedin: "LinkedIn",
} as const;

export type OAuthProvider = keyof typeof oauthProviders;

export type OAuthProviderStatus = {
  providers: { provider: OAuthProvider; available: boolean; message: string }[];
};

export function oauthStartPath(provider: OAuthProvider) {
  return `/v1/auth/oauth/${provider}/start`;
}
