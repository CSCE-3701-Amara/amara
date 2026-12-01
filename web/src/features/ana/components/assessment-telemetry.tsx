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
const queueSize = 4096;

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
  const queueKey = attemptId ? `amara:ide-telemetry:${attemptId}` : null;
  const pausedKey = queueKey ? `${queueKey}:paused` : null;
  const [consent, setConsent] = useState<Consent>();
  const [paused, setPaused] = useState(false);
  const [changing, setChanging] = useState(false);
  const [error, setError] = useState("");
  const queue = useRef<TelemetryEvent[]>([]);
  const enabled = consent?.enabled === true && !paused;

  useEffect(() => {
    if (!path) return;
    let restoreFailed = false;
    if (queueKey) {
      try {
        const stored = localStorage.getItem(queueKey);
        if (stored) {
          const parsed: unknown = JSON.parse(stored);
          if (Array.isArray(parsed)) {
            const cutoff = Date.now() - 7 * 24 * 60 * 60 * 1000;
            queue.current = parsed
              .filter(
                (event): event is TelemetryEvent =>
                  event !== null &&
                  typeof event === "object" &&
                  typeof event.id === "string" &&
                  typeof event.occurredAt === "string" &&
                  Date.parse(event.occurredAt) >= cutoff &&
                  ["keystroke", "focus_loss", "focus_return", "paste"].includes(
                    event.kind,
                  ) &&
                  (event.kind !== "paste" ||
                    (Number.isInteger(event.pasteSize) &&
                      event.pasteSize > 0 &&
                      event.pasteSize <= 65536)),
              )
              .slice(0, queueSize);
            localStorage.setItem(queueKey, JSON.stringify(queue.current));
          }
        }
      } catch {
        restoreFailed = true;
      }
    }
    const controller = new AbortController();
    apiRequest<Consent>(`${path}/consent`, { signal: controller.signal })
      .then((value) => {
        if (controller.signal.aborted) return;
        setConsent(value);
        let locallyPaused = false;
        try {
          locallyPaused = pausedKey !== null && localStorage.getItem(pausedKey) === "true";
          if (!value.enabled && queueKey) {
            queue.current = [];
            localStorage.removeItem(queueKey);
            if (pausedKey) localStorage.removeItem(pausedKey);
          }
        } catch {
          restoreFailed = true;
        }
        if (restoreFailed)
          setError("Queued telemetry could not be restored. You can continue your assessment.");
        setPaused(locallyPaused);
      })
      .catch(() => {
        if (!controller.signal.aborted) {
          setError(
            "Telemetry preferences are unavailable. You can continue your assessment.",
          );
        }
      });
    return () => controller.abort();
  }, [path, queueKey, pausedKey]);

  async function changeConsent(enabled: boolean) {
    if (!path || !consent || changing) return;
    setChanging(true);
    setError("");
    if (!enabled) {
      queue.current = [];
      try {
        if (queueKey) localStorage.removeItem(queueKey);
        if (pausedKey) localStorage.setItem(pausedKey, "true");
      } catch {
        setError("Telemetry could not be cleared from browser storage.");
      }
      setPaused(true);
    }
    try {
      await apiRequest(`${path}/consent`, {
        method: "PUT",
        body: { enabled, noticeVersion: consent.noticeVersion },
      });
      setConsent({ ...consent, enabled });
      setPaused(false);
      if (pausedKey) localStorage.removeItem(pausedKey);
    } catch {
      setError("The preference could not be saved. Please try again.");
    } finally {
      setChanging(false);
    }
  }

  const record = useCallback(
    (metadata: EventMetadata) => {
      if (!enabled) return;
      if (queue.current.length >= queueSize) {
        setError("The telemetry buffer is full. You can continue your assessment.");
        return;
      }
      const event: TelemetryEvent = {
        ...metadata,
        id: crypto.randomUUID(),
        occurredAt: new Date().toISOString(),
      };
      queue.current.push(event);
      try {
        if (queueKey) localStorage.setItem(queueKey, JSON.stringify(queue.current));
      } catch {
        queue.current.pop();
        setError("Telemetry could not be queued in browser storage. You can continue your assessment.");
      }
    },
    [enabled, queueKey],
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
          if (!controller.signal.aborted) {
            queue.current.splice(0, events.length);
            if (queueKey) {
              if (queue.current.length) {
                localStorage.setItem(queueKey, JSON.stringify(queue.current));
              } else {
                localStorage.removeItem(queueKey);
              }
            }
            if (queue.current.length < queueSize) setError("");
          }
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
          if (queueKey) localStorage.removeItem(queueKey);
          if (pausedKey) localStorage.setItem(pausedKey, "true");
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
    };
  }, [enabled, path, queueKey, pausedKey]);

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
            onClick={() => void changeConsent(!(consent.enabled && !paused))}
          >
            {consent.enabled && !paused ? "Turn off and delete telemetry" : "Allow telemetry"}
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
