"use client";

import { useRef, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { ApiFeedback, workspaceStyles as s } from "@/shared/ui/workspace";
import styles from "./profile-sharing.module.css";

type ShareMode = "link" | "qr";
type ShareAction = ShareMode | "stop";
const sharePath = "/v1/candidates/me/share";

export function ProfileSharing() {
  const linkInput = useRef<HTMLInputElement>(null);
  const [share, setShare] = useState<{ mode: ShareMode; url: string }>();
  const [pending, setPending] = useState<ShareAction>();
  const [failure, setFailure] = useState<{ action: ShareAction; error: Error }>();
  const [copyStatus, setCopyStatus] = useState("");
  const [stopped, setStopped] = useState(false);

  async function changeShare(action: ShareAction) {
    setPending(action);
    setShare(undefined);
    setFailure(undefined);
    setCopyStatus("");
    setStopped(false);
    try {
      if (action === "stop") {
        await apiRequest<void>(sharePath, { method: "DELETE" });
        setStopped(true);
        return;
      }

      const { token } = await apiRequest<{ token: string }>(sharePath, {
        method: "POST",
      });
      const url = new URL(
        `/shared/candidates/${resourceId(token)}`,
        window.location.origin,
      ).href;
      setShare({ mode: action, url });
    } catch (cause) {
      setFailure({ action, error: toError(cause) });
    } finally {
      setPending(undefined);
    }
  }

  async function copyLink(url: string) {
    try {
      await navigator.clipboard.writeText(url);
      setCopyStatus("Link copied.");
    } catch {
      linkInput.current?.focus();
      linkInput.current?.select();
      setCopyStatus("Copy the selected link manually.");
    }
  }

  return (
    <details className={styles.sharing}>
      <summary>Share profile</summary>
      <div className={styles.options} aria-busy={!!pending}>
        <p>
          Anyone with the link can see your name, biography, years of experience,
          and professional links while your profile is active. Stopping sharing
          invalidates your current link and QR code.
        </p>
        <div className={s.actions}>
          <button
            type="button"
            disabled={!!pending}
            onClick={() => void changeShare("link")}
          >
            Create link
          </button>
          <button
            type="button"
            disabled={!!pending}
            onClick={() => void changeShare("qr")}
          >
            Create QR code
          </button>
          <button
            type="button"
            disabled={!!pending}
            onClick={() => void changeShare("stop")}
          >
            Stop sharing
          </button>
        </div>
        {pending && (
          <p role="status">
            {pending === "stop" ? "Stopping sharing…" : "Creating your profile share…"}
          </p>
        )}
        {failure && (
          <ApiFeedback
            error={failure.error}
            retry={() => void changeShare(failure.action)}
          />
        )}
        {share && (
          <div className={styles.options}>
            {share.mode === "qr" && (
              <QRCodeSVG
                value={share.url}
                size={200}
                marginSize={4}
                title="Shared profile QR code"
                aria-label="Shared profile QR code"
              />
            )}
            <label className={s.field}>
              Shareable link
              <input ref={linkInput} value={share.url} readOnly />
            </label>
            <div className={s.actions}>
              <button type="button" onClick={() => void copyLink(share.url)}>
                Copy link
              </button>
            </div>
            {copyStatus && <p role="status">{copyStatus}</p>}
          </div>
        )}
        {stopped && (
          <p role="status">Sharing stopped. The previous link and QR code no longer work.</p>
        )}
      </div>
    </details>
  );
}
