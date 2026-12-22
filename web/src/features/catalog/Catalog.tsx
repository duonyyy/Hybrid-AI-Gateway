import { useState } from "react";
import { useSearchParams } from "react-router-dom";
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
import { Capabilities, capabilities } from "./Capabilities";
type Row = Provider | Model | ModelVersion | Endpoint | Pricing | Credential;
type Page = { data: Row[] | null; next_after?: string; limit: number };
const resources = [
  ["providers", "Provider", "Provider"],
  ["provider-credentials", "Credential reference", "Credential"],
  ["models", "Model", "Model"],
  ["model-versions", "Model version", "ModelVersion"],
  ["endpoints", "Endpoint", "Endpoint"],
  ["model-pricing", "Pricing", "Pricing"],
] as const;
const redacted: Record<string, string> = {
  "provider-credentials": "reference",
  "model-versions": "upstream_model",
  endpoints: "base_url, credential_id, policy_id, capacity_domain",
};
export function Catalog() {
  const [params, setParams] = useSearchParams();
  const resource = params.get("resource") || "providers";
  return (
    <>
      <h1>Catalog</h1>
      <p>
        Quản lý cấu hình đã lưu. Bật catalog và publish policy chưa kích hoạt
        inference.
      </p>
      <nav className="tabs">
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
      <CatalogResource key={resource} resource={resource} />
    </>
  );
}
function CatalogResource({ resource }: { resource: string }) {
  const [params, setParams] = useSearchParams(),
    [after, setAfter] = useState(""),
    [detail, setDetail] = useState<unknown>(null),
    [localError, setLocalError] = useState<unknown>(null);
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
  return (
    <>
      <ErrorBox error={localError || q.error || w.error || history.error} />
      {redacted[resource] && (
        <p>
          Server đã ẩn các trường {redacted[resource]} trong metadata; không thể
          suy ra chúng là rỗng hoặc khôi phục giá trị.
        </p>
      )}
      {resource === "model-versions" && (
        <Form
          onSubmit={(f) => {
            setParams({ resource, model_id: value(f, "model_id") });
            setAfter("");
          }}
        >
          <Input
            label="Model ID để tải version"
            name="model_id"
            defaultValue={modelID}
          />
        </Form>
      )}
      {q.isFetching && <p role="status">Đang tải…</p>}
      {q.isSuccess && (
        <Table
          rows={q.data.data ?? []}
          columns={[
            {
              label: "Resource",
              cell: (r) => (
                <>
                  <strong>
                    {"name" in r
                      ? r.name
                      : "version" in r
                        ? String(r.version)
                        : r.id}
                  </strong>
                  <p>
                    <code>{r.id}</code>
                  </p>
                </>
              ),
            },
            {
              label: "Trạng thái",
              cell: (r) => (
                <>
                  {r.active ? "Hoạt động" : "Vô hiệu hóa"}
                  <p>Revision {String(r.revision)}</p>
                </>
              ),
            },
            {
              label: "Thao tác",
              cell: (r) => (
                <div className="actions">
                  <button onClick={() => setDetail(r)}>Chi tiết</button>
                  <button
                    disabled={w.pending}
                    onClick={() => {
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
                        void w.run(
                          `/gateway-admin/models/${r.id}/visibility`,
                          "Model",
                          "PATCH",
                          { revision: r.revision, visible: !r.visible },
                        );
                      }}
                    >
                      {r.visible ? "Ẩn model" : "Hiện model"}
                    </button>
                  )}
                  {(resource === "endpoints" ||
                    resource === "model-pricing") && (
                    <button
                      onClick={() => setParams({ resource, history_id: r.id })}
                    >
                      Lịch sử theo ID
                    </button>
                  )}
                </div>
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
          disabled={!q.data?.next_after || q.isFetching}
          onClick={() => setAfter(q.data!.next_after!)}
        >
          Trang tiếp
        </button>
      </div>
      <p>Mỗi trang tối đa 100; cursor có thể dẫn tới trang rỗng.</p>
      {detail !== null && (
        <details open>
          <summary>Metadata server trả về</summary>
          <Inspect data={detail} />
          <p>
            Trường nhạy cảm bị ẩn không có nghĩa là rỗng; không thể khôi phục từ
            metadata này.
          </p>
        </details>
      )}
      {(resource === "endpoints" || resource === "model-pricing") && (
        <section>
          <h2>Đọc dữ liệu lịch sử theo ID</h2>
          <Form
            onSubmit={(f) =>
              setParams({ resource, history_id: value(f, "history_id") })
            }
          >
            <Input
              name="history_id"
              label="Resource ID"
              defaultValue={historyID}
            />
          </Form>
          {history.data !== undefined && <Inspect data={history.data} />}
        </section>
      )}
      <section>
        <h2>Tạo {descriptor[1]}</h2>
        <p>Version và pricing bất biến: tạo bản mới khi thay nội dung.</p>
        <Form
          pending={w.pending}
          onSubmit={(f, el) => {
            setLocalError(null);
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
            } catch (e) {
              setLocalError(e);
              return;
            }
            // Clear redacted inputs immediately, including uncertain outcomes.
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
                  setAfter("");
                }
              });
          }}
        >
          {(resource === "providers" || resource === "models") && (
            <Input name="name" label="Tên" />
          )}
          {resource === "providers" && (
            <Field label="Kind">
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
            <Input name="provider_id" label="Provider ID" />
          )}
          {resource === "provider-credentials" && (
            <>
              <p>
                Nhập reference do operator cung cấp, không nhập cloud API
                secret.
              </p>
              <Input name="reference" label="Credential reference" />
            </>
          )}
          {resource === "models" && (
            <>
              <Input
                name="project_id"
                label="Project ID (tùy chọn)"
                required={false}
              />
              <Check name="visible" label="Visible" defaultChecked />
            </>
          )}
          {resource === "model-versions" && (
            <>
              <Input name="model_id" label="Model ID" defaultValue={modelID} />
              <Input name="version" label="Version" />
              <Input name="upstream_model" label="Upstream model" />
            </>
          )}
          {(resource === "endpoints" || resource === "model-pricing") && (
            <Input name="version_id" label="Model version ID" />
          )}
          {resource === "endpoints" && (
            <>
              <Input
                name="credential_id"
                label="Credential ID (tùy chọn)"
                required={false}
              />
              <Input
                name="base_url"
                label="Base URL theo allowlist"
                type="url"
              />
              <Input name="policy_id" label="Operator policy ID" />
              <Input name="region" label="Region" defaultValue="local" />
              <Input name="capacity_domain" label="Capacity domain" />
            </>
          )}
          {["models", "model-versions", "endpoints"].includes(resource) && (
            <Capabilities />
          )}
          {["model-versions", "endpoints"].includes(resource) && (
            <Field label="Usage reporting">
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
                label="Pricing version (số nguyên)"
                defaultValue="1"
              />
              <Input name="currency" label="Currency" defaultValue="USD" />
              <Input
                name="unit_tokens"
                label="Unit tokens"
                defaultValue="1000000"
              />
              {["input", "output", "cache", "reasoning"].map((k) => (
                <Input
                  key={k}
                  name={k + "_micros"}
                  label={k + " micros (số nguyên chính xác)"}
                  defaultValue="0"
                />
              ))}
              <Input
                name="effective_from"
                label="Effective from (RFC3339 UTC)"
                defaultValue={new Date().toISOString()}
              />
            </>
          )}
        </Form>
      </section>
    </>
  );
}
