import { Suspense } from "react";
import { AccountManagement } from "@/features/management/components/account-management";
export default function Page() {
  return (
    <Suspense fallback={<p>Loading workspace…</p>}>
      <AccountManagement />
    </Suspense>
  );
}
