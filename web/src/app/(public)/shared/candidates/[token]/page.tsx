import type { Metadata } from "next";
import { Suspense } from "react";
import { SharedCandidateProfileScreen } from "@/features/cand/components/shared-candidate-profile";

export const metadata: Metadata = {
  title: "Shared candidate profile",
  robots: { index: false, follow: false },
  referrer: "no-referrer",
};

async function Content({ params }: { params: Promise<{ token: string }> }) {
  const { token } = await params;
  return <SharedCandidateProfileScreen token={token} />;
}

export default function Page({ params }: { params: Promise<{ token: string }> }) {
  return (
    <Suspense fallback={<p role="status">Loading shared profile…</p>}>
      <Content params={params} />
    </Suspense>
  );
}
