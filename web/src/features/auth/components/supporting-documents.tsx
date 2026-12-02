"use client";

import { useState, type FormEvent } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import { useApiResource } from "@/shared/lib/use-api-resource";
import styles from "./supporting-documents.module.css";

type SupportingDocument = {
  id: string;
  filename: string;
  mediaType: string;
  sizeBytes: number;
  uploadedAt: string;
  visibility?: string;
};

type Suggestions = {
  name?: string;
  phoneNumber?: string;
  email?: string;
  githubProfile?: string;
  linkedinProfile?: string;
  portfolioLink?: string;
  yearsOfExperience?: number;
};

type EditableField = Exclude<keyof Suggestions, "email">;

const fieldLabels: Record<EditableField, string> = {
  name: "Name",
  phoneNumber: "Phone number",
  githubProfile: "GitHub profile",
  linkedinProfile: "LinkedIn profile",
  portfolioLink: "Portfolio link",
  yearsOfExperience: "Years of experience",
};

const editableFields = Object.keys(fieldLabels) as EditableField[];

function displayValue(value: string | number | undefined) {
  return value === undefined ? "" : String(value);
}

export function SupportingDocuments({
  profileExtraction = false,
  companyDocuments = false,
  candidateId,
}: {
  profileExtraction?: boolean;
  companyDocuments?: boolean;
  candidateId?: string;
}) {
  const documents = useApiResource<{ data: SupportingDocument[] }>(
    "/v1/auth/documents",
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [suggestions, setSuggestions] = useState<Suggestions | null>(null);
  const [selected, setSelected] = useState<Set<EditableField>>(new Set());

  async function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const formElement = event.currentTarget;
    const form = new FormData(formElement);
    const file = form.get("document");
    if (!(file instanceof File) || file.size === 0) {
      setError("Choose a PDF or DOCX file first.");
      return;
    }
    if (file.size > 10 * 1024 * 1024) {
      setError("Supporting documents must be 10 MB or smaller.");
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest<SupportingDocument>("/v1/auth/documents", {
        method: "POST",
        body: form,
      });
      formElement.reset();
      documents.reload();
      setNotice("Document uploaded.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not upload this document.");
    } finally {
      setBusy(false);
    }
  }

  async function changeVisibility(document: SupportingDocument, visibility: string) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest(`/v1/auth/documents/${resourceId(document.id)}`, {
        method: "PATCH", body: { visibility },
      });
      documents.reload();
      setNotice("Document privacy updated.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not update document privacy.");
    } finally {
      setBusy(false);
    }
  }

  async function remove(document: SupportingDocument) {
    if (!window.confirm(`Delete “${document.filename}”?`)) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest<void>(`/v1/auth/documents/${resourceId(document.id)}`, {
        method: "DELETE",
      });
      if (suggestions) setSuggestions(null);
      documents.reload();
      setNotice("Document deleted.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not delete this document.");
    } finally {
      setBusy(false);
    }
  }

  async function extract(document: SupportingDocument) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await apiRequest<{
        suggestions: Suggestions;
        requiresReview: boolean;
      }>(`/v1/auth/documents/${resourceId(document.id)}/extract`, {
        method: "POST",
        body: {},
      });
      setSuggestions(result.suggestions);
      setSelected(
        new Set(
          editableFields.filter(
            (field) => result.suggestions[field] !== undefined,
          ),
        ),
      );
      setNotice("Review each suggested field before applying it to your profile.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not extract profile suggestions.");
    } finally {
      setBusy(false);
    }
  }

  async function applySuggestions() {
    if (!suggestions || selected.size === 0) return;
    const patch: Partial<Record<EditableField, string | number>> = {};
    for (const field of selected) {
      const value = suggestions[field];
      if (value !== undefined) patch[field] = value;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest("/v1/candidates/me", { method: "PATCH", body: patch });
      setSuggestions(null);
      setNotice("Selected details were applied to your profile.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not update your profile.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className={styles.panel} aria-labelledby="supporting-documents-title">
      <div>
        <h2 id="supporting-documents-title">Supporting documents</h2>
        <p>Upload a PDF or DOCX file up to 10 MB. {companyDocuments ? "Choose who can access each document." : profileExtraction ? "Your uploaded documents are public and anyone can download them." : "Only you can access your documents."}</p>
      </div>
      <form className={styles.upload} onSubmit={upload}>
        <label>
          PDF or DOCX file
          <input
            type="file"
            name="document"
            accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document"
            required
          />
        </label>
        {companyDocuments && (
          <label>
            Document privacy
            <select name="visibility" defaultValue="company_only" disabled={busy}>
              <option value="public">Public — everyone</option>
              <option value="company_and_interviewers">Private — company account and interviewers</option>
              <option value="company_only">Private — company account only</option>
            </select>
          </label>
        )}
        <button type="submit" disabled={busy}>
          {busy ? "Working…" : "Upload document"}
        </button>
      </form>
      {documents.error && <p role="alert">Documents couldn’t be loaded. Refresh this page to try again.</p>}
      {documents.loading ? (
        <p>Loading documents…</p>
      ) : (
        <ul className={styles.list}>
          {(documents.data?.data || []).map((document) => (
            <li key={document.id}>
              <div>
                <strong>{document.filename}</strong>
                <span>
                  {Math.ceil(document.sizeBytes / 1024).toLocaleString()} KB · {new Date(document.uploadedAt).toLocaleDateString()}
                </span>
              </div>
              <div className={styles.actions}>
                {companyDocuments && (
                  <label>
                    Privacy for {document.filename}
                    <select value={document.visibility || "company_only"} disabled={busy}
                      onChange={(event) => void changeVisibility(document, event.target.value)}>
                      <option value="public">Public — everyone</option>
                      <option value="company_and_interviewers">Private — company account and interviewers</option>
                      <option value="company_only">Private — company account only</option>
                    </select>
                  </label>
                )}
                <a href={candidateId ? `/v1/candidates/${resourceId(candidateId)}/documents/${resourceId(document.id)}` : `/v1/auth/documents/${resourceId(document.id)}`} download>
                  Download
                </a>
                {profileExtraction && (
                  <button type="button" disabled={busy} onClick={() => void extract(document)}>
                    Review profile details
                  </button>
                )}
                <button type="button" disabled={busy} onClick={() => void remove(document)}>
                  Delete
                </button>
              </div>
            </li>
          ))}
          {!documents.loading && (documents.data?.data || []).length === 0 && (
            <li>No documents uploaded yet.</li>
          )}
        </ul>
      )}
      {profileExtraction && suggestions && (
        <div className={styles.review} aria-labelledby="document-suggestions-title">
          <h3 id="document-suggestions-title">Review extracted details</h3>
          <p>Nothing is saved until you choose the fields and apply them.</p>
          {suggestions.email && (
            <p>
              Email found in document: <strong>{suggestions.email}</strong>. Sign-in email is managed separately.
            </p>
          )}
          <ul className={styles.suggestions}>
            {editableFields.map((field) => {
              const value = suggestions[field];
              if (value === undefined) return null;
              return (
                <li key={field}>
                  <label>
                    <input
                      type="checkbox"
                      checked={selected.has(field)}
                      onChange={(event) => {
                        setSelected((current) => {
                          const next = new Set(current);
                          if (event.target.checked) next.add(field);
                          else next.delete(field);
                          return next;
                        });
                      }}
                    />
                    <span>{fieldLabels[field]}</span>
                    <strong>{displayValue(value)}</strong>
                  </label>
                </li>
              );
            })}
          </ul>
          <div className={styles.actions}>
            <button type="button" disabled={busy || selected.size === 0} onClick={() => void applySuggestions()}>
              Apply selected fields
            </button>
            <button type="button" disabled={busy} onClick={() => setSuggestions(null)}>
              Discard suggestions
            </button>
          </div>
        </div>
      )}
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
    </section>
  );
}
