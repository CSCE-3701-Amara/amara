"use client";
import { useState } from "react";
import { apiRequest, resourceId } from "@/shared/lib/api-client";
import styles from "./candidate.module.css";
export function CodeRunner({
  attemptId,
  questionId,
  source,
  language,
  disabled,
  sampleInput,
  sampleOutput,
}: {
  attemptId: string;
  questionId: string;
  source: string;
  language: string;
  disabled: boolean;
  sampleInput?: string;
  sampleOutput?: string;
}) {
  const [stdin, input] = useState("");
  const [output, setOutput] = useState("");
  const [runtimeMs, setRuntimeMs] = useState<number | null>(null);
  const [peakMemoryBytes, setPeakMemoryBytes] = useState<number | null>(null);
  const [complexityEstimate, setComplexityEstimate] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  async function run() {
    if (busy) return;
    setBusy(true);
    setRuntimeMs(null);
    setPeakMemoryBytes(null);
    setComplexityEstimate(null);
    try {
      const r = await apiRequest<{
        stdout: string;
        succeeded: boolean;
        runtimeMs: number | null;
        peakMemoryBytes: number | null;
        complexityEstimate: string;
      }>(
        `/v1/assessment-attempts/${resourceId(attemptId)}/run`,
        { method: "POST", body: { questionId, source, language, stdin } },
      );
      setOutput(
        r.stdout +
          (r.succeeded ? "" : "\nProgram did not complete successfully."),
      );
      setRuntimeMs(r.runtimeMs ?? null);
      setPeakMemoryBytes(r.peakMemoryBytes ?? null);
      setComplexityEstimate(r.complexityEstimate ?? null);
    } catch (e) {
      setOutput(e instanceof Error ? e.message : "Execution failed");
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className={styles.codeRunner} aria-label="Code execution">
      {sampleInput !== undefined && sampleOutput !== undefined && (
        <section className={styles.codeSample} aria-label="Sample test case">
          <div className={styles.codeSampleValues}>
            <div>
              <h3>Sample input</h3>
              <pre>{sampleInput === "" ? "(empty)" : sampleInput}</pre>
            </div>
            <div>
              <h3>Sample output</h3>
              <pre>{sampleOutput === "" ? "(empty)" : sampleOutput}</pre>
            </div>
          </div>
          <button type="button" disabled={disabled || busy} onClick={() => input(sampleInput)}>
            Use sample input
          </button>
        </section>
      )}
      <label>
        Standard input
        <textarea
          value={stdin}
          onChange={(e) => input(e.target.value)}
          maxLength={16384}
        />
      </label>
      <button type="button" disabled={disabled || busy} onClick={() => void run()}>
        {busy ? "Running…" : "Run code"}
      </button>
      <pre role="status" aria-live="polite">
        {output}
      </pre>
      {runtimeMs != null && <p>Runtime: {runtimeMs} ms</p>}
      {peakMemoryBytes !== null && (
        <p>Peak memory usage: {formatMemory(peakMemoryBytes)}</p>
      )}
      {complexityEstimate !== null && (
        <p>Estimated time complexity: {complexityEstimate}</p>
      )}
      <p>Complexity is a static approximation.</p>
      <p>Runs use your input. Saving and submitting are separate actions.</p>
    </section>
  );
}

function formatMemory(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
}
