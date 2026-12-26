import { describe, it, expect, vi } from "vitest";
import {
  Session,
  readJSON,
  json,
  int64,
  decode,
  ApiError,
  explain,
} from "./client";
describe("M2 wire and exact integers", () => {
  it("preserves int64 and money above safe integer on round trip", () => {
    const raw =
      '{"input_micros":9007199254740993,"revision":9223372036854775807}';
    expect(json(readJSON(raw))).toContain("9007199254740993");
    expect(int64("9223372036854775807")).toBe(9223372036854775807n);
    expect(() => int64("9223372036854775808")).toThrow();
    expect(() => int64("1.2")).toThrow();
  });
  it("accepts valid null/empty pages and rejects malformed successful data", () => {
    expect(decode("ProjectPage", { data: null, limit: 100 })).toEqual({
      data: null,
      limit: 100,
    });
    expect(
      decode("ProviderPage", { data: [], limit: 100, next_after: "cursor" }),
    ).toBeTruthy();
    expect(() => decode("ProjectPage", { data: {}, limit: 100 })).toThrow();
  });
  it("retains exact PascalCase audit contract and rejects snake_case", () => {
    const row = {
      Action: "policy.publish",
      ActorKeyID: "key",
      CorrelationID: "correlation",
      NewVersion: "1",
      OccurredAt: "2026-12-20T00:00:00Z",
      OperationID: "op",
      Outcome: "committed",
      PreviousVersion: "",
      ProjectID: null,
      ResourceID: "resource",
      TenantID: "tenant",
    };
    expect(decode("AuditPage", { data: [row], limit: 100 })).toBeTruthy();
    expect(() =>
      decode("AuditPage", { data: [{ operation_id: "x" }], limit: 100 }),
    ).toThrow();
  });
});
describe("requests, cancellation, failures", () => {
  it("keeps unexpected exception text out of user errors", () => {
    expect(
      explain(new Error("private response with credentials")),
    ).not.toContain("credentials");
    expect(explain(new ApiError(503, "raw secret with spaces"))).not.toContain(
      "raw secret",
    );
    expect(
      explain(new ApiError(503, "outcome_unknown", "op-1", "resource-1")),
    ).toContain("resource-1");
  });
  for (const status of [401, 403, 404, 409, 503])
    it(`reports ${status} without masking it as empty`, async () => {
      vi.stubGlobal(
        "fetch",
        vi.fn().mockResolvedValue(
          new Response('{"error":{"code":"denied","message":"denied"}}', {
            status,
          }),
        ),
      );
      await expect(
        new Session("key").request("/gateway-admin/projects", "ProjectPage"),
      ).rejects.toMatchObject({ status, code: "denied" });
      expect(explain(new ApiError(status, "denied"))).not.toBe("");
    });
  it("reads both policy error shapes and unknown identifiers", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(
        new Response('{"error":"policy_conflict"}', { status: 409 }),
      )
      .mockResolvedValueOnce(
        new Response(
          '{"error":{"code":"outcome_unknown","operation_id":"op","resource_id":"res"}}',
          { status: 503 },
        ),
      );
    vi.stubGlobal("fetch", fetcher);
    const s = new Session("key");
    await expect(
      s.request("/gateway-admin/policies/id", "Policy", "POST"),
    ).rejects.toMatchObject({ code: "policy_conflict" });
    await expect(
      s.request("/gateway-admin/policies/id", "Policy", "POST"),
    ).rejects.toMatchObject({
      code: "outcome_unknown",
      operationID: "op",
      resourceID: "res",
    });
    expect(fetcher).toHaveBeenCalledTimes(2);
  });
  it("does not replay create, rotate or publish after lost response", async () => {
    const fetcher = vi.fn().mockRejectedValue(new TypeError("offline"));
    vi.stubGlobal("fetch", fetcher);
    for (const p of ["projects", "api-keys/id/rotate", "policies/id/publish"])
      await expect(
        new Session("key").request(
          "/gateway-admin/" + p,
          undefined,
          "POST",
          {},
        ),
      ).rejects.toMatchObject({ code: "outcome_unknown" });
    expect(fetcher).toHaveBeenCalledTimes(3);
  });
  it("blocks a late response and aborts old requests on disconnect", async () => {
    let resolve!: (r: Response) => void;
    const fetcher = vi.fn().mockImplementation(
      () =>
        new Promise<Response>((r) => {
          resolve = r;
        }),
    );
    vi.stubGlobal("fetch", fetcher);
    const s = new Session("old");
    const request = s.request("/gateway-admin/projects");
    s.close();
    expect(fetcher.mock.calls[0][1].signal.aborted).toBe(true);
    resolve(new Response('{"data":[],"limit":100}'));
    await expect(request).rejects.toMatchObject({ code: "session_closed" });
    await expect(s.request("/gateway-admin/projects")).rejects.toMatchObject({
      code: "session_closed",
    });
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
  it("sends exact outgoing JSON, bearer memory credential and no-store", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response("{}"));
    vi.stubGlobal("fetch", fetcher);
    await new Session("memory-only").request(
      "/gateway-admin/model-pricing",
      undefined,
      "POST",
      { input_micros: int64("9007199254740993") },
    );
    const init = fetcher.mock.calls[0][1];
    expect(init.body).toContain("9007199254740993");
    expect(init.headers.Authorization).toBe("Bearer memory-only");
    expect(init.cache).toBe("no-store");
    expect(init.signal).toBeTruthy();
  });
});
