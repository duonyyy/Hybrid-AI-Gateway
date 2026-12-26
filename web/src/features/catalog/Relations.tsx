import { useState } from "react";
import { Link } from "react-router-dom";
import { ErrorBox, Inspect } from "../../components/common";
import { useRead } from "../../lib/api/hooks";
import type {
  Endpoint,
  ModelPage,
  Pricing,
  PricingPage,
  ProviderPage,
  TargetHistory,
  ModelVersionPage,
} from "../../lib/api/contract";

export function CopyID({ id, label = "ID" }: { id: string; label?: string }) {
  const [status, setStatus] = useState("");
  return (
    <div className="resource-id">
      <small>
        {label} · <code>{id}</code>
      </small>
      <button
        type="button"
        aria-label={"Sao chép " + label + " " + id}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(id);
            setStatus("Đã sao chép");
          } catch {
            setStatus("Không sao chép được. Hãy chọn ID và sao chép thủ công.");
          }
        }}
      >
        Sao chép
      </button>
      <small role="status">{status}</small>
    </div>
  );
}

export function useModelNames(enabled = true) {
  return useRead<ModelPage>(
    "/gateway-admin/models?after=&model_id=",
    "ModelPage",
    enabled,
  );
}

export function EndpointIdentity({ endpoint }: { endpoint: Endpoint }) {
  const models = useModelNames();
  const model = models.data?.data?.find((m) => m.id === endpoint.model_id);
  return (
    <>
      <strong>
        {model?.name ?? "Mô hình chưa tải được tên"} · {endpoint.region}
      </strong>
      <CopyID id={endpoint.id} label="Endpoint ID" />
    </>
  );
}

export function EndpointDetails({
  id,
  compact = false,
}: {
  id: string;
  compact?: boolean;
}) {
  const q = useRead<TargetHistory>(
    `/gateway-admin/endpoints/${encodeURIComponent(id)}/history`,
    "TargetHistory",
  );
  return (
    <div className="resource-details">
      {q.isPending && <p role="status">Đang tải thông tin endpoint…</p>}
      <ErrorBox error={q.error} />
      {q.isError && (
        <button type="button" onClick={() => void q.refetch()}>
          Tải lại thông tin endpoint
        </button>
      )}
      {q.isSuccess && (
        <>
          <strong>
            {q.data.model.name} · {q.data.version.version} ·{" "}
            {q.data.endpoint.region}
          </strong>
          <p>Provider · {q.data.provider.name}</p>
          <CopyID id={id} label="Endpoint ID" />
          {!compact && (
            <>
              <CopyID id={q.data.model.id} label="Model ID" />
              <CopyID id={q.data.version.id} label="Version ID" />
              <CopyID id={q.data.provider.id} label="Provider ID" />
              <Link
                to={`/catalog?resource=model-versions&model_id=${q.data.model.id}`}
              >
                Xem phiên bản mô hình
              </Link>
              <p>
                <Link
                  to={`/catalog?view=model&model_id=${encodeURIComponent(q.data.model.id)}&version_id=${encodeURIComponent(q.data.version.id)}`}
                >
                  Mở mô hình và phiên bản này
                </Link>
              </p>
              <RelatedPrices versionID={q.data.version.id} />
              <details>
                <summary>Dữ liệu kỹ thuật endpoint</summary>
                <Inspect data={q.data} />
              </details>
            </>
          )}
        </>
      )}
    </div>
  );
}

function RelatedPrices({ versionID }: { versionID: string }) {
  const [after, setAfter] = useState("");
  const q = useRead<PricingPage>(
    `/gateway-admin/model-pricing?after=${encodeURIComponent(after)}`,
    "PricingPage",
  );
  const rows = q.data?.data?.filter((p) => p.version_id === versionID) ?? [];
  return (
    <div>
      <h3>Bảng giá cùng phiên bản mô hình</h3>
      <p>Endpoint có thể được ghép với các bảng giá này khi soạn policy.</p>
      <ErrorBox error={q.error} />
      {q.isPending && <p role="status">Đang tải bảng giá…</p>}
      {q.isSuccess && !rows.length && (
        <p>Trang đang xem chưa có bảng giá khớp phiên bản này.</p>
      )}
      {rows.map((p) => (
        <PriceDetails key={p.id} price={p} />
      ))}
      <div className="actions">
        <button
          type="button"
          onClick={() => {
            if (after) setAfter("");
            else void q.refetch();
          }}
        >
          Tải lại từ đầu
        </button>
        <button
          type="button"
          disabled={!q.data?.next_after || q.isFetching}
          onClick={() => setAfter(q.data!.next_after!)}
        >
          Trang bảng giá tiếp theo
        </button>
      </div>
    </div>
  );
}

export function PriceDetails({ price }: { price: Pricing }) {
  return (
    <div className="resource-details">
      <strong>
        Bảng giá {String(price.version)} · {price.currency} ·{" "}
        {price.active ? "Hoạt động" : "Đã tắt"}
      </strong>
      <p>
        Đầu vào {String(price.input_micros)} · Đầu ra{" "}
        {String(price.output_micros)} micro / {String(price.unit_tokens)} token
      </p>
      <CopyID id={price.id} label="Pricing ID" />
    </div>
  );
}

export function ModelRelations({
  modelID,
  providerID,
  versionID,
}: {
  modelID?: string;
  providerID?: string;
  versionID?: string;
}) {
  const models = useModelNames(!!modelID);
  const providers = useRead<ProviderPage>(
    "/gateway-admin/providers?after=&model_id=",
    "ProviderPage",
    !!providerID,
  );
  const versions = useRead<ModelVersionPage>(
    `/gateway-admin/model-versions?after=&model_id=${encodeURIComponent(modelID ?? "")}`,
    "ModelVersionPage",
    !!modelID && !!versionID,
  );
  const model = models.data?.data?.find((m) => m.id === modelID);
  const provider = providers.data?.data?.find((p) => p.id === providerID);
  const version = versions.data?.data?.find((v) => v.id === versionID);
  return (
    <>
      <ErrorBox error={models.error || providers.error || versions.error} />
      {modelID && (
        <>
          <p>
            Mô hình · {model?.name ?? "Chưa tải được tên trong trang hiện tại"}
          </p>
          <CopyID id={modelID} label="Model ID" />
        </>
      )}
      {providerID && (
        <>
          <p>
            Provider ·{" "}
            {provider?.name ?? "Chưa tải được tên trong trang hiện tại"}
          </p>
          <CopyID id={providerID} label="Provider ID" />
        </>
      )}
      {versionID && (
        <>
          <p>
            Phiên bản ·{" "}
            {version?.version ?? "Chưa tải được tên trong trang hiện tại"}
          </p>
          <CopyID id={versionID} label="Version ID" />
        </>
      )}
    </>
  );
}
