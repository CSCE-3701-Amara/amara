"use client";
import Image from "next/image";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Suspense,
  useEffect,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
  type MouseEvent,
  type ReactNode,
} from "react";
import { deleteCurrentSession } from "@/features/auth/api/auth.api";
import { NOTIFICATIONS_CHANGED_EVENT } from "@/shared/lib/notification-events";
import { ApiError } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import {
  getUnsavedChangesServerSnapshot,
  getUnsavedChangesSnapshot,
  releaseUnsavedChanges,
  subscribeToUnsavedChanges,
} from "@/shared/lib/use-unsaved-changes";
import { sessionHome } from "@/features/auth/lib/session-home";
import { Brand } from "./brand";
import { ConfirmDialog } from "./product-ui";
import { RouteDialog } from "./route-dialog";
import { WorkspaceBack } from "./workspace-back";
import { useApiResource } from "@/shared/lib/use-api-resource";
import styles from "./workspace.module.css";
export { styles as workspaceStyles };
export type WorkspaceRole = "candidate" | "company" | "interviewer" | "admin";
const destinations: Record<
  WorkspaceRole,
  readonly (readonly [string, string])[]
> = {
  candidate: [
    ["/candidate/applications", "Applications"],
    ["/candidate/offers", "Offers"],
    ["/candidate/notifications", "Notifications"],
    ["/candidate/profile", "Profile"],
    ["/candidate/dashboard", "Feed"],
    ["/candidate/jobs/saved", "Saved jobs"],
    ["/candidate/jobs/following", "Followed companies"],
  ],
  company: [
    ["/employer/jobs", "Job postings"],
    ["/employer/pipelines", "Pipeline studio"],
    ["/employer/modules", "Assessment library"],
    ["/employer/assessments", "Assessment deadlines"],
    ["/employer/interviewers", "Interview team"],
    ["/employer/interviews", "Interviews"],
    ["/employer/grading", "Grading"],
    ["/employer/offers", "Offers"],
    ["/employer/notifications", "Notifications"],
    ["/employer/profile", "Company profile"],
  ],
  interviewer: [
    ["/interviewer/interviews", "Interviews"],
    ["/interviewer/notifications", "Notifications"],
    ["/interviewer/grading", "Assigned grading"],
    ["/interviewer/availability", "Availability"],
    ["/interviewer/profile", "Profile"],
  ],
  admin: [
    ["/admin/dashboard", "Company registrations"],
    ["/admin/accounts", "Accounts"],
    ["/admin/entities", "Company entities"],
    ["/admin/taxonomies", "Taxonomies"],
    ["/admin/reports", "Posting report"],
    ["/admin/account-reports", "Account reports"],
  ],
};

/** Displays the API's real failure without interpreting every 401 as an expired session. */
export function ApiFeedback({
  error,
  retry,
}: {
  error?: Error;
  retry?: () => void;
}) {
  if (!error) return null;
  return (
    <div className={styles.error} role="alert">
      <p>{error.message}</p>
      <div className={styles.actions}>
        {retry && (
          <button type="button" onClick={retry}>
            Try again
          </button>
        )}
        {error instanceof ApiError && error.status === 401 && (
          <Link href="/login">Sign in again</Link>
        )}
      </div>
    </div>
  );
}
function WorkspaceNavigation({
  role,
  onNavigate,
}: {
  role: WorkspaceRole;
  onNavigate: () => void;
}) {
  const path = usePathname();
  const [notificationRevision, setNotificationRevision] = useState(0);
  const notificationPath = role === "candidate"
    ? "/candidate/notifications"
    : role === "company"
      ? "/employer/notifications"
      : role === "interviewer"
        ? "/interviewer/notifications"
        : null;
  const notifications = useApiResource<{ unreadCount: number }>(
    notificationPath ? "/v1/notifications?limit=1&offset=0" : null,
    String(notificationRevision),
  );
  useEffect(() => {
    const refreshCount = () => setNotificationRevision((revision) => revision + 1);
    window.addEventListener(NOTIFICATIONS_CHANGED_EVENT, refreshCount);
    return () => window.removeEventListener(NOTIFICATIONS_CHANGED_EVENT, refreshCount);
  }, []);
  return (
    <nav aria-label="Workspace navigation" className={styles.navigation}>
      {destinations[role].map(([href, label]) => (
        <Link
          key={href}
          href={href}
          onClick={onNavigate}
          aria-current={
            path === href ||
            (href !== "/candidate/dashboard" && path.startsWith(href + "/"))
              ? "page"
              : undefined
          }
        >
          <span>{label}</span>
          {href === notificationPath && Boolean(notifications.data?.unreadCount) && (
            <span className={styles.notificationCount} aria-label={`${notifications.data?.unreadCount} unread`}>
              {notifications.data!.unreadCount > 99 ? "99+" : notifications.data!.unreadCount}
            </span>
          )}
        </Link>
      ))}
    </nav>
  );
}

