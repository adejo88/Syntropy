"use client";

import { useCallback, useEffect, useRef, useState } from "react";

/** Resource state is independent; mutation refreshes never hide a sibling form. */
export function useSettingsResource<T>(
  token: string,
  loader: (token: string, signal: AbortSignal) => Promise<T>,
) {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const controller = useRef<AbortController | null>(null);
  const reload = useCallback(async () => {
    controller.current?.abort();
    const request = new AbortController();
    controller.current = request;
    setLoading(true);
    setError(null);
    try {
      const result = await loader(token, request.signal);
      if (!request.signal.aborted) setData(result);
    } catch (err) {
      if (!request.signal.aborted)
        setError(
          err instanceof Error
            ? err.message
            : "Could not load settings. Try again.",
        );
    } finally {
      if (!request.signal.aborted) setLoading(false);
    }
  }, [loader, token]);
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setData(null);
      void reload();
    }, 0);
    return () => {
      clearTimeout(timer);
      controller.current?.abort();
    };
  }, [reload]);
  return { data, setData, loading, error, reload };
}
