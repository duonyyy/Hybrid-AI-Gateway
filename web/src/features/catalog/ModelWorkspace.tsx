import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import type {
  ModelPage,
  ModelVersionPage,
  EndpointPage,
  PricingPage,
  ModelVersion,
} from "../../lib/api/contract";
import { useRead } from "../../lib/api/hooks";
import { ErrorBox, Table, Inspect } from "../../components/common";
import { PageControls } from "../../components/PageControls";
import { CopyID, EndpointDetails, PriceDetails } from "./Relations";

export function ModelWorkspace() {
  const [params, setParams] = useSearchParams();
  const id = params.get("model_id") ?? "";
  const modelAfter = params.get("model_after") ?? "";
  const after = params.get("version_after") ?? "";
  const selected = params.get("version_id") ?? "";
  const models = useRead<ModelPage>(
    `/gateway-admin/models?after=${encodeURIComponent(modelAfter)}&model_id=`,
    "ModelPage",
    !!id,
  );
  const versions = useRead<ModelVersionPage>(
    `/gateway-admin/model-versions?after=${encodeURIComponent(after)}&model_id=${encodeURIComponent(id)}`,
    "ModelVersionPage",
    !!id,
  );
  const model = models.data?.data?.find((m) => m.id === id);
  const version = versions.data?.data?.find((v) => v.id === selected);
  function update(values: Record<string, string>) {
    const next = new URLSearchParams(params);
    Object.entries(values).forEach(([k, v]) =>
      v ? next.set(k, v) : next.delete(k),
    );
    setParams(next);
  }
  return (
    <>
      <nav className="actions" aria-label="Đường dẫn mô hình">
        <Link to="/catalog?resource=models">Danh sách mô hình</Link>
        {model?.project_id && (
          <Link to={`/projects?id=${encodeURIComponent(model.project_id)}`}>
            Project của mô hình
          </Link>
        )}
      </nav>
      <h1>{model?.name ?? "Chi tiết mô hình"}</h1>
      {!id ? (
        <p>
          Chọn mô hình trong Catalog để xem phiên bản, endpoint và bảng giá.
        </p>
      ) : (
        <>
          <CopyID id={id} label="Model ID" />
          <ErrorBox error={models.error} />
          {models.isPending && <p role="status">Đang tải mô hình…</p>}
          {models.isSuccess && !model && (
            <p>
              Chưa đọc được tên mô hình trong trang Catalog được chỉ định. Các
              mục bên dưới vẫn được API kiểm tra quyền riêng.
            </p>
          )}
          {model && (
            <p>
              {model.active ? "Hoạt động" : "Đã tắt"} ·{" "}
              {model.visible ? "Hiển thị mô hình" : "Ẩn mô hình"}
            </p>
          )}
          <section>
            <h2>Phiên bản mô hình</h2>
            <p>
              Mỗi trang tối đa 100 phiên bản của mô hình này. Chọn phiên bản để
              xem endpoint và bảng giá trong cùng ngữ cảnh.
            </p>
            <ErrorBox error={versions.error} />
            {versions.isPending && <p role="status">Đang tải phiên bản…</p>}
            {versions.isSuccess && (
              <Table
                rows={versions.data.data ?? []}
                empty="Trang này chưa có phiên bản mô hình."
                columns={[
                  {
                    label: "Phiên bản",
                    cell: (v) => (
                      <>
                        <button
                          type="button"
                          aria-pressed={selected === v.id}
                          onClick={() => update({ version_id: v.id })}
                        >
                          {v.version}
                        </button>
                        <CopyID id={v.id} label="Version ID" />
                      </>
                    ),
                  },
                  {
                    label: "Trạng thái",
                    cell: (v) => (v.active ? "Hoạt động" : "Đã tắt"),
                  },
                ]}
              />
            )}
            <PageControls
              after={after}
              next={versions.data?.next_after}
              pending={versions.isFetching}
              onPage={(cursor) =>
                update({ version_after: cursor, version_id: "" })
              }
              onReload={() => void versions.refetch()}
            />
            <Link
              to={`/catalog?resource=model-versions&model_id=${encodeURIComponent(id)}`}
            >
              Quản lý phiên bản của mô hình
            </Link>
          </section>
          {selected ? (
            <VersionResources
              key={selected}
              modelID={id}
              versionID={selected}
              version={version}
            />
          ) : (
            <p>Chọn một phiên bản bên trên để xem endpoint và bảng giá.</p>
          )}
        </>
      )}
    </>
  );
}

