import { useState } from "react";
import { Link } from "react-router-dom";
import type { AliasPage } from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Inspect, Table } from "../../components/common";
import { SetupStatus } from "./SetupStatus";
export function Overview() {
  const [after, setAfter] = useState(""),
    ready = useRead<{
      status?: string;
      mode?: string;
      production_dispatch?: boolean;
    }>("/gateway-ready"),
    aliases = useRead<AliasPage>(
      `/gateway-models?after=${encodeURIComponent(after)}`,
      "AliasPage",
    );
  return (
    <>
      <h1>Tổng quan</h1>
      <div className="grid">
        <section>
          <h2>Trạng thái gateway</h2>
          <ErrorBox error={ready.error} />
          {ready.isPending && <p role="status">Đang kiểm tra…</p>}
          {ready.isSuccess && (
            <>
              <strong>
                {ready.data?.status === "ready"
                  ? "Gateway sẵn sàng"
                  : "Chưa xác định trạng thái gateway"}
              </strong>
              {ready.data?.production_dispatch === false && (
                <p>
                  Chức năng gọi mô hình trên môi trường production đang tắt.
                </p>
              )}
              <details>
                <summary>Chi tiết kiểm tra</summary>
                <p>Kiểm tra này không đánh giá kết nối tới từng provider.</p>
                <Inspect data={ready.data} />
              </details>
            </>
          )}
          <button
            disabled={ready.isFetching}
            onClick={() => void ready.refetch()}
          >
            Kiểm tra lại
          </button>
        </section>
        <section>
          <h2>Thiết lập gateway</h2>
          <p>
            <Link to="/projects">Quản lý project</Link> hoặc{" "}
            <Link to="/keys">cấp API key</Link> cho ứng dụng.
          </p>
          <p>
            <Link to="/catalog">Cấu hình mô hình và bảng giá</Link> trong
            Catalog, sau đó <Link to="/policies">tạo và xuất bản policy</Link>.
          </p>
        </section>
      </div>
      <SetupStatus />
      <section>
        <h2>Alias công khai</h2>
        <p>
          Danh sách chỉ gồm alias API key này được phép xem. API hiện chưa liệt
          kê mọi policy và phiên bản nên chưa thể tổng hợp trạng thái xuất bản
          của tất cả policy.
        </p>
        <p>
          Ứng dụng dùng các tên này để tham chiếu mô hình. Cần quyền{" "}
          <code>inference:invoke</code> để xem danh sách.
        </p>
        <ErrorBox error={aliases.error} />
        {aliases.isPending && <p role="status">Đang tải alias…</p>}
        {aliases.isSuccess && (
          <Table
            empty={
              after
                ? "Đã hết danh sách alias."
                : "Chưa có alias công khai cho API key này."
            }
            rows={aliases.data.data ?? []}
            columns={[
              { label: "Alias", cell: (r) => r.id },
              {
                label: "Chi tiết",
                cell: (r) => (
                  <details>
                    <summary>Xem thông tin</summary>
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
              else void aliases.refetch();
            }}
          >
            {after ? "Về trang đầu" : "Tải lại alias"}
          </button>
          <button
            disabled={!aliases.data?.next_after || aliases.isFetching}
            onClick={() => setAfter(aliases.data!.next_after!)}
          >
            Trang tiếp
          </button>
        </div>
      </section>
      <section>
        <h2>Dữ liệu vận hành</h2>
        <p>
          API hiện chưa cung cấp báo cáo yêu cầu, lỗi, độ trễ và chi phí sử dụng
          cho console. Các số liệu này cần backend thu thập và tổng hợp trước
          khi hiển thị.
        </p>
      </section>
    </>
  );
}
