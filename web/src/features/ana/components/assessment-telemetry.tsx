"use client";

import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ApiError, apiRequest, resourceId } from "@/shared/lib/api-client";

type EventMetadata =
  | { kind: "keystroke" | "focus_loss" | "focus_return" }
  | { kind: "paste"; pasteSize: number };

type TelemetryEvent = EventMetadata & { id: string; occurredAt: string };
type Consent = { enabled: boolean; noticeVersion: number };

const intervalMs = 400;
const batchSize = 32;
const queueSize = 1024;

function isCodingEditor(target: EventTarget): boolean {
  return target instanceof HTMLTextAreaElement && target.hasAttribute("data-ide-telemetry");
}

export function AssessmentTelemetry({
  attemptId,
  children,
}: {
  attemptId?: string;
  children: ReactNode;
}) {
  const path = attemptId
    ? `/v1/assessment-attempts/${resourceId(attemptId)}/ide-telemetry`
    : null;
  const [consent, setConsent] = useState<Consent>();
  const [paused, setPaused] = useState(false);
  const [changing, setChanging] = useState(false);
  const [error, setError] = useState("");
  const queue = useRef<TelemetryEvent[]>([]);
  const enabled = consent?.enabled === true && !paused;

  useEffect(() => {
    if (!path) return;
    const controller = new AbortController();
    apiRequest<Consent>(`${path}/consent`, { signal: controller.signal })
      .then(setConsent)
      .catch(() => {
        if (!controller.signal.aborted) {
          setError(
            "Telemetry preferences are unavailable. You can continue your assessment.",
          );
        }
      });
    return () => controller.abort();
  }, [path]);

  async function changeConsent(enabled: boolean) {
    if (!path || !consent || changing) return;
    setChanging(true);
    setError("");
    if (!enabled) {
      queue.current = [];
      setPaused(true);
    }
    try {
      await apiRequest(`${path}/consent`, {
        method: "PUT",
        body: { enabled, noticeVersion: consent.noticeVersion },
      });
      setConsent({ ...consent, enabled });
      setPaused(false);
    } catch {
      setError("The preference could not be saved. Please try again.");
    } finally {
      setChanging(false);
    }
  }

  const record = useCallback(
    (metadata: EventMetadata) => {
      if (!enabled || queue.current.length >= queueSize) return;
      queue.current.push({
        ...metadata,
        id: crypto.randomUUID(),
        occurredAt: new Date().toISOString(),
      });
    },
    [enabled],
  );

  useEffect(() => {
    if (!path || !enabled) return;

    const hasFocus = () =>
      document.visibilityState === "visible" && document.hasFocus();
    let focused = hasFocus();
    const update = () => {
      const next = hasFocus();
      if (next === focused) return;
      focused = next;
      record({ kind: focused ? "focus_return" : "focus_loss" });
    };

    window.addEventListener("focus", update);
    window.addEventListener("blur", update);
    document.addEventListener("visibilitychange", update);
    return () => {
      window.removeEventListener("focus", update);
      window.removeEventListener("blur", update);
      document.removeEventListener("visibilitychange", update);
    };
  }, [enabled, path, record]);

  useEffect(() => {
    if (!path || !enabled) return;
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    let delay = intervalMs;

    const flush = async () => {
      try {
        if (queue.current.length) {
          const events = queue.current.slice(0, batchSize);
          await apiRequest(`${path}/events`, {
            method: "POST",
            body: { events },
            signal: controller.signal,
          });
          if (!controller.signal.aborted) queue.current.splice(0, events.length);
        }
        delay = intervalMs;
      } catch (cause) {
        if (controller.signal.aborted) return;
        if (
          cause instanceof ApiError &&
          cause.status >= 400 &&
          cause.status < 500 &&
          cause.status !== 408 &&
          cause.status !== 429
        ) {
          queue.current = [];
          setPaused(true);
          setError("Telemetry stopped. You can continue your assessment.");
          return;
        }
        delay = Math.min(delay * 2, 8000);
      }
      if (!controller.signal.aborted) timer = setTimeout(flush, delay);
    };

    timer = setTimeout(flush, delay);
    return () => {
      controller.abort();
      clearTimeout(timer);
      queue.current = [];
    };
  }, [enabled, path]);

  if (!path) return <div>{children}</div>;

  return (
    <div>
      <fieldset>
        <legend>Optional assessment telemetry</legend>
        <p>
          With your permission, Amara records interaction timestamps, paste sizes,
          and when this assessment loses or regains focus. This never includes
          the keys you pressed, pasted text, or other sites you visit. Interaction
          records expire after seven days. The hiring team may review patterns
          of large pastes and focus changes. You can continue without sharing,
          and the telemetry score never changes your hiring status automatically.
        </p>
        {consent && (
          <button
            type="button"
            disabled={changing}
            onClick={() => void changeConsent(!consent.enabled)}
          >
            {consent.enabled ? "Turn off and delete telemetry" : "Allow telemetry"}
          </button>
        )}
        {error && <p role="status">{error}</p>}
      </fieldset>
      <div
        onKeyDownCapture={(event) => {
          if (
            isCodingEditor(event.target) &&
            event.nativeEvent.isTrusted &&
            !event.nativeEvent.isComposing &&
            !event.repeat &&
            !event.altKey &&
            !event.ctrlKey &&
            !event.metaKey &&
            (event.key.length === 1 ||
              ["Backspace", "Delete", "Enter"].includes(event.key))
          ) {
            record({ kind: "keystroke" });
          }
        }}
        onPasteCapture={(event) => {
          if (
            !enabled ||
            !isCodingEditor(event.target) ||
            !event.nativeEvent.isTrusted
          ) {
            return;
          }

          const pasteSize = Math.min(
            event.clipboardData.getData("text/plain").length,
            65536,
          );
          if (pasteSize > 0) record({ kind: "paste", pasteSize });
        }}
        onInput={(event) => {
          // One event per composition or direct edit, without reading editor contents.
          const input = event.nativeEvent as InputEvent;
          if (
            isCodingEditor(event.target) &&
            input.isTrusted &&
            input.inputType === "insertCompositionText"
          ) {
            record({ kind: "keystroke" });
          }
        }}
      >
        {children}
      </div>
    </div>
  );
}
