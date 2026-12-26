import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import type {
  Policy,
  PolicyVersion,
  CreatedPolicyVersion,
  EndpointPage,
  PricingPage,
  PolicySpec,
  TargetHistory,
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
import { CopyID, EndpointDetails, useModelNames } from "../catalog/Relations";
import { PolicySummary } from "./PolicySummary";
import { ResourceField } from "../catalog/ResourceField";
import { Capabilities, capabilities } from "../catalog/Capabilities";
export function Policies() {
  const [params] = useSearchParams();
  return params.get("id") ? (
    <PolicyEditor key={params.get("id")} />
  ) : (
    <PolicyHome />
  );
}
function PolicyHome() {
  const [, setParams] = useSearchParams();
  const w = useWrite();
  return (
    <>
      <h1>Policy</h1>
      <p>
        Mở bằng ID hoặc tạo policy mới. Lưu đường dẫn để mở lại, vì API chưa hỗ
        trợ danh sách policy.
      </p>
      <ErrorBox error={w.error} />
      <div className="grid">
        <section>
          <h2>Mở policy</h2>
          <Form
            submit="Mở policy"
            onSubmit={(f) =>
              setParams({
                id: value(f, "id"),
                ...(value(f, "version")
                  ? { version: value(f, "version") }
                  : {}),
              })
            }
          >
            <Input name="id" label="Policy ID" />
            <Input
              name="version"
              label="ID phiên bản (tùy chọn)"
              required={false}
            />
          </Form>
        </section>
        <section>
          <h2>Tạo policy</h2>
          <Form
            submit="Tạo policy"
            pending={w.pending}
            onSubmit={(f) => {
              void w
                .run<Policy>("/gateway-admin/policies", "Policy", "POST", {
                  name: value(f, "name"),
                  project_id: value(f, "project_id"),
                })
                .then((p) => {
                  if (p) setParams({ id: p.id });
                });
            }}
          >
            <Input name="name" label="Tên policy" />
            <ResourceField source="projects" name="project_id" optional />
          </Form>
        </section>
      </div>
    </>
  );
}
function PolicyEditor() {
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
  const [step, setStep] = useState(versionID ? 3 : 0);
  const stepsRef = useRef<HTMLElement>(null);
  useEffect(() => {
    stepsRef.current
      ?.querySelector<HTMLElement>(`[data-policy-step="${step}"] h3`)
      ?.focus();
  }, [step, q.isSuccess]);
  const [afterE, setAfterE] = useState(""),
    [afterP, setAfterP] = useState("");
  const endpoints = useRead<EndpointPage>(
      `/gateway-admin/endpoints?after=${encodeURIComponent(afterE)}`,
      "EndpointPage",
      !!q.isSuccess,
    ),
    prices = useRead<PricingPage>(
      `/gateway-admin/model-pricing?after=${encodeURIComponent(afterP)}`,
      "PricingPage",
      !!q.isSuccess,
    );
  const [draft, setDraft] = useState<PolicySpec | null>(null),
    [candidates, setCandidates] = useState<
      NonNullable<PolicySpec["candidates"]>
    >([]),
    [localError, setLocalError] = useState(""),
    [endpointID, setEndpointID] = useState("");
  const models = useModelNames(!!q.isSuccess);
  const selectedHistory = useRead<TargetHistory>(
    `/gateway-admin/endpoints/${encodeURIComponent(endpointID)}/history`,
    "TargetHistory",
    !!endpointID,
  );
  const available = endpoints.data?.data?.filter((e) => e.active) ?? [];
  const endpoint = available.find((e) => e.id === endpointID);
  const matching =
    prices.data?.data?.filter(
      (p) => p.active && p.version_id === endpoint?.version_id,
    ) ?? [];
  const blocked =
    endpoints.isError || prices.isError
      ? "Không tải được danh mục. Kiểm tra quyền catalog:read và tải lại danh sách."
      : endpoints.isPending || prices.isPending
        ? "Đang tải endpoint và bảng giá…"
        : !available.length
          ? "Trang này không có endpoint đang hoạt động. Kiểm tra Catalog hoặc chuyển trang."
          : !endpoint
            ? "Chọn endpoint để xem bảng giá cùng phiên bản mô hình."
            : !matching.length
              ? "Trang này không có bảng giá đang hoạt động cho phiên bản đã chọn. Kiểm tra Catalog hoặc chuyển trang."
              : undefined;
  const published =
    !!q.data?.active_version_id && q.data.active_version_id === v.data?.id;
  return (
    <>
      <h1>Policy</h1>
      <p>
        Lưu đường dẫn sau khi tạo để mở lại đúng policy và phiên bản. Gateway
        chưa hỗ trợ liệt kê tất cả policy.
      </p>
      <ErrorBox error={w.error} />
      <ErrorBox error={q.error} />
      <Link to="/policies">Mở hoặc tạo policy khác</Link>
      {id && q.isPending && <p>Đang tải policy…</p>}
      {q.isSuccess && (
        <section ref={stepsRef}>
          <h2>{q.data.name}</h2>
          <CopyID id={q.data.id} label="Policy ID" />
          <p>Revision {String(q.data.revision)}</p>
          <p role="status">
            {q.data.active_version_id ? (
              <>
                Phiên bản đang xuất bản ·{" "}
                <code>{q.data.active_version_id}</code>
              </>
            ) : (
              "Chưa có phiên bản nào đang xuất bản."
            )}
          </p>
          <details>
            <summary>Thông tin policy</summary>
            <Inspect data={q.data} />
          </details>
          {q.data.active_version_id && !published && (
            <button
              onClick={() => {
                setParams({ id, version: q.data!.active_version_id! });
                setStep(3);
              }}
            >
              Xem phiên bản đang xuất bản
            </button>
          )}
          <details>
            {" "}
            <summary>Mở phiên bản theo ID</summary>
            <Form
              submit="Mở phiên bản"
              key={versionID}
              pending={w.pending}
              onSubmit={(f) => {
                setParams({ id, version: value(f, "version") });
                setStep(3);
              }}
            >
              <Input
                name="version"
                label="ID phiên bản"
                defaultValue={versionID}
              />
            </Form>
          </details>
          <nav className="policy-steps" aria-label="Các bước cấu hình Policy">
            {["Chọn endpoint", "Soạn cấu hình", "Xem trước", "Xuất bản"].map(
              (label, index) => (
                <button
                  type="button"
                  key={label}
                  aria-current={step === index ? "step" : undefined}
                  disabled={
                    w.pending ||
                    (index === 1 && !candidates.length) ||
                    (index === 2 && !draft) ||
                    (index === 3 && !v.isSuccess)
                  }
                  onClick={() => setStep(index)}
                >
                  {index + 1}. {label}
                </button>
              ),
            )}
          </nav>
          <div data-policy-step="0" hidden={step !== 0}>
            <h3 tabIndex={-1}>Chọn endpoint và bảng giá</h3>
            <ErrorBox error={endpoints.error} />
            <ErrorBox error={prices.error} />
            <Form
              submit="Thêm endpoint"
              blocked={blocked}
              pending={w.pending}
              onSubmit={(f) => {
                const ep = endpoint,
                  price = matching.find((p) => p.id === value(f, "pricing"));
                if (!ep || !price || ep.id !== value(f, "endpoint")) return;
                setLocalError("");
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
                <select
                  name="endpoint"
                  required
                  value={endpoint?.id ?? ""}
                  onChange={(e) => setEndpointID(e.target.value)}
                >
                  <option value="">Chọn endpoint</option>
                  {available.map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.id === selectedHistory.data?.endpoint.id
                        ? selectedHistory.data.model.name +
                          " · " +
                          selectedHistory.data.version.version +
                          " · " +
                          e.region
                        : (models.data?.data?.find((m) => m.id === e.model_id)
                            ?.name ?? "Mô hình chưa tải được tên") +
                          " · " +
                          e.region}{" "}
                      · {e.id}
                    </option>
                  ))}
                </select>
              </Field>
              <Field label="Bảng giá">
                <select
                  key={endpointID + afterP}
                  name="pricing"
                  required
                  disabled={!!blocked}
                >
                  <option value="">Chọn bảng giá</option>
                  {matching.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.currency} · Bản {String(p.version)} · {p.id}
                    </option>
                  ))}
                </select>
              </Field>
            </Form>
            {endpointID && (
              <EndpointDetails key={endpointID} id={endpointID} compact />
            )}
            <div className="actions">
              <button
                onClick={() => {
                  setEndpointID("");
                  if (afterE) setAfterE("");
                  else void endpoints.refetch();
                  if (afterP) setAfterP("");
                  else void prices.refetch();
                }}
              >
                Tải lại danh sách từ đầu
              </button>
              <button
                disabled={!endpoints.data?.next_after}
                onClick={() => {
                  setEndpointID("");
                  setAfterE(endpoints.data!.next_after!);
                }}
              >
                Trang endpoint tiếp theo
              </button>
              <button
                disabled={!prices.data?.next_after}
                onClick={() => setAfterP(prices.data!.next_after!)}
              >
                Trang bảng giá tiếp theo
              </button>
            </div>
            {candidates.map((c) => (
              <div className="candidate" key={c.endpoint_id}>
                <div>
                  <EndpointDetails id={c.endpoint_id} compact />
                  <CopyID id={c.pricing_id} label="Pricing ID" />
                </div>
                <button
                  onClick={() => {
                    setDraft(null);
                    setCandidates((old) => old.filter((x) => x !== c));
                  }}
                >
                  Bỏ endpoint
                </button>
              </div>
            ))}
            {!candidates.length && (
              <p>Thêm ít nhất một endpoint và bảng giá để tiếp tục.</p>
            )}
            <button
              type="button"
              disabled={!candidates.length || w.pending}
              onClick={() => setStep(1)}
            >
              Tiếp tục soạn cấu hình
            </button>
          </div>
          <div data-policy-step="1" hidden={step !== 1}>
            <h3 tabIndex={-1}>Soạn phiên bản mới</h3>
            <Form
              submit="Xem trước"
              pending={w.pending}
              blocked={
                !candidates.length
                  ? "Thêm ít nhất một endpoint và bảng giá trước khi xem trước."
                  : undefined
              }
              onChange={() => {
                setDraft(null);
                setLocalError("");
              }}
              onSubmit={(f) => {
                try {
                  const caps = capabilities(f);
                  const localOnly = f.has("local_only"),
                    allowCloud = f.has("allow_cloud");
                  if (localOnly && allowCloud) {
                    setLocalError(
                      "Bỏ chọn “Chỉ dùng hạ tầng nội bộ” nếu bạn muốn cho phép dùng dịch vụ đám mây.",
                    );
                    return;
                  }
                  const spending = [
                    "currency",
                    "max_request_micros",
                    "max_period_micros",
                    "period_seconds",
                  ].map((k) => value(f, k));
                  if (spending.some(Boolean) && !spending.every(Boolean)) {
                    setLocalError(
                      "Điền đủ mã tiền tệ, hai hạn mức và thời gian mỗi kỳ hoặc để trống cả bốn trường.",
                    );
                    return;
                  }
                  setLocalError("");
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
                  setStep(2);
                } catch {
                  setLocalError(
                    "Số token, hạn mức và thời gian mỗi kỳ phải là số nguyên trong phạm vi int64.",
                  );
                }
              }}
            >
              <Input name="aliases" label="Alias (cách nhau bằng dấu phẩy)" />
              <Input
                name="regions"
                label="Khu vực (cách nhau bằng dấu phẩy)"
                defaultValue="local"
              />
              <Check
                name="local_only"
                label="Chỉ dùng hạ tầng nội bộ"
                defaultChecked
              />
              <Check name="allow_cloud" label="Cho phép dùng dịch vụ đám mây" />
              <Check
                name="fallback"
                label="Cho phép chuyển sang endpoint khác trong danh sách đã chọn khi gặp lỗi"
              />
              <Field label="Chiến lược định tuyến">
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
              <Capabilities required />
              <details>
                <summary>Hạn mức chi tiêu (tùy chọn)</summary>
                <Input name="currency" label="Mã tiền tệ" required={false} />
                <Input
                  name="max_request_micros"
                  label="Hạn mức mỗi yêu cầu (micro)"
                  required={false}
                />
                <Input
                  name="max_period_micros"
                  label="Hạn mức mỗi kỳ (micro)"
                  required={false}
                />
                <Input
                  name="period_seconds"
                  label="Thời gian mỗi kỳ (giây)"
                  required={false}
                />
              </details>
              {localError && (
                <p role="alert" className="error">
                  {localError}
                </p>
              )}
            </Form>
            <button
              type="button"
              disabled={w.pending}
              onClick={() => setStep(0)}
            >
              Quay lại chọn endpoint
            </button>
          </div>
          <div data-policy-step="2" hidden={step !== 2}>
            {draft && (
              <>
                <h3 tabIndex={-1}>Xem trước phiên bản mới</h3>
                <p>
                  Bản xem trước chưa được lưu. Sau khi tạo, bạn không thể sửa
                  nội dung phiên bản. Việc xuất bản là bước riêng. Revision{" "}
                  {String(q.data.revision)}.
                </p>
                <PolicySummary spec={draft} />
                {draft.candidates?.map((c) => (
                  <div key={c.endpoint_id}>
                    <EndpointDetails id={c.endpoint_id} compact />
                    <CopyID id={c.pricing_id} label="Pricing ID" />
                  </div>
                ))}
                <details>
                  <summary>Cấu hình kỹ thuật</summary>
                  <Inspect data={draft} />
                </details>
                <button
                  type="button"
                  disabled={w.pending}
                  onClick={() => setStep(1)}
                >
                  Quay lại soạn cấu hình
                </button>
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
                          setStep(3);
                        }
                      });
                  }}
                >
                  Tạo phiên bản
                </button>
              </>
            )}
          </div>
          <div data-policy-step="3" hidden={step !== 3}>
            <h3 tabIndex={-1}>Xuất bản phiên bản</h3>
            <ErrorBox error={v.error} />
            {versionID && v.isPending && (
              <p role="status">Đang tải phiên bản…</p>
            )}
            {v.isSuccess && (
              <>
                <h3>Phiên bản {String(v.data.ordinal)}</h3>
                <CopyID id={v.data.id} label="Version ID" />
                <PolicySummary spec={v.data.spec} />
                {v.data.spec.candidates?.map((c) => (
                  <EndpointDetails
                    key={c.endpoint_id}
                    id={c.endpoint_id}
                    compact
                  />
                ))}
                <details>
                  <summary>Xem cấu hình phiên bản</summary>
                  <Inspect data={v.data} />
                </details>
                {published && <p>Phiên bản này đang được xuất bản.</p>}
                <button
                  disabled={w.pending || published}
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
                  Xuất bản phiên bản này
                </button>
              </>
            )}
            {q.data.active_version_id && (
              <p>
                Gỡ bản đang xuất bản sẽ vô hiệu hóa các alias của bản đó, kể cả
                khi bạn đang xem phiên bản khác.
              </p>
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
              Gỡ bản đang xuất bản
            </button>
            <button
              type="button"
              disabled={w.pending}
              onClick={() => setStep(0)}
            >
              Soạn phiên bản mới
            </button>
          </div>
        </section>
      )}
    </>
  );
}
