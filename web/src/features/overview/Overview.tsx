import { useState } from "react";
import { Link } from "react-router-dom";
import type { AliasPage } from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Inspect, Table } from "../../components/common";
export function Overview() {
  const [after, setAfter] = useState(""),
    ready = useRead<unknown>("/gateway-ready"),
    aliases = useRead<AliasPage>(`/gateway-models?after=${after}`, "AliasPage");
  return (
    <>
      <div className="eyebrow">LOCAL MANAGEMENT</div>
      <h1>Tổng quan</h1>
      <p className="lead">Cấu hình gateway của bạn</p>
      <div className="grid">
        <section>
          <h2>Readiness</h2>
          <ErrorBox error={ready.error} />
          {ready.isPending ? (
            <p>Đang kiểm tra…</p>
          ) : (
            ready.isSuccess && <Inspect data={ready.data} />
          )}
          <p>Trạng thái gateway; chưa chứng minh provider khỏe.</p>
        </section>
        <section>
          <h2>Luồng cấu hình</h2>
          <p>
            <Link to="/projects">Tạo project</Link> →{" "}
            <Link to="/catalog">Catalog</Link> →{" "}
            <Link to="/policies">Publish policy</Link>
          </p>
          <p>Console local quản lý M2. Production inference vẫn đóng.</p>
        </section>
      </div>
      <section>
        <h2>Alias công khai</h2>
        <p>Dữ liệu thật từ public listener; cần scope inference:invoke.</p>
        <ErrorBox error={aliases.error} />
        {aliases.isPending && <p>Đang tải…</p>}
        {aliases.isSuccess && (
          <Table
            rows={aliases.data.data ?? []}
            columns={[
              { label: "Alias", cell: (r) => r.id },
              { label: "Metadata", cell: (r) => <Inspect data={r} /> },
            ]}
          />
        )}
        <div className="actions">
          <button
            onClick={() => {
              setAfter("");
              void aliases.refetch();
            }}
          >
            Đọc lại alias
          </button>
          <button
            disabled={!aliases.data?.next_after}
            onClick={() => setAfter(aliases.data!.next_after!)}
          >
            Trang tiếp
          </button>
        </div>
      </section>
    </>
  );
}
