import { useState } from "react";
import type { AuditPage } from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Inspect, Table } from "../../components/common";
export function Audit() {
  const [after, setAfter] = useState(""),
    q = useRead<AuditPage>(
      `/gateway-admin/audit?after=${encodeURIComponent(after)}`,
      "AuditPage",
    );
  const rows = q.data?.data ?? [];
  return (
    <>
      <h1>Nhật ký Audit</h1>
      <p>
        Đối chiếu mã thao tác (operation_id) và mã tài nguyên (resource_id) với
        thông báo của gateway. Sự kiện được phân trang theo mã thao tác, có thể
        không theo thứ tự thời gian.
      </p>
      <ErrorBox error={q.error} />
      {q.isPending && <p role="status">Đang tải nhật ký…</p>}
      {q.isSuccess && (
        <Table
          empty={
            after
              ? "Đã hết nhật ký. Chọn Về trang đầu để xem lại."
              : "Chưa có sự kiện nào trong nhật ký."
          }
          rows={rows}
          columns={[
            { label: "Thao tác", cell: (r) => r.Action },
            {
              label: "Mã đối chiếu",
              cell: (r) => (
                <>
                  Tài nguyên · <code>{r.ResourceID}</code>
                  <p>
                    Thao tác · <code>{r.OperationID}</code>
                  </p>
                </>
              ),
            },
            {
              label: "Thời điểm / kết quả",
              cell: (r) => (
                <>
                  {r.OccurredAt}
                  <p>{r.Outcome}</p>
                </>
              ),
            },
            {
              label: "Chi tiết",
              cell: (r) => (
                <details>
                  <summary>Xem</summary>
                  <Inspect data={r} />
                </details>
              ),
            },
          ]}
        />
      )}
      <div className="actions">
        <button
          onClick={() => {
            if (after) setAfter("");
            else void q.refetch();
          }}
        >
          {after ? "Về trang đầu" : "Tải lại nhật ký"}
        </button>
        <button
          disabled={!rows.length || q.isFetching}
          onClick={() => setAfter(rows.at(-1)!.OperationID)}
        >
          Trang tiếp
        </button>
      </div>
    </>
  );
}
