import { Suspense } from "react";
import { NotificationInbox } from "@/features/notifications/components/notification-inbox";

export default function InterviewerNotificationsPage() {
  return <Suspense fallback={<p role="status">Loading notifications…</p>}><NotificationInbox /></Suspense>;
}
