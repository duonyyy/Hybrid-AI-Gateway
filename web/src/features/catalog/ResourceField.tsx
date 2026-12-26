import { useState } from "react";
import { ErrorBox, Field, Input } from "../../components/common";
import { useModelNames } from "./Relations";
import { useRead } from "../../lib/api/hooks";
import type {
  ModelVersionPage,
  ModelPage,
  ProviderPage,
  ProjectPage,
  CredentialPage,
} from "../../lib/api/contract";

const sources = {
  providers: ["ProviderPage", "Provider"],
  models: ["ModelPage", "Mô hình"],
  projects: ["ProjectPage", "Project"],
  "provider-credentials": ["CredentialPage", "Thông tin xác thực"],
  "model-versions": ["ModelVersionPage", "Phiên bản mô hình"],
} as const;

type Options =
  ModelPage | ModelVersionPage | ProviderPage | ProjectPage | CredentialPage;

export function ResourceField({
  source,
  name,
  selected = "",
  optional = false,
  modelID,
  onSelect,
}: {
  source: keyof typeof sources;
  name: string;
  selected?: string;
  optional?: boolean;
  modelID?: string;
  onSelect?: (id: string) => void;
}) {
  const [schema, label] = sources[source];
  const [choice, setChoice] = useState(selected);
  const manual = choice === "manual";
  const path =
    source === "projects"
      ? "/gateway-admin/projects"
      : `/gateway-admin/${source}?after=&model_id=${encodeURIComponent(modelID ?? "")}`;
  const q = useRead<Options>(
    path,
    schema,
    source !== "model-versions" || !!modelID,
  );
  const models = useModelNames(source === "model-versions");
  const providers = useRead<ProviderPage>(
    "/gateway-admin/providers?after=&model_id=",
    "ProviderPage",
    source === "provider-credentials",
  );
  const rows = q.data?.data ?? [];
  const lookup = !!onSelect;
  const suffix = optional ? " (tùy chọn)" : "";
  return (
    <>
      <ErrorBox error={q.error} />
      <Field label={label + suffix}>
        <select
          name={manual ? undefined : name}
          required={!optional && !manual}
          value={choice}
          onChange={(e) => {
            const byID = e.target.value === "manual";
            setChoice(e.target.value);
            onSelect?.(byID ? "" : e.target.value);
          }}
        >
          <option value="">
            {lookup
              ? "Nhập ID phiên bản trực tiếp"
              : optional
                ? source === "projects"
                  ? "Toàn tenant"
                  : "Không sử dụng"
                : "Chọn trong danh sách"}
          </option>
          {selected && !rows.some((r) => r.id === selected) && (
            <option value={selected}>{selected}</option>
          )}
          {rows.map((r) => (
            <option key={r.id} value={r.id}>
              {"name" in r
                ? r.name
                : "version" in r
                  ? (models.data?.data?.find(
                      (m) => m.id === ("model_id" in r ? r.model_id : modelID),
                    )?.name ?? "Mô hình") +
                    " · " +
                    String(r.version)
                  : (providers.data?.data?.find((p) => p.id === r.provider_id)
                      ?.name ?? "Provider chưa tải được tên")}{" "}
              · {r.id}
              {!r.active ? " (đã tắt)" : ""}
            </option>
          ))}
          {!lookup && <option value="manual">Nhập ID khác…</option>}
        </select>
      </Field>
      {manual && <Input name={name} label={"ID · " + label} />}
      {!manual && q.isFetching && <p role="status">Đang tải danh sách…</p>}
      {!lookup && !manual && q.isSuccess && !rows.length && (
        <p>Danh sách trống. Bạn có thể nhập ID nếu đã có.</p>
      )}
    </>
  );
}

export function VersionField() {
  const [model, setModel] = useState("");
  return (
    <>
      <ResourceField
        source="models"
        name="lookup_model"
        optional
        onSelect={setModel}
      />
      {model ? (
        <ResourceField
          key={model}
          source="model-versions"
          name="version_id"
          modelID={model}
        />
      ) : (
        <Input name="version_id" label="ID phiên bản mô hình" />
      )}
    </>
  );
}
