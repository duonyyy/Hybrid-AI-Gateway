import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import type {
  Policy,
  PolicyVersion,
  CreatedPolicyVersion,
  EndpointPage,
  PricingPage,
  PolicySpec,
} from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import { int64 } from "../../lib/api/client";
import {
  Check,
  ErrorBox,
  Field,
  Form,
  Input,
  Inspect,
  value,
} from "../../components/common";
import { Capabilities, capabilities } from "../catalog/Capabilities";
export function Policies() {
  const [params, setParams] = useSearchParams();
  const id = params.get("id") || "",
    versionID = params.get("version") || "";
  const q = useRead<Policy>(
      `/gateway-admin/policies/${encodeURIComponent(id)}`,
      "Policy",
      !!id,
    ),
    v = useRead<PolicyVersion>(
      `/gateway-admin/policies/${encodeURIComponent(id)}/versions/${encodeURIComponent(versionID)}`,
      "PolicyVersion",
      !!id && !!versionID,
    ),
    w = useWrite();
  const [afterE, setAfterE] = useState(""),
    [afterP, setAfterP] = useState("");
  const endpoints = useRead<EndpointPage>(
      `/gateway-admin/endpoints?after=${afterE}`,
      "EndpointPage",
    ),
    prices = useRead<PricingPage>(
      `/gateway-admin/model-pricing?after=${afterP}`,
      "PricingPage",
    );
  const [draft, setDraft] = useState<PolicySpec | null>(null),
    [candidates, setCandidates] = useState<
      NonNullable<PolicySpec["candidates"]>
    >([]),
    [localError, setLocalError] = useState<unknown>(null);
  return (
    <>
      <h1>Policy</h1>
      <p>
        Tạo mới hoặc mở bằng ID. Lưu ID để mở lại sau reload; API hiện chưa có
        danh sách policy/version.
      </p>
      <ErrorBox
        error={
          localError ||
          q.error ||
          v.error ||
          endpoints.error ||
          prices.error ||
          w.error
        }
      />
      <section>
        <h2>Mở policy</h2>
        <Form
          onSubmit={(f) => {
            setDraft(null);
            setCandidates([]);
            setParams({
              id: value(f, "id"),
              ...(value(f, "version") ? { version: value(f, "version") } : {}),
            });
          }}
        >
          <Input name="id" label="Policy ID" defaultValue={id} />
          <Input
            name="version"
            label="Version ID (tùy chọn)"
            required={false}
            defaultValue={versionID}
          />
        </Form>
      </section>
      <section>
        <h2>Tạo policy</h2>
        <Form
          pending={w.pending}
          onSubmit={(f) => {
            void w
              .run<Policy>("/gateway-admin/policies", "Policy", "POST", {
                name: value(f, "name"),
                project_id: value(f, "project_id"),
              })
              .then((p) => {
                if (p) {
                  setDraft(null);
                  setCandidates([]);
                  setParams({ id: p.id });
                }
              });
          }}
        >
          <Input name="name" label="Tên policy" />
          <Input
            name="project_id"
            label="Project ID (tùy chọn)"
            required={false}
          />
        </Form>
      </section>
      {id && q.isPending && <p>Đang tải policy…</p>}
      {q.data && (
        <section>
          <h2>{q.data.name}</h2>
          <Inspect data={q.data} />
          {q.data.active_version_id && (
            <button
              onClick={() =>
                setParams({ id, version: q.data!.active_version_id! })
              }
            >
              Mở active version
            </button>
          )}
          <h3>Chọn candidate từ catalog thật</h3>
          <Form
            onSubmit={(f) => {
              const ep = endpoints.data?.data?.find(
                  (e) => e.id === value(f, "endpoint"),
                ),
                price = prices.data?.data?.find(
                  (p) => p.id === value(f, "pricing"),
                );
              if (!ep || !price || ep.version_id !== price.version_id) {
                setLocalError(
                  new Error(
                    "Endpoint và pricing phải thuộc cùng model version",
                  ),
                );
                return;
              }
              setLocalError(null);
              setDraft(null);
              setCandidates((old) => [
                ...old.filter((c) => c.endpoint_id !== ep.id),
                {
                  provider_id: ep.provider_id,
                  model_id: ep.model_id,
                  model_version_id: ep.version_id,
                  endpoint_id: ep.id,
                  pricing_id: price.id,
                },
              ]);
            }}
          >
            <Field label="Endpoint">
              <select name="endpoint" required>
                <option value="">Chọn endpoint</option>
                {endpoints.data?.data
                  ?.filter((e) => e.active)
                  .map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.id} · {e.region}
                    </option>
                  ))}
              </select>
            </Field>
            <Field label="Pricing">
              <select name="pricing" required>
                <option value="">Chọn pricing</option>
                {prices.data?.data
                  ?.filter((p) => p.active)
                  .map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.id} · {p.currency} · version {p.version_id}
                    </option>
                  ))}
              </select>
            </Field>
          </Form>
          <div className="actions">
            <button
              onClick={() => {
                setAfterE("");
                setAfterP("");
              }}
            >
              Catalog từ đầu
            </button>
            <button
              disabled={!endpoints.data?.next_after}
              onClick={() => setAfterE(endpoints.data!.next_after!)}
            >
              Endpoint tiếp
            </button>
            <button
              disabled={!prices.data?.next_after}
              onClick={() => setAfterP(prices.data!.next_after!)}
            >
              Pricing tiếp
            </button>
          </div>
          {candidates.map((c) => (
            <div className="candidate" key={c.endpoint_id}>
              <code>{c.endpoint_id}</code>
              <button
                onClick={() => {
                  setDraft(null);
                  setCandidates((old) => old.filter((x) => x !== c));
                }}
              >
                Bỏ candidate
              </button>
            </div>
          ))}
          <h3>Soạn immutable version</h3>
          <Form
            onSubmit={(f) => {
              try {
                if (!candidates.length)
                  throw new Error("Cần thêm candidate trước khi preview");
                const caps = capabilities(f);
                const localOnly = f.has("local_only"),
                  allowCloud = f.has("allow_cloud");
                if (localOnly && allowCloud)
                  throw new Error("Local only không cho phép cloud");
                setLocalError(null);
                setDraft({
                  aliases: value(f, "aliases")
                    .split(/[\s,]+/)
                    .filter(Boolean),
                  allowed_providers: [
                    ...new Set(candidates.map((c) => c.provider_id)),
                  ],
                  allowed_models: [
                    ...new Set(candidates.map((c) => c.model_id)),
                  ],
                  allowed_endpoints: candidates.map((c) => c.endpoint_id),
                  candidates,
                  local_only: localOnly,
                  allow_cloud: allowCloud,
                  regions: value(f, "regions")
                    .split(/[\s,]+/)
                    .filter(Boolean),
                  required_capabilities:
                    caps as PolicySpec["required_capabilities"],
                  strategies: [value(f, "strategy")],
                  fallback_endpoints: f.has("fallback")
                    ? candidates.map((c) => c.endpoint_id)
                    : [],
                  ...(value(f, "currency")
                    ? {
                        spending: {
                          currency: value(f, "currency"),
                          max_request_micros: int64(
                            value(f, "max_request_micros"),
                          ),
                          max_period_micros: int64(
                            value(f, "max_period_micros"),
                          ),
                          period_seconds: int64(value(f, "period_seconds")),
                        },
                      }
                    : {}),
                });
              } catch (e) {
                setLocalError(e);
              }
            }}
          >
            <Input name="aliases" label="Alias (cách nhau bằng dấu phẩy)" />
            <Input name="regions" label="Regions" defaultValue="local" />
            <Check name="local_only" label="Local only" defaultChecked />
            <Check name="allow_cloud" label="Allow cloud" />
            <Check
              name="fallback"
              label="Cho phép fallback trong các candidate đã chọn"
            />
            <Field label="Strategy">
              <select name="strategy">
                {[
                  "direct",
                  "weighted_random",
                  "least_connections",
                  "local_first",
                ].map((s) => (
                  <option key={s}>{s}</option>
                ))}
              </select>
            </Field>
            <Capabilities />
            <details>
              <summary>Spending (tùy chọn, micro-unit)</summary>
              <Input
                name="currency"
                label="Spending currency (để trống nếu không giới hạn)"
                required={false}
              />
              <Input
                name="max_request_micros"
                label="Max request micros"
                required={false}
              />
              <Input
                name="max_period_micros"
                label="Max period micros"
                required={false}
              />
              <Input
                name="period_seconds"
                label="Period seconds"
                required={false}
              />
            </details>
          </Form>
          {draft && (
            <>
              <h3>Preview nội dung version mới</h3>
              <p>
                Đây là nội dung cấu hình, không mô phỏng routing. Tạo version
                theo revision {String(q.data.revision)}.
              </p>
              <Inspect data={draft} />
              <button
                disabled={w.pending}
                onClick={() => {
                  void w
                    .run<CreatedPolicyVersion>(
                      `/gateway-admin/policies/${id}/versions`,
                      "CreatedPolicyVersion",
                      "POST",
                      { expected_revision: q.data!.revision, spec: draft },
                    )
                    .then((r) => {
                      if (r) {
                        setDraft(null);
                        setParams({ id, version: r.version.id });
                      }
                    });
                }}
              >
                Tạo immutable version
              </button>
            </>
          )}
          <h3>Version theo ID</h3>
          <Form
            onSubmit={(f) => setParams({ id, version: value(f, "version") })}
          >
            <Input name="version" label="Version ID" defaultValue={versionID} />
          </Form>
          {v.data && (
            <>
              <Inspect data={v.data} />
              <button
                disabled={w.pending}
                onClick={() => {
                  void w.run(
                    `/gateway-admin/policies/${id}/publish`,
                    "Policy",
                    "POST",
                    {
                      expected_revision: q.data!.revision,
                      version_id: v.data!.id,
                    },
                  );
                }}
              >
                Publish version đang xem
              </button>
            </>
          )}
          <button
            className="danger"
            disabled={w.pending || !q.data.active_version_id}
            onClick={() => {
              void w.run(
                `/gateway-admin/policies/${id}/revoke`,
                "Policy",
                "POST",
                { expected_revision: q.data!.revision },
              );
            }}
          >
            Revoke publication
          </button>
        </section>
      )}
    </>
  );
}
