"use client";
import { useCallback, useEffect, useState } from "react";
import { apiRequest } from "./api-client";
import { toError, type RequestError } from "./errors";

/** Cancel stale reads, including hidden Next.js routes; keep private data uncached. */
export function useApiResource<T>(path: string | null, reloadKey = "") {
  const [revision, setRevision] = useState(0);
  const key = `${path}:${revision}:${reloadKey}`;
  const [result, setResult] = useState<{
    key: string;
    data?: T;
    error?: RequestError;
  }>();
  useEffect(() => {
    if (!path) return;
    const request = new AbortController();
    void apiRequest<T>(path, { signal: request.signal }).then(
      (data) => {
        if (!request.signal.aborted) setResult({ key, data });
      },
      (error: unknown) => {
        if (!request.signal.aborted) setResult({ key, error: toError(error) });
      },
    );
    return () => request.abort();
  }, [path, key]);
  const current = result?.key === key ? result : undefined;
  const reload = useCallback(() => setRevision((value) => value + 1), []);
  return {
    data: current?.data,
    error: current?.error,
    loading: !!path && !current,
    reload,
  };
}
