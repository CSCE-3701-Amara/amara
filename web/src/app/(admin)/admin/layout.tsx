import { SessionEntry } from "@/features/auth/components/session-entry";
import { Workspace } from "@/shared/ui/workspace";
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <SessionEntry requireAdmin>
      <Workspace role="admin">{children}</Workspace>
    </SessionEntry>
  );
}
