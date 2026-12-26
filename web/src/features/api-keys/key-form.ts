// Display choices map to the current tenant.Scope* constants. The server authorizes every issuance.
export const scopeOptions = [
  ["inference:invoke", "Gọi mô hình", "Gửi yêu cầu và xem alias được cấp."],
  [
    "identity:read",
    "Xem tenant, project và API key",
    "Cần để mở console quản trị.",
  ],
  ["projects:write", "Quản lý project", "Tạo, đổi tên hoặc bật/tắt project."],
  [
    "keys:write",
    "Quản lý API key",
    "Cấp, thay hoặc thu hồi key trong phạm vi được phép.",
  ],
  ["tenant:write", "Thay đổi tenant", "Đổi tên hoặc bật/tắt tenant."],
  [
    "catalog:read",
    "Xem Catalog",
    "Đọc provider, mô hình, endpoint và bảng giá.",
  ],
  ["catalog:write", "Quản lý Catalog", "Tạo và thay đổi trạng thái cấu hình."],
  ["policy:read", "Xem Policy", "Đọc policy và phiên bản theo ID."],
  [
    "policy:write",
    "Quản lý Policy",
    "Tạo phiên bản, xuất bản hoặc gỡ bản xuất bản.",
  ],
  ["audit:read", "Xem nhật ký Audit", "Đọc sự kiện để đối chiếu thao tác."],
] as const;

// The offset is explicit, so conversion is independent of the browser time zone and DST.
export function expiryRFC3339(
  date: string,
  time: string,
  offset: string,
  now = Date.now(),
): string | undefined {
  if (!date && !time) return undefined;
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^\d{2}:\d{2}$/.test(time))
    throw new Error("Chọn đủ ngày và giờ hết hạn.");
  const minutes = Number(offset);
  if (
    !/^-?\d+$/.test(offset) ||
    !Number.isInteger(minutes) ||
    minutes < -720 ||
    minutes > 840 ||
    minutes % 15 !== 0
  )
    throw new Error("Chọn độ lệch UTC hợp lệ.");
  const local = new Date(date + "T" + time + ":00.000Z");
  if (
    !Number.isFinite(local.getTime()) ||
    local.toISOString().slice(0, 16) !== date + "T" + time
  )
    throw new Error("Ngày hoặc giờ hết hạn không hợp lệ.");
  const instant = local.getTime() - minutes * 60000;
  if (instant <= now) throw new Error("Thời điểm hết hạn phải ở tương lai.");
  return new Date(instant).toISOString();
}
export function offsetLabel(minutes: number) {
  return (
    "UTC" +
    (minutes >= 0 ? "+" : "−") +
    String(Math.floor(Math.abs(minutes) / 60)).padStart(2, "0") +
    ":" +
    String(Math.abs(minutes) % 60).padStart(2, "0")
  );
}
