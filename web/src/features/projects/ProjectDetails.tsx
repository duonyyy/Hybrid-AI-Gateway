import { useState } from "react";
import { Link } from "react-router-dom";
import type { Project, KeyPage, ModelPage } from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Table } from "../../components/common";
import { PageControls } from "../../components/PageControls";
import { CopyID } from "../catalog/Relations";

export function ProjectDetails({
  id,
  project,
  loading,
  error,
}: {
  id: string;
  project?: Project;
  loading: boolean;
  error: unknown;
}) {
  const [after, setAfter] = useState("");
  const keys = useRead<KeyPage>(
    "/gateway-admin/api-keys",
    "KeyPage",
    !!project,
  );
  const models = useRead<ModelPage>(
    `/gateway-admin/models?after=${encodeURIComponent(after)}&model_id=`,
    "ModelPage",
    !!project,
  );
  return (
    <>
      <Link to="/projects">Về danh sách project</Link>
      <h1>{project?.name ?? "Chi tiết project"}</h1>
      <ErrorBox error={error} />
      {loading && <p role="status">Đang tải project…</p>}
      {!loading && !error && !project && (
        <p>
          Project này không có trong danh sách tối đa 100 project mà API key
          hiện tại đọc được. API chưa hỗ trợ tra riêng project theo ID hoặc tải
          thêm project.
        </p>
      )}
      {project && (
        <>
          <CopyID id={id} label="Project ID" />
          <p>{project.active ? "Hoạt động" : "Đã tắt"}</p>
          <section>
            <h2>API key của project</h2>
            <p>
              Lọc trong tối đa 100 API key mà bạn được xem. Danh sách này có thể
              chưa đầy đủ.
            </p>
            <ErrorBox error={keys.error} />
            {keys.isPending && <p role="status">Đang tải API key…</p>}
            {keys.isSuccess && (
              <Table
                rows={(keys.data.data ?? []).filter((k) => k.project_id === id)}
                empty="Chưa thấy API key thuộc project trong dữ liệu đã tải."
                columns={[
                  {
                    label: "API key",
                    cell: (k) => <CopyID id={k.id} label="Key ID" />,
                  },
                  { label: "Quyền", cell: (k) => (k.scopes ?? []).join(", ") },
                  {
                    label: "Trạng thái",
                    cell: (k) =>
                      k.revoked_at
                        ? "Đã thu hồi"
                        : k.expires_at
                          ? "Hết hạn vào " + k.expires_at
                          : "Không đặt ngày hết hạn",
                  },
                ]}
              />
            )}
            <Link to={`/keys?project_id=${encodeURIComponent(id)}`}>
              Quản lý API key của project
            </Link>
          </section>
          <section>
            <h2>Mô hình của project</h2>
            <p>
              Chỉ lọc trong trang Catalog đang đọc. Dùng Trang tiếp để xem các
              mục còn lại mà bạn được phép truy cập.
            </p>
            <ErrorBox error={models.error} />
            {models.isPending && <p role="status">Đang tải mô hình…</p>}
            {models.isSuccess && (
              <Table
                rows={(models.data.data ?? []).filter(
                  (m) => m.project_id === id,
                )}
                empty="Trang này chưa có mô hình thuộc project."
                columns={[
                  {
                    label: "Mô hình",
                    cell: (m) => (
                      <>
                        <Link
                          to={`/catalog?view=model&model_id=${encodeURIComponent(m.id)}&model_after=${encodeURIComponent(after)}&project_id=${encodeURIComponent(id)}`}
                        >
                          {m.name}
                        </Link>
                        <CopyID id={m.id} label="Model ID" />
                      </>
                    ),
                  },
                  {
                    label: "Trạng thái",
                    cell: (m) => (m.active ? "Hoạt động" : "Đã tắt"),
                  },
                ]}
              />
            )}
            <PageControls
              after={after}
              next={models.data?.next_after}
              pending={models.isFetching}
              onPage={setAfter}
              onReload={() => void models.refetch()}
            />
          </section>
          <section>
            <h2>Policy liên quan</h2>
            <p>
              API hiện chưa hỗ trợ liệt kê policy theo project. Bạn có thể mở
              policy đã biết bằng ID và kiểm tra phạm vi của policy đó.
            </p>
            <Link to="/policies">Mở Policy</Link>
          </section>
        </>
      )}
    </>
  );
}
