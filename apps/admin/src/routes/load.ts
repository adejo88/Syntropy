import { useCallback, useEffect, useState } from "react";
import { authFailed } from "../api/platform";
import { message } from "./ui";

// useLoad runs fn when deps change. A lost session calls onForbidden.
export function useLoad<T>(
  fn: () => Promise<T>,
  deps: readonly unknown[],
  onForbidden: () => void,
  fallback: string,
): { data: T | null; error: string | null; reload: () => void; setData: (v: T) => void } {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [tick, setTick] = useState(0);
  const reload = useCallback(() => setTick((n) => n + 1), []);
  useEffect(() => {
    let cancel = false;
    setError(null);
    fn()
      .then((value) => {
        if (!cancel) setData(value);
      })
      .catch((err: unknown) => {
        if (cancel) return;
        if (authFailed(err)) {
          onForbidden();
          return;
        }
        setError(message(err, fallback));
      });
    return () => {
      cancel = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick, onForbidden]);
  return { data, error, reload, setData };
}
