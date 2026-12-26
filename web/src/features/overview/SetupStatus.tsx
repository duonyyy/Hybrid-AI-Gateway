import { Link } from "react-router-dom";
import type {
  ProviderPage,
  ModelPage,
  EndpointPage,
  PricingPage,
  ProjectPage,
} from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox } from "../../components/common";

export function SetupStatus() {
  const projects = useRead<ProjectPage>(
    "/gateway-admin/projects",
    "ProjectPage",
  );
  const providers = useRead<ProviderPage>(
    "/gateway-admin/providers?after=&model_id=",
    "ProviderPage",
  );
  const models = useRead<ModelPage>(
    "/gateway-admin/models?after=&model_id=",
    "ModelPage",
  );
  const endpoints = useRead<EndpointPage>(
    "/gateway-admin/endpoints?after=",
    "EndpointPage",
  );
  const prices = useRead<PricingPage>(
    "/gateway-admin/model-pricing?after=",
    "PricingPage",
  );
  const resources = [
    {
      label: "Project",
      q: projects,
      to: "/projects",
      action: "Quản lý project",
      optional: true,
    },
    {
      label: "Provider",
      q: providers,
      to: "/catalog?resource=providers",
      action: "Quản lý provider",
    },
    {
      label: "Mô hình",
      q: models,
      to: "/catalog?resource=models",
      action: "Quản lý mô hình",
    },
    {
      label: "Endpoint",
      q: endpoints,
      to: "/catalog?resource=endpoints",
      action: "Quản lý endpoint",
    },
    {
      label: "Bảng giá",
      q: prices,
      to: "/catalog?resource=model-pricing",
      action: "Quản lý bảng giá",
    },
  ];
  const failed = resources.find((r) => r.q.isError);
  const pending = resources.some((r) => r.q.isPending);
  const empty = resources.find(
    (r) => !r.optional && r.q.isSuccess && !r.q.data.data?.length,
  );
  return (
    <section>
      <h2>Tình trạng thiết lập</h2>
      <p>
        Chỉ phản ánh trang đầu, tối đa 100 mục mỗi danh sách, trong phạm vi API
        key được phép đọc. Đây không phải tổng tài nguyên toàn hệ thống.
      </p>
      <ul className="setup-status">
        {resources.map((r) => (
          <li key={r.label}>
            <strong>{r.label}</strong>
            <div>
              {r.q.isPending && <p role="status">Đang tải…</p>}
              <ErrorBox error={r.q.error} />
              {r.q.isSuccess && (
                <p>
                  {r.q.data.data?.length
                    ? `Đã đọc ${r.q.data.data.length} mục trong trang đầu, ${r.q.data.data.filter((x) => x.active).length} mục đang hoạt động.`
                    : "Trang đầu chưa có mục nào được trả về."}
                </p>
              )}
              <Link to={r.to}>{r.action}</Link>
            </div>
          </li>
        ))}
      </ul>
      <h3>Bước tiếp theo đề xuất</h3>
      {failed ? (
        <p>
          Chưa đánh giá được đầy đủ. Kiểm tra thông báo lỗi ở {failed.label},
          xác nhận quyền truy cập rồi{" "}
          <button type="button" onClick={() => void failed.q.refetch()}>
            Tải lại {failed.label}
          </button>
          .
        </p>
      ) : pending ? (
        <p role="status">Đang kiểm tra dữ liệu thiết lập…</p>
      ) : empty ? (
        <p>
          Chưa thấy {empty.label.toLowerCase()} trong trang đầu.{" "}
          <Link to={empty.to}>Kiểm tra danh sách và đăng ký nếu cần</Link>.
        </p>
      ) : (
        <p>
          Đã thấy cấu hình trong các trang đã đọc.{" "}
          <Link to="/policies">
            Mở Policy để kiểm tra phiên bản và trạng thái xuất bản
          </Link>
          .
        </p>
      )}
    </section>
  );
}
