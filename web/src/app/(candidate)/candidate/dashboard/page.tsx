import { Suspense } from "react";
import { JobFeed } from "@/features/cand/components/job-feed";
export default function Page() {
  return (
    <Suspense fallback={<p role="status" aria-busy="true">Loading opportunities…</p>}>
      <JobFeed />
    </Suspense>
  );
}