/** Shared workspace chrome with stable branding and collapsible navigation. */
export function Workspace({
  company = false,
  role: suppliedRole,
  children,
}: {
  company?: boolean;
  role?: WorkspaceRole;
  children: ReactNode;
}) {
  const role = suppliedRole || (company ? "company" : "candidate");
  const router = useRouter();
  const hasUnsavedChanges = useSyncExternalStore(
    subscribeToUnsavedChanges,
    getUnsavedChangesSnapshot,
    getUnsavedChangesServerSnapshot,
  );
  const home = sessionHome(
    role === "admin" ? "system_admin" : role === "company" ? "company_representative" : role,
  )!;
  const workspaceLabel =
    role === "company"
      ? "Hiring workspace"
      : `${role[0].toUpperCase()}${role.slice(1)} workspace`;
  const menuId = useId();
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<Error>();
  const [pendingExit, setPendingExit] = useState<
    { kind: "navigate"; href: string } | { kind: "logout" } | null
  >(null);
  const pending = useRef(false);

  function guardNavigation(event: MouseEvent<HTMLDivElement>) {
    if (
      !hasUnsavedChanges ||
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    )
      return;

    const target = event.target;
    const link =
      target instanceof Element
        ? target.closest<HTMLAnchorElement>("a[href]")
        : null;
    if (!link || link.hasAttribute("download") || (link.target && link.target !== "_self"))
      return;

    const destination = new URL(link.href, window.location.href);
    if (destination.origin !== window.location.origin) return;
    if (
      destination.pathname === window.location.pathname &&
      destination.search === window.location.search
    )
      return;

    event.preventDefault();
    setPendingExit({
      kind: "navigate",
      href: `${destination.pathname}${destination.search}${destination.hash}`,
    });
  }

  async function logout() {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setError(undefined);
    try {
      await deleteCurrentSession();
      // A full reload discards preserved route state (drafts, fetched data) so
      // the next person to sign in on this device never sees it.
      window.location.replace(
        role === "company" ? "/login?account=company" : "/login",
      );
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 401) {
        window.location.replace("/login?state=expired");
      } else setError(toError(cause));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  function requestLogout() {
    if (hasUnsavedChanges) {
      setPendingExit({ kind: "logout" });
      return;
    }
    void logout();
  }

  return (
    <div
      className={styles.shell}
      data-role={role}
      data-collapsed={collapsed}
      data-mobile-open={mobileOpen}
      onClickCapture={guardNavigation}
    >
      <a className={styles.skipLink} href="#workspace-content">
        Skip to content
      </a>
      <aside
        className={styles.sidebar}
        aria-label={`${role === "company" ? "Hiring" : role} workspace`}
      >
        <div className={styles.brandRow}>
          <Brand variant="workspace" href={home} />
          <button
            className={styles.mobileToggle}
            type="button"
            aria-expanded={mobileOpen}
            aria-controls={menuId}
            onClick={() => {
              setCollapsed(false);
              setMobileOpen((value) => !value);
            }}
          >
            {mobileOpen ? "Close menu" : "Menu"}
          </button>
        </div>
        <div className={styles.menu} id={menuId}>
          <button
            type="button"
            className={styles.collapseToggle}
            aria-expanded={!collapsed}
            aria-label={collapsed ? "Show menu" : "Hide menu"}
            onClick={() => setCollapsed((value) => !value)}
          >
            <Image
              src="/figma/chevron-left.svg"
              alt=""
              width={16}
              height={16}
            />
            {!collapsed && "Hide menu"}
          </button>
          <div className={styles.menuInner}>
            {!collapsed && (
              <p className={styles.workspaceLabel}>{workspaceLabel}</p>
            )}
            {!collapsed && (
              <Suspense fallback={<p>Loading navigation…</p>}>
                <WorkspaceNavigation
                  role={role}
                  onNavigate={() => setMobileOpen(false)}
                />
              </Suspense>
            )}
            <button
              type="button"
              className={styles.logout}
              disabled={busy}
              onClick={requestLogout}
              // Only the icon-only collapsed state needs a label; otherwise the
              // visible text is the name, so voice control can say "Log out".
              aria-label={
                collapsed ? (busy ? "Logging out" : "Log out") : undefined
              }
            >
              {collapsed ? (
                <span aria-hidden="true">↪</span>
              ) : busy ? (
                "Logging out…"
              ) : (
                "Log out"
              )}
            </button>
          </div>
        </div>
      </aside>
      <main id="workspace-content" tabIndex={-1} className={styles.main}>
        <div className={styles.contextBar}>
          <div className={styles.contextNavigation}>
            <Suspense fallback={null}>
              <WorkspaceBack home={home} />
            </Suspense>
            <span>{workspaceLabel}</span>
          </div>
          <span>amara / Skills-first recruitment</span>
        </div>
        <ApiFeedback error={error} />
        {children}
      </main>
      <Suspense fallback={null}>
        <RouteDialog />
      </Suspense>
      {pendingExit && (
        <ConfirmDialog
          title={
            pendingExit.kind === "logout"
              ? "Log out without saving?"
              : "Leave without saving?"
          }
          description="Your latest edits haven’t been saved to the server. If you leave, they may be lost."
          confirmLabel={
            pendingExit.kind === "logout"
              ? "Log out without saving"
              : "Leave without saving"
          }
          onClose={() => setPendingExit(null)}
          onConfirm={async () => {
            const exit = pendingExit;
            setPendingExit(null);
            releaseUnsavedChanges();
            if (exit.kind === "logout") await logout();
            else router.push(exit.href);
          }}
        />
      )}
    </div>
  );
}
/** A polite loading announcement shared by resource-backed screens. */
export function BusyState({
  loading,
  message = "Loading your workspace…",
}: {
  loading: boolean;
  message?: string;
}) {
  return loading ? (
    <p role="status" className={styles.loading}>
      {message}
    </p>
  ) : null;
}
