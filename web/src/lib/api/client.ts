import { parse, stringify } from "lossless-json";
import * as validators from "./validators.js";
import type * as DTO from "./contract";

export const json = (value: unknown) => stringify(value, undefined, 2) ?? "";
export function readJSON(raw: string): unknown {
  return parse(raw, undefined, (token) => {
    if (/^-?\d+$/.test(token)) {
      const n = BigInt(token);
      if (n > 9223372036854775807n || n < -9223372036854775808n)
        throw new Error("Ngoài miền int64");
      return n > BigInt(Number.MAX_SAFE_INTEGER) ||
        n < BigInt(Number.MIN_SAFE_INTEGER)
        ? n
        : Number(token);
    }
    return Number(token);
  });
}
// Schema integers have no numeric bounds; normalize only the validation copy.
// The authoritative decoded value and every outgoing JSON retain exact bigint.
export function decode<T>(name: string, value: unknown): T {
  const valid = validators[name as keyof typeof validators];
  const copy = JSON.parse(
    JSON.stringify(value, (_, v) => (typeof v === "bigint" ? 0 : v)),
  );
  if (!valid || !valid(copy)) throw new ApiError(0, "invalid_response");
  return value as T;
}
export function int64(raw: string): number | bigint {
  if (!/^-?\d+$/.test(raw)) throw new Error("Cần số nguyên thập phân");
  const n = readJSON(raw);
  if (typeof n !== "number" && typeof n !== "bigint")
    throw new Error("Số không hợp lệ");
  return n;
}
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    public operationID?: string,
    public resourceID?: string,
  ) {
    super(code);
  }
}
export function explain(error: unknown, connecting = false): string {
  if (!(error instanceof ApiError)) return "Không thể xử lý yêu cầu.";
  const labels: Record<number, string> = {
    400: "Dữ liệu chưa hợp lệ. Kiểm tra các trường đã nhập.",
    401: connecting
      ? "API key không hợp lệ hoặc đã hết hiệu lực. Hãy nhập lại API key quản trị."
      : "API key không còn hợp lệ. Ngắt kết nối rồi nhập API key khác.",
    403: connecting
      ? "API key không có quyền đọc tenant. Hãy dùng API key có quyền identity:read."
      : "Bạn không có quyền thực hiện thao tác này. Kiểm tra phạm vi và quyền của API key.",
    404: connecting
      ? "Không tìm thấy API quản trị. Kiểm tra cấu hình gateway và kết nối PostgreSQL."
      : "Không tìm thấy tài nguyên hoặc API quản trị. Kiểm tra ID và cấu hình gateway.",
    409: "Dữ liệu bị xung đột. Kiểm tra revision mới nhất và các giá trị trùng trước khi tiếp tục.",
    503: "Dịch vụ chưa sẵn sàng. Kiểm tra trạng thái gateway.",
  };
  const messages = new Map([
    [
      "outcome_unknown",
      "Chưa xác định kết quả. Lưu các mã bên dưới và kiểm tra tài nguyên cùng nhật ký Audit trước khi gửi lại.",
    ],
    [
      "endpoint_denied",
      "Gateway từ chối endpoint. Đối chiếu URL, provider và mã quy tắc với danh sách cho phép của quản trị viên.",
    ],
    [
      "policy_conflict",
      "Policy có xung đột. Kiểm tra revision và alias đã xuất bản trước khi tiếp tục.",
    ],
    [
      "network_unavailable",
      "Không kết nối được với gateway. Kiểm tra dịch vụ rồi thử lại.",
    ],
    [
      "invalid_response",
      "Không đọc được phản hồi của gateway. Kiểm tra phiên bản API.",
    ],
  ]);
  const message =
    messages.get(error.code) ??
    labels[error.status] ??
    "Không thể hoàn tất yêu cầu.";
  const code =
    typeof error.code === "string" && /^[a-z][a-z0-9_]{0,63}$/.test(error.code)
      ? error.code
      : "http_error";
  const identifier = (label: string, id?: string) =>
    typeof id === "string" && /^[a-zA-Z0-9_-]{1,80}$/.test(id)
      ? ` · ${label}: ${id}`
      : "";
  return `${message} (${code})${identifier("operation_id", error.operationID)}${identifier("resource_id", error.resourceID)}`;
}
export class Session {
  private key: string;
  private controller = new AbortController();
  constructor(
    key: string,
    public readonly cacheID: string = crypto.randomUUID(),
  ) {
    this.key = key;
  }
  get active() {
    return !this.controller.signal.aborted;
  }
  close() {
    this.key = "";
    this.controller.abort();
  }
  async request<T>(
    path: string,
    name?: string,
    method = "GET",
    body?: unknown,
    signal?: AbortSignal,
  ): Promise<T> {
    if (!this.active) throw new ApiError(0, "session_closed");
    if (!/^\/gateway-(admin(?:\/|$)|models(?:\?|$)|ready$)/.test(path))
      throw new ApiError(0, "invalid_path");
    const combined = AbortSignal.any([
      this.controller.signal,
      AbortSignal.timeout(12000),
      ...(signal ? [signal] : []),
    ]);
    const mutation = method !== "GET";
    let response: Response;
    try {
      response = await fetch(path, {
        method,
        signal: combined,
        cache: "no-store",
        redirect: "error",
        headers: {
          Authorization: `Bearer ${this.key}`,
          ...(body === undefined ? {} : { "Content-Type": "application/json" }),
        },
        body: body === undefined ? undefined : json(body),
      });
      const reader = response.body?.getReader();
      const chunks: Uint8Array[] = [];
      let size = 0;
      if (reader)
        try {
          for (;;) {
            const next = await reader.read();
            if (next.done) break;
            size += next.value.byteLength;
            if (size > 2 * 1024 * 1024) {
              await reader.cancel();
              throw new Error("Response too large");
            }
            chunks.push(next.value);
          }
        } finally {
          reader.releaseLock();
        }
      const bytes = new Uint8Array(size);
      let offset = 0;
      for (const chunk of chunks) {
        bytes.set(chunk, offset);
        offset += chunk.byteLength;
      }
      const raw = new TextDecoder().decode(bytes);
      if (!this.active) throw new ApiError(0, "session_closed");
      if (response.status === 204) return undefined as T;
      let value: unknown;
      try {
        value = readJSON(raw);
      } catch {
        throw new ApiError(
          response.status,
          mutation && response.ok ? "outcome_unknown" : "invalid_response",
        );
      }
      if (!response.ok) {
        const e = (value as { error?: unknown })?.error;
        if (typeof e === "string") throw new ApiError(response.status, e);
        const detail = e as
          | { code?: string; operation_id?: string; resource_id?: string }
          | undefined;
        throw new ApiError(
          response.status,
          detail?.code ?? "http_error",
          detail?.operation_id,
          detail?.resource_id,
        );
      }
      try {
        return name ? decode<T>(name, value) : (value as T);
      } catch {
        throw new ApiError(
          response.status,
          mutation ? "outcome_unknown" : "invalid_response",
        );
      }
    } catch (error) {
      if (error instanceof ApiError) throw error;
      throw new ApiError(
        0,
        mutation ? "outcome_unknown" : "network_unavailable",
      );
    }
  }
  tenant(signal?: AbortSignal) {
    return this.request<DTO.Tenant>(
      "/gateway-admin/tenant",
      "Tenant",
      "GET",
      undefined,
      signal,
    );
  }
}
