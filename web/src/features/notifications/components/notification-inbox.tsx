"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { useApiResource } from "@/shared/lib/use-api-resource";
import { notifyNotificationsChanged } from "@/shared/lib/notification-events";
import {
  ApiFeedback,
  BusyState,
  workspaceStyles as workspace,
} from "@/shared/ui/workspace";
import { EmptyState, ProductHeading, StatusBadge, WorkspaceFooter } from "@/shared/ui/product-ui";
import styles from "./notification-inbox.module.css";

interface NotificationItem {
  id: string;
  eventType: string;
  title: string;
  body: string;
  actionUrl?: string;
  metadata?: { factLabel?: string; factValue?: string; detail?: string };
  createdAt: string;
  readAt?: string | null;
}

interface NotificationPage {
  data: NotificationItem[];
  unreadCount: number;
  pagination: { limit: number; offset: number; total: number };
}

function internalPath(value?: string) {
  return value?.startsWith("/") && !value.startsWith("//") && !value.includes("\\")
    ? value
    : undefined;
}

function formattedDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? ""
    : new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(date);
}

function category(eventType: string) {
  if (eventType === "notification.decision_email_failed") return "Email delivery";
  const prefix = eventType.split(".")[0] || "update";
  return prefix === "assessment" ? "Assessment" : prefix === "interview" ? "Interview" : prefix === "offer" ? "Offer" : "Update";
}

export function NotificationInbox() {
  const params = useSearchParams();
  const requestedOffset = Number(params.get("offset"));
  const offset = Number.isSafeInteger(requestedOffset) && requestedOffset >= 0 ? requestedOffset : 0;
  const [updating, setUpdating] = useState<string | null>(null);
  const [actionError, setActionError] = useState<Error>();
  const resource = useApiResource<NotificationPage>(`/v1/notifications?limit=20&offset=${offset}`);
  const page = resource.data;

  async function markRead(id: string) {
    setUpdating(id);
    setActionError(undefined);
    try {
      await apiRequest<void>(`/v1/notifications/${resourceId(id)}/read`, { method: "POST" });
      resource.reload();
      notifyNotificationsChanged();
    } catch (cause) {
      setActionError(toError(cause));
    } finally {
      setUpdating(null);
    }
  }

  async function markAllRead() {
    setUpdating("all");
    setActionError(undefined);
    try {
      await apiRequest<void>("/v1/notifications/read-all", { method: "POST" });
      resource.reload();
      notifyNotificationsChanged();
    } catch (cause) {
      setActionError(toError(cause));
    } finally {
      setUpdating(null);
    }
  }

  return (
    <section className={styles.page}>
      <ProductHeading
        title="Notifications"
        description="Deadlines and hiring updates, gathered in one place."
        className={styles.heading}
      />
      <div className={styles.toolbar}>
        <div>
          {page ? (
            <>
              <StatusBadge tone={page.unreadCount ? "warning" : "neutral"}>
                {page.unreadCount} unread
              </StatusBadge>
              <span className={styles.total}>{page.pagination.total} total</span>
            </>
          ) : (
            <span className={styles.total} role="status">Loading notification counts…</span>
          )}
        </div>
        <button
          type="button"
          className={workspace.button}
          disabled={!page?.unreadCount || updating !== null}
          onClick={() => void markAllRead()}
        >
          {updating === "all" ? "Marking…" : "Mark all as read"}
        </button>
      </div>
      <BusyState loading={resource.loading} />
      <ApiFeedback error={resource.error || actionError} retry={resource.reload} />
      {page?.data.length ? (
        <div className={styles.list} aria-label="Your notifications">
          {page.data.map((item) => {
            const href = internalPath(item.actionUrl);
            return (
              <article className={`${styles.card} ${item.readAt ? "" : styles.unread}`} key={item.id}>
                <div className={styles.cardTop}>
                  <div className={styles.titleGroup}>
                    {!item.readAt && <span className={styles.unreadDot} aria-label="Unread" />}
                    <div>
                      <span className={styles.category}>{category(item.eventType)}</span>
                      <h2>{item.title}</h2>
                    </div>
                  </div>
                  <time dateTime={item.createdAt}>{formattedDate(item.createdAt)}</time>
                </div>
                <p>{item.body}</p>
                {item.metadata?.factLabel && item.metadata.factValue && (
                  <dl className={styles.fact}>
                    <dt>{item.metadata.factLabel}</dt>
                    <dd>{item.metadata.factValue}</dd>
                  </dl>
                )}
                {item.metadata?.detail && <p className={styles.detail}>{item.metadata.detail}</p>}
                <div className={styles.actions}>
                  {href && <Link href={href} className={workspace.button}>View details</Link>}
                  {!item.readAt && (
                    <button type="button" disabled={updating !== null} onClick={() => void markRead(item.id)}>
                      {updating === item.id ? "Saving…" : "Mark as read"}
                    </button>
                  )}
                </div>
              </article>
            );
          })}
        </div>
      ) : !resource.loading && !resource.error ? (
        <EmptyState
          title="You’re all caught up"
          description="Important deadlines and hiring updates will appear here when they need your attention."
        />
      ) : null}
      {page && page.pagination.total > page.pagination.limit && (
        <nav className={styles.pagination} aria-label="Notification pages">
          {offset === 0 || resource.loading ? (
            <button type="button" className={workspace.button} disabled>Newer</button>
          ) : (
            <Link className={workspace.button} href={`?offset=${Math.max(0, offset - 20)}`}>Newer</Link>
          )}
          <span>Page {Math.floor(offset / 20) + 1} of {Math.ceil(page.pagination.total / 20)}</span>
          {offset + 20 >= page.pagination.total || resource.loading ? (
            <button type="button" className={workspace.button} disabled>Older</button>
          ) : (
            <Link className={workspace.button} href={`?offset=${offset + 20}`}>Older</Link>
          )}
        </nav>
      )}
      <WorkspaceFooter />
    </section>
  );
}
