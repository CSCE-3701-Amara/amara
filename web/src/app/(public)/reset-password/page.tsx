import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthRoute } from "@/features/auth/components/auth-screen";

export const metadata: Metadata = { title: "Reset your password" };

export default function Page() {
  return (
    <Suspense fallback={<main aria-busy="true">Loading password reset…</main>}>
      <AuthRoute initialState="reset-password" />
    </Suspense>
  );
}
