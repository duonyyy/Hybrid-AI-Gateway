import { useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "../../app/session";
import { ApiError } from "./client";
export function useRead<T>(path: string, schema?: string, enabled = true) {
  const s = useSession();
  return useQuery({
    queryKey: [s.cacheID, path],
    queryFn: ({ signal }) =>
      s.request<T>(path, schema, "GET", undefined, signal),
    enabled,
    retry: (count, error) =>
      count < 1 &&
      error instanceof ApiError &&
      error.code !== "outcome_unknown" &&
      (error.status === 503 || error.code === "network_unavailable"),
    staleTime: 0,
    refetchOnWindowFocus: false,
  });
}
// Mutation values (including one-time secrets) never enter TanStack mutation cache.
export function useWrite() {
  const s = useSession(),
    cache = useQueryClient(),
    lock = useRef(false);
  const [pending, setPending] = useState(false),
    [error, setError] = useState<unknown>(null);
  async function run<T>(
    path: string,
    schema?: string,
    method = "POST",
    body?: unknown,
  ): Promise<T | undefined> {
    if (lock.current) return;
    lock.current = true;
    setPending(true);
    setError(null);
    try {
      const value = await s.request<T>(path, schema, method, body);
      if (!s.active) return;
      await cache.invalidateQueries({ queryKey: [s.cacheID] });
      return value;
    } catch (e) {
      if (s.active) {
        setError(e);
        if (
          e instanceof ApiError &&
          (e.status === 409 || e.code === "outcome_unknown")
        )
          await cache.invalidateQueries({ queryKey: [s.cacheID] });
      }
    } finally {
      lock.current = false;
      if (s.active) setPending(false);
    }
  }
  return { run, pending, error };
}
