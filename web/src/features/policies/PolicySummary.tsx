import type { PolicySpec } from "../../lib/api/contract";
import { capabilityFlags, capabilityNames } from "../catalog/Capabilities";
import { CopyID } from "../catalog/Relations";

export function microAmount(value: number | bigint): string {
  const n = BigInt(value),
    abs = n < 0n ? -n : n;
  const fraction = String(abs % 1000000n)
    .padStart(6, "0")
    .replace(/0+$/, "");
  return (
    (n < 0n ? "-" : "") +
    String(abs / 1000000n) +
    (fraction ? "." + fraction : "")
  );
}
const strategies: Record<string, string> = {
  direct: "Trực tiếp",
  weighted_random: "Ngẫu nhiên theo trọng số",
  least_connections: "Ít kết nối nhất",
  local_first: "Ưu tiên nội bộ",
};
export function PolicySummary({ spec }: { spec: PolicySpec }) {
  const caps = spec.required_capabilities;
  const enabled = capabilityFlags.filter((k) => caps[k]);
  const spending = spec.spending;
  return (
    <div className="policy-readable">
      <dl className="policy-summary">
        <dt>Alias</dt>
        <dd>{spec.aliases?.join(", ") || "Chưa khai báo"}</dd>
        <dt>Phạm vi xử lý</dt>
        <dd>
          {spec.local_only
            ? "Chỉ hạ tầng nội bộ"
            : spec.allow_cloud
              ? "Cho phép dịch vụ đám mây"
              : "Không cho phép dịch vụ đám mây"}
        </dd>
        <dt>Khu vực</dt>
        <dd>{spec.regions?.join(", ") || "Chưa khai báo"}</dd>
        <dt>Chiến lược</dt>
        <dd>
          {spec.strategies?.map((s) => strategies[s] ?? s).join(", ") ||
            "Chưa khai báo"}
        </dd>
        <dt>Khả năng bắt buộc</dt>
        <dd>
          {enabled.map((k) => capabilityNames[k]).join(", ") ||
            "Không yêu cầu khả năng bổ sung"}
        </dd>
        <dt>Ngữ cảnh yêu cầu</dt>
        <dd>{String(caps.context_tokens)} token</dd>
        <dt>Đầu ra cần hỗ trợ</dt>
        <dd>{String(caps.max_output_tokens)} token</dd>
        <dt>Fallback</dt>
        <dd>
          {spec.fallback_endpoints?.length
            ? "Cho phép chuyển sang các endpoint được liệt kê bên dưới"
            : "Không khai báo endpoint dự phòng"}
        </dd>
      </dl>
      {!!spec.fallback_endpoints?.length && (
        <div aria-label="Endpoint dự phòng">
          {spec.fallback_endpoints.map((id) => (
            <CopyID key={id} id={id} label="Fallback endpoint ID" />
          ))}
        </div>
      )}
      <h4>Hạn mức chi tiêu trong policy</h4>
      {spending ? (
        <dl className="policy-summary">
          <dt>Mỗi yêu cầu</dt>
          <dd>
            {microAmount(spending.max_request_micros)} {spending.currency} (
            {String(spending.max_request_micros)} micro)
          </dd>
          <dt>Mỗi kỳ</dt>
          <dd>
            {microAmount(spending.max_period_micros)} {spending.currency} (
            {String(spending.max_period_micros)} micro)
          </dd>
          <dt>Thời gian mỗi kỳ</dt>
          <dd>{String(spending.period_seconds)} giây</dd>
        </dl>
      ) : (
        <p>Policy không khai báo hạn mức chi tiêu riêng.</p>
      )}
      <p>
        Đây là ràng buộc trong cấu hình. Khả năng thực thi hạn mức và fallback
        phụ thuộc đường chạy inference, chưa phải số liệu sử dụng thực tế.
      </p>
    </div>
  );
}
