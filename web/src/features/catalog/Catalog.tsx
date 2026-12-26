import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import type {
  Provider,
  Model,
  ModelVersion,
  Endpoint,
  Pricing,
  Credential,
} from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import { int64 } from "../../lib/api/client";
import {
  ErrorBox,
  Field,
  Form,
  Input,
  Check,
  Inspect,
  Table,
  value,
} from "../../components/common";
import {
  CopyID,
  EndpointIdentity,
  EndpointDetails,
  PriceDetails,
  ModelRelations,
} from "./Relations";
import { ModelWorkspace } from "./ModelWorkspace";
import { ResourceField, VersionField } from "./ResourceField";
import { Capabilities, capabilities } from "./Capabilities";
type Row = Provider | Model | ModelVersion | Endpoint | Pricing | Credential;
type Page = { data: Row[] | null; next_after?: string; limit: number };
const resources = [
  ["providers", "Provider", "Provider"],
  ["provider-credentials", "Tham chiếu xác thực", "Credential"],
  ["models", "Mô hình", "Model"],
  ["model-versions", "Phiên bản mô hình", "ModelVersion"],
  ["endpoints", "Endpoint", "Endpoint"],
  ["model-pricing", "Bảng giá", "Pricing"],
] as const;
const redacted: Record<string, string> = {
  "provider-credentials": "reference",
  "model-versions": "upstream_model",
  endpoints: "base_url, credential_id, policy_id, capacity_domain",
};
export function Catalog() {
  const [params, setParams] = useSearchParams();
  if (params.get("view") === "model")
    return <ModelWorkspace key={params.get("model_id")} />;
  const resource =
    resources.find(([r]) => r === params.get("resource"))?.[0] ?? "providers";
  return (
    <>
      <h1>Catalog</h1>
      <p>
        Đăng ký provider và mô hình, sau đó tạo phiên bản để cấu hình endpoint
        và bảng giá. Bật một mục trong Catalog chưa kích hoạt việc gọi mô hình.
      </p>
      <nav className="tabs" aria-label="Danh mục cấu hình">
        {resources.map(([r, l]) => (
          <button
            key={r}
            aria-pressed={r === resource}
            onClick={() => setParams({ resource: r })}
          >
            {l}
          </button>
        ))}
      </nav>
      <CatalogResource
        key={resource + ":" + (params.get("model_id") || "")}
        resource={resource}
      />
    </>
  );
}
function CatalogResource({ resource }: { resource: string }) {
  const [params, setParams] = useSearchParams(),
    [after, setAfter] = useState(""),
    [detail, setDetail] = useState<Row | null>(null),
    [localError, setLocalError] = useState(""),
    [credentialReset, resetCredential] = useState(0);
  const modelID = params.get("model_id") || "",
    historyID = params.get("history_id") || "";
  const descriptor = resources.find((r) => r[0] === resource) ?? resources[0],
    schema = descriptor[2];
  const q = useRead<Page>(
      `/gateway-admin/${resource}?after=${encodeURIComponent(after)}&model_id=${encodeURIComponent(modelID)}`,
      schema + "Page",
      resource !== "model-versions" || !!modelID,
    ),
    w = useWrite();
  const history = useRead<unknown>(
    `/gateway-admin/${resource}/${encodeURIComponent(historyID)}${resource === "endpoints" ? "/history" : ""}`,
    resource === "endpoints" ? "TargetHistory" : "Pricing",
    !!historyID && (resource === "endpoints" || resource === "model-pricing"),
  );
  const title = descriptor[1];
  const listEnabled = resource !== "model-versions" || !!modelID;
  return (
    <>
      <ErrorBox error={q.error} />
      <ErrorBox error={w.error} />
      {redacted[resource] && (
        <p>
          Gateway ẩn các trường <code>{redacted[resource]}</code>. Bạn không thể
          xem lại các giá trị này tại đây.
        </p>
      )}
      {resource === "model-versions" && (
        <Form
          submit="Xem phiên bản"
          onSubmit={(f) => {
            setParams({ resource, model_id: value(f, "model_id") });
            setAfter("");
          }}
        >
          <ResourceField source="models" name="model_id" selected={modelID} />
        </Form>
      )}
      {q.isFetching && <p role="status">Đang tải…</p>}
      {q.isSuccess && (
        <Table
          empty={
            after
              ? "Đã hết danh sách. Chọn Về trang đầu để xem lại."
              : `Chưa có mục nào trong danh sách ${title}.`
          }
          rows={q.data.data ?? []}
          columns={[
            {
              label: title,
              cell: (r) => (
                <>
                  {"region" in r ? (
                    <EndpointIdentity endpoint={r} />
                  ) : (
                    <>
                      <strong>
                        {"name" in r ? (
                          resource === "models" ? (
                            <Link
                              to={`/catalog?view=model&model_id=${encodeURIComponent(r.id)}&model_after=${encodeURIComponent(after)}`}
                            >
                              {r.name}
                            </Link>
                          ) : (
                            r.name
                          )
                        ) : "version" in r ? (
                          "currency" in r ? (
                            `${r.currency} · Bản ${r.version}`
                          ) : (
                            String(r.version)
                          )
                        ) : (
                          "Thông tin xác thực"
                        )}
                      </strong>
                      <CopyID id={r.id} />
                    </>
                  )}
                </>
              ),
            },
            {
              label: "Trạng thái",
              cell: (r) => (
                <>
                  {r.active ? "Hoạt động" : "Đã tắt"}
                  <p>Revision {String(r.revision)}</p>
                </>
              ),
            },
            {
              label: "Thao tác",
              cell: (r) => (
                <div className="actions">
                  <button onClick={() => setDetail(r)}>Chi tiết</button>
                  {resource === "models" && (
                    <Link
                      to={`/catalog?view=model&model_id=${encodeURIComponent(r.id)}&model_after=${encodeURIComponent(after)}`}
                    >
                      Mở mô hình
                    </Link>
                  )}
                  {resource === "models" && (
                    <button
                      onClick={() =>
                        setParams({
                          resource: "model-versions",
                          model_id: r.id,
                        })
                      }
                    >
                      Xem phiên bản
                    </button>
                  )}
                  <button
                    disabled={w.pending}
                    onClick={() => {
                      setDetail(null);
                      void w.run(
                        `/gateway-admin/${resource}/${r.id}/state`,
                        schema,
                        "PATCH",
                        { revision: r.revision, active: !r.active },
                      );
                    }}
                  >
                    {r.active ? "Tắt" : "Bật"}
                  </button>
                  {resource === "models" && "visible" in r && (
                    <button
                      disabled={w.pending}
                      onClick={() => {
                        setDetail(null);
                        void w.run(
                          `/gateway-admin/models/${r.id}/visibility`,
                          "Model",
                          "PATCH",
                          { revision: r.revision, visible: !r.visible },
                        );
                      }}
                    >
                      {r.visible ? "Ẩn mô hình" : "Hiện mô hình"}
                    </button>
                  )}
                  {(resource === "endpoints" ||
                    resource === "model-pricing") && (
                    <button
                      onClick={() => setParams({ resource, history_id: r.id })}
                    >
                      Xem lịch sử
                    </button>
                  )}
                </div>
              ),
            },
          ]}
        />
      )}
      {listEnabled && (
        <div className="actions">
          <button
            onClick={() => {
              setDetail(null);
              if (after) setAfter("");
              else void q.refetch();
            }}
          >
            {after ? "Về trang đầu" : "Tải lại danh sách"}
          </button>
          <button
            disabled={!q.data?.next_after || q.isFetching}
            onClick={() => setAfter(q.data!.next_after!)}
          >
            Trang tiếp
          </button>
        </div>
      )}
      {detail !== null && (
        <details open>
          <summary>Chi tiết · {detail.id}</summary>
          {"region" in detail ? (
            <EndpointDetails id={detail.id} />
          ) : (
            <>
              {"currency" in detail && <PriceDetails price={detail} />}
              <ModelRelations
                modelID={
                  "model_id" in detail
                    ? detail.model_id
                    : resource === "models"
                      ? detail.id
                      : undefined
                }
                providerID={
                  "provider_id" in detail ? detail.provider_id : undefined
                }
                versionID={
                  "version_id" in detail ? detail.version_id : undefined
                }
              />
              <details>
                <summary>Dữ liệu kỹ thuật</summary>
                <Inspect data={detail} />
              </details>
            </>
          )}
        </details>
      )}
      {(resource === "endpoints" || resource === "model-pricing") && (
        <section>
          <h2>Tra cứu lịch sử</h2>
          <Form
            key={historyID}
            submit="Tra cứu"
            onSubmit={(f) =>
              setParams({ resource, history_id: value(f, "history_id") })
            }
          >
            <Input
              name="history_id"
              label={"ID · " + title}
              defaultValue={historyID}
            />
          </Form>
          <ErrorBox error={history.error} />
          {history.isFetching && <p role="status">Đang tải lịch sử…</p>}
          {history.isSuccess &&
            (resource === "endpoints" ? (
              <EndpointDetails id={historyID} />
            ) : (
              <>
                <PriceDetails price={history.data as Pricing} />
                <details>
                  <summary>Dữ liệu kỹ thuật</summary>
                  <Inspect data={history.data} />
                </details>
              </>
            ))}
        </section>
      )}
      <section>
        <h2>Tạo {title.toLowerCase()}</h2>
        {["model-versions", "model-pricing"].includes(resource) && (
          <p>Sau khi tạo, bạn cần tạo bản mới nếu muốn thay đổi nội dung.</p>
        )}
        {localError && (
          <p className="error" role="alert">
            {localError}
          </p>
        )}
        <Form
          submit={"Tạo " + title.toLowerCase()}
          pending={w.pending}
          onSubmit={(f, el) => {
            setLocalError("");
            let body: unknown;
            try {
              switch (resource) {
                case "providers":
                  body = { name: value(f, "name"), kind: value(f, "kind") };
                  break;
                case "provider-credentials":
                  body = {
                    provider_id: value(f, "provider_id"),
                    reference: value(f, "reference"),
                  };
                  break;
                case "models":
                  body = {
                    name: value(f, "name"),
                    provider_id: value(f, "provider_id"),
                    project_id: value(f, "project_id"),
                    visible: f.has("visible"),
                    capabilities: capabilities(f),
                  };
                  break;
                case "model-versions":
                  body = {
                    model_id: value(f, "model_id"),
                    version: value(f, "version"),
                    upstream_model: value(f, "upstream_model"),
                    capabilities: capabilities(f),
                    usage_reporting: value(f, "usage_reporting"),
                  };
                  break;
                case "endpoints":
                  body = {
                    ...Object.fromEntries(
                      [
                        "version_id",
                        "credential_id",
                        "base_url",
                        "policy_id",
                        "region",
                        "capacity_domain",
                        "usage_reporting",
                      ].map((k) => [k, value(f, k)]),
                    ),
                    capabilities: capabilities(f),
                  };
                  break;
                case "model-pricing":
                  body = {
                    version_id: value(f, "version_id"),
                    currency: value(f, "currency"),
                    effective_from: value(f, "effective_from"),
                    ...Object.fromEntries(
                      [
                        "version",
                        "unit_tokens",
                        "input_micros",
                        "output_micros",
                        "cache_micros",
                        "reasoning_micros",
                      ].map((k) => [k, int64(value(f, k))]),
                    ),
                  };
                  break;
              }
            } catch {
              setLocalError(
                "Kiểm tra số token, phiên bản và đơn giá. Mỗi giá trị phải là số nguyên trong phạm vi int64.",
              );
              return;
            }
            // Clear redacted inputs immediately, including uncertain outcomes.
            if (resource === "endpoints") resetCredential((n) => n + 1);
            for (const k of [
              "reference",
              "upstream_model",
              "base_url",
              "credential_id",
            ]) {
              const input = el.elements.namedItem(k);
              if (input instanceof HTMLInputElement) input.value = "";
            }
            void w
              .run<Row>(`/gateway-admin/${resource}`, schema, "POST", body)
              .then((v) => {
                if (v) {
                  setDetail(v);
                  if (
                    resource === "model-versions" &&
                    "model_id" in v &&
                    v.model_id !== modelID
                  )
                    setParams({ resource, model_id: v.model_id });
                  setAfter("");
                }
              });
          }}
        >
          {(resource === "providers" || resource === "models") && (
            <Input name="name" label="Tên" />
          )}
          {resource === "providers" && (
            <Field label="Loại provider">
              <select name="kind">
                {[
                  "vllm",
                  "sglang",
                  "ollama",
                  "openai",
                  "anthropic",
                  "gemini",
                  "openai-compatible",
                ].map((k) => (
                  <option key={k}>{k}</option>
                ))}
              </select>
            </Field>
          )}
          {(resource === "provider-credentials" || resource === "models") && (
            <ResourceField source="providers" name="provider_id" />
          )}
          {resource === "provider-credentials" && (
            <>
              <p>
                Nhập đường dẫn <code>secret://</code> do quản trị viên cung cấp.
                Không dán API key của provider vào đây.
              </p>
              <Input name="reference" label="Đường dẫn tham chiếu" />
            </>
          )}
          {resource === "models" && (
            <>
              <ResourceField source="projects" name="project_id" optional />
              <Check name="visible" label="Hiển thị mô hình" defaultChecked />
            </>
          )}
          {resource === "model-versions" && (
            <>
              <ResourceField
                source="models"
                name="model_id"
                selected={modelID}
              />
              <Input name="version" label="Tên phiên bản" />
              <Input name="upstream_model" label="Tên mô hình tại provider" />
            </>
          )}
          {(resource === "endpoints" || resource === "model-pricing") && (
            <VersionField />
          )}
          {resource === "endpoints" && (
            <>
              <ResourceField
                key={credentialReset}
                source="provider-credentials"
                name="credential_id"
                optional
              />
              <Input name="base_url" label="URL gốc được phép" type="url" />
              <Input name="policy_id" label="ID quy tắc cho phép endpoint" />
              <Input name="region" label="Khu vực" defaultValue="local" />
              <Input
                name="capacity_domain"
                label="Nhóm dùng chung công suất (capacity domain)"
              />
            </>
          )}
          {["models", "model-versions", "endpoints"].includes(resource) && (
            <Capabilities />
          )}
          {["model-versions", "endpoints"].includes(resource) && (
            <Field label="Báo cáo mức sử dụng">
              <select name="usage_reporting">
                <option>optional</option>
                <option>available</option>
                <option>unavailable</option>
              </select>
            </Field>
          )}
          {resource === "model-pricing" && (
            <>
              <Input
                name="version"
                label="Phiên bản bảng giá (số nguyên)"
                defaultValue="1"
              />
              <Input name="currency" label="Mã tiền tệ" defaultValue="USD" />
              <Input
                name="unit_tokens"
                label="Số token mỗi đơn vị tính giá"
                defaultValue="1000000"
              />
              <p>
                Nhập đơn giá bằng số nguyên. Một micro bằng một phần triệu đơn
                vị tiền tệ.
              </p>
              {Object.entries({
                input: "Đầu vào",
                output: "Đầu ra",
                cache: "Bộ nhớ đệm",
                reasoning: "Suy luận",
              }).map(([k, label]) => (
                <Input
                  key={k}
                  name={k + "_micros"}
                  label={label + " (micro)"}
                  defaultValue="0"
                />
              ))}
              <Input
                name="effective_from"
                label="Có hiệu lực từ (RFC3339 UTC)"
                defaultValue={new Date().toISOString()}
              />
            </>
          )}
        </Form>
      </section>
    </>
  );
}
