import { useState } from "react";
import type { AuditPage } from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Inspect, Table } from "../../components/common";
export function Audit() {
  const [after, setAfter] = useState(""),
    q = useRead<AuditPage>(`/gateway-admin/audit?after=${after}`, "AuditPage");
  const rows = q.data?.data ?? [];
  return (
    <>
      <h1>Audit</h1>
      <p>
        Sự kiện đã lưu; phân trang theo OperationID, không cam kết thứ tự thời
        gian.
      </p>
      <ErrorBox error={q.error} />
      {q.isPending && <p>Đang tải…</p>}
      {q.isSuccess && (
        <Table
          rows={rows}
          columns={[
            { label: "Action", cell: (r) => r.Action },
            {
              label: "Resource / operation",
              cell: (r) => (
                <>
                  <code>{r.ResourceID}</code>
                  <p>
                    <code>{r.OperationID}</code>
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
            setAfter("");
            void q.refetch();
          }}
        >
          Đọc lại từ đầu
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
