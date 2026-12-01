"use client";
import { useEffect, useRef } from "react";

const dirtyForms = new Map<symbol, (() => void) | undefined>();
const listeners = new Set<() => void>();
let hasDirtyForms = false;

function publishDirtyState() {
  const next = dirtyForms.size > 0;
  if (next === hasDirtyForms) return;
  hasDirtyForms = next;
  listeners.forEach((listener) => listener());
}

export function subscribeToUnsavedChanges(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function getUnsavedChangesSnapshot() {
  return hasDirtyForms;
}

export function getUnsavedChangesServerSnapshot() {
  return false;
}

/** Release leave guards after the user explicitly chooses to leave unsaved work. */
export function releaseUnsavedChanges() {
  const discard = [...dirtyForms.values()].filter(
    (callback): callback is () => void => callback !== undefined,
  );
  dirtyForms.clear();
  publishDirtyState();
  discard.forEach((callback) => callback());
}

/** Register browser and in-app leave protection while a form has unsaved edits. */
export function useUnsavedChanges(dirty: boolean, onDiscard?: () => void) {
  const registration = useRef<symbol | null>(null);
  if (registration.current === null) registration.current = Symbol();

  useEffect(() => {
    const key = registration.current!;
    if (dirty) dirtyForms.set(key, onDiscard);
    else dirtyForms.delete(key);
    publishDirtyState();

    function warn(event: BeforeUnloadEvent) {
      event.preventDefault();
      event.returnValue = "";
    }

    if (dirty) window.addEventListener("beforeunload", warn);
    return () => {
      dirtyForms.delete(key);
      if (dirty) window.removeEventListener("beforeunload", warn);
      publishDirtyState();
    };
  }, [dirty, onDiscard]);
}
