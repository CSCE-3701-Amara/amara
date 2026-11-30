"use client";

import { useRef, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { toError } from "@/shared/lib/errors";
import { ApiFeedback, workspaceStyles as s } from "@/shared/ui/workspace";
import styles from "./profile-sharing.module.css";

type ShareMode = "link" | "qr";

export function ProfileSharing() {
  const linkInput = useRef<HTMLInputElement>(null);
  const [share, setShare] = useState<{ mode: ShareMode; url: string }>();
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<{ mode: ShareMode; error: Error }>();
  const [copyStatus, setCopyStatus] = useState("");

  async function createShare(mode: ShareMode) {
    setBusy(true);
    setShare(undefined);
    setFailure(undefined);
    setCopyStatus("");
    try {
      const { token } = await apiRequest<{ token: string }>(
        "/v1/candidates/me/share",
        { method: "POST" },
      );
      const url = new URL(
        `/shared/candidates/${resourceId(token)}`,
        window.location.origin,
      ).href;
      setShare({ mode, url });
    } catch (cause) {
      setFailure({ mode, error: toError(cause) });
    } finally {
      setBusy(false);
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
      <div className={styles.options} aria-busy={busy}>
        <p>
          Anyone with the link can see your name, biography, years of experience,
          and professional links while your profile is active.
        </p>
        <div className={s.actions}>
          <button
            type="button"
            disabled={busy}
            onClick={() => void createShare("link")}
          >
            Create link
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void createShare("qr")}
          >
            Create QR code
          </button>
        </div>
        {busy && <p role="status">Creating your profile share…</p>}
        {failure && (
          <ApiFeedback
            error={failure.error}
            retry={() => void createShare(failure.mode)}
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
      </div>
    </details>
  );
}
