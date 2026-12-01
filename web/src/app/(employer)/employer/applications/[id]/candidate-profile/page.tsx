import { Suspense } from "react";
import { ApplicationCandidateProfile } from "@/features/management/components/application-candidate-profile";

async function Content({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ApplicationCandidateProfile applicationId={id} />;
}

export default function Page(props: { params: Promise<{ id: string }> }) {
  return (
    <Suspense fallback={<p>Loading candidate profile…</p>}>
      <Content {...props} />
    </Suspense>
  );
}