function VersionResources({
  modelID,
  versionID,
  version,
}: {
  modelID: string;
  versionID: string;
  version?: ModelVersion;
}) {
  const [afterE, setAfterE] = useState(""),
    [afterP, setAfterP] = useState(""),
    [endpointID, setEndpointID] = useState("");
  const endpoints = useRead<EndpointPage>(
    `/gateway-admin/endpoints?after=${encodeURIComponent(afterE)}`,
    "EndpointPage",
  );
  const prices = useRead<PricingPage>(
    `/gateway-admin/model-pricing?after=${encodeURIComponent(afterP)}`,
    "PricingPage",
  );
  return (
    <div>
      <h2>Phiên bản đang xem · {version?.version ?? versionID}</h2>
      {!version && (
        <p>
          Tên phiên bản chưa có trong trang đang đọc. ID phiên bản được giữ để
          đối chiếu.
        </p>
      )}
      {version && (
        <details>
          <summary>Thông tin kỹ thuật phiên bản</summary>
          <Inspect data={version} />
        </details>
      )}
      <section>
        <h3>Endpoint của phiên bản</h3>
        <p>
          Lọc theo mô hình và phiên bản trong trang endpoint đang đọc. Trang
          rỗng có thể vẫn còn trang tiếp theo.
        </p>
        <ErrorBox error={endpoints.error} />
        {endpoints.isPending && <p role="status">Đang tải endpoint…</p>}
        {endpoints.isSuccess && (
          <Table
            rows={(endpoints.data.data ?? []).filter(
              (e) => e.model_id === modelID && e.version_id === versionID,
            )}
            empty="Trang này chưa có endpoint khớp phiên bản đang xem."
            columns={[
              {
                label: "Khu vực",
                cell: (e) => (
                  <>
                    <strong>{e.region}</strong>
                    <CopyID id={e.id} label="Endpoint ID" />
                  </>
                ),
              },
              {
                label: "Trạng thái",
                cell: (e) => (e.active ? "Hoạt động" : "Đã tắt"),
              },
              {
                label: "Thao tác",
                cell: (e) => (
                  <button type="button" onClick={() => setEndpointID(e.id)}>
                    Xem endpoint
                  </button>
                ),
              },
            ]}
          />
        )}
        <PageControls
          after={afterE}
          next={endpoints.data?.next_after}
          pending={endpoints.isFetching}
          onPage={(cursor) => {
            setEndpointID("");
            setAfterE(cursor);
          }}
          onReload={() => void endpoints.refetch()}
        />
        {endpointID && <EndpointDetails id={endpointID} compact />}
      </section>
      <section>
        <h3>Bảng giá của phiên bản</h3>
        <p>
          Lọc trong trang bảng giá đang đọc. Đây là giá cấu hình, chưa phải chi
          phí sử dụng thực tế.
        </p>
        <ErrorBox error={prices.error} />
        {prices.isPending && <p role="status">Đang tải bảng giá…</p>}
        {prices.isSuccess && (
          <>
            {(prices.data.data ?? [])
              .filter(
                (p) => p.model_id === modelID && p.version_id === versionID,
              )
              .map((p) => (
                <PriceDetails key={p.id} price={p} />
              ))}
            {!(prices.data.data ?? []).some(
              (p) => p.model_id === modelID && p.version_id === versionID,
            ) && <p>Trang này chưa có bảng giá khớp phiên bản đang xem.</p>}
          </>
        )}
        <PageControls
          after={afterP}
          next={prices.data?.next_after}
          pending={prices.isFetching}
          onPage={setAfterP}
          onReload={() => void prices.refetch()}
        />
      </section>
    </div>
  );
}
