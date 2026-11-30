import { Suspense } from "react";
import { CandidateCompanyProfile } from "@/features/cand/components/company-profile";

async function Content({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <CandidateCompanyProfile id={id} />;
}

export default function Page({ params }: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p role="status">Loading company…</p>}>
      <Content params={params} />
    </Suspense>
  );
}
