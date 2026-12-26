import { Link, useSearchParams } from "react-router-dom";
import { useState } from "react";
import type { KeyPage, IssuedKey, ProjectPage } from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import {
  Confirm,
  ErrorBox,
  Field,
  Form,
  SecretDialog,
  Table,
  value,
} from "../../components/common";
import { CopyID } from "../catalog/Relations";
import { expiryRFC3339, offsetLabel, scopeOptions } from "./key-form";
export function Keys() {
  const [params] = useSearchParams();
  const projectID = params.get("project_id") ?? "";
  const q = useRead<KeyPage>("/gateway-admin/api-keys", "KeyPage"),
    projects = useRead<ProjectPage>("/gateway-admin/projects", "ProjectPage"),
    w = useWrite();
  const [secret, setSecret] = useState(""),
    [localError, setLocalError] = useState(""),
    [formVersion, setFormVersion] = useState(0),
    [confirm, setConfirm] = useState<{ id: string; rotate: boolean } | null>(
      null,
    );
  const rotate = (id: string) => {
    void w
      .run<IssuedKey>(`/gateway-admin/api-keys/${id}/rotate`, "IssuedKey")
      .then((v) => {
        if (v) setSecret(v.secret);
      });
  };
  return (
    <>
      <h1>API key</h1>
      {projectID && (
        <p>
          Đang xem API key của{" "}
          <Link to={`/projects?id=${encodeURIComponent(projectID)}`}>
            {projects.data?.data?.find((p) => p.id === projectID)?.name ??
              projectID}
          </Link>
          . <Link to="/keys">Xem mọi API key trong phạm vi được phép</Link>
        </p>
      )}
      <p>
        Danh sách hiển thị tối đa 100 API key. Bạn chỉ xem được giá trị bí mật
        một lần, ngay khi cấp hoặc thay key.
      </p>
      <ErrorBox error={q.error} />
      <ErrorBox error={w.error} />
      {q.isPending ? (
        <p>Đang tải…</p>
      ) : (
        q.isSuccess && (
          <Table
            empty="Chưa có API key trong phạm vi bạn được xem."
            rows={(q.data.data ?? []).filter(
              (k) => !projectID || k.project_id === projectID,
            )}
            columns={[
              {
                label: "ID / project",
                cell: (r) => (
                  <>
                    <CopyID id={r.id} label="Key ID" />
                    <p>
                      {r.project_id ? (
                        <Link
                          to={`/projects?id=${encodeURIComponent(r.project_id)}`}
                        >
                          {
                            projects.data?.data?.find(
                              (p) => p.id === r.project_id,
                            )?.name
                          }{" "}
                          {r.project_id}
                        </Link>
                      ) : (
                        "Toàn tenant"
                      )}
                    </p>
                  </>
                ),
              },
              { label: "Quyền", cell: (r) => (r.scopes ?? []).join(", ") },
              {
                label: "Hiệu lực",
                cell: (r) =>
                  r.revoked_at
                    ? `Đã thu hồi ${r.revoked_at}`
                    : r.expires_at
                      ? `Hết hạn vào ${r.expires_at}`
                      : "Không đặt ngày hết hạn",
              },
              {
                label: "Thao tác",
                cell: (r) => (
                  <div className="actions">
                    <button
                      disabled={w.pending || !!r.revoked_at}
                      onClick={() => setConfirm({ id: r.id, rotate: true })}
                    >
                      Thay API key
                    </button>
                    <button
                      disabled={w.pending || !!r.revoked_at}
                      onClick={() => setConfirm({ id: r.id, rotate: false })}
                    >
                      Thu hồi
                    </button>
                  </div>
                ),
              },
            ]}
          />
        )
      )}
      <section>
        <h2>Cấp API key</h2>
        <p>
          Chọn project để giới hạn phạm vi. Chỉ cấp các quyền mà API key hiện
          tại có. Quyền mặc định <code>inference:invoke</code> không cho phép mở
          console.
        </p>
        <ErrorBox error={projects.error} />
        {localError && (
          <p className="error" role="alert">
            {localError}
          </p>
        )}
        <Form
          key={String(formVersion) + projectID}
          submit="Cấp API key"
          pending={w.pending}
          onSubmit={(f) => {
            setLocalError("");
            let expires: string | undefined;
            const scopes = f.getAll("scopes").map(String);
            try {
              if (!scopes.length)
                throw new Error("Chọn ít nhất một quyền cho API key.");
              expires = expiryRFC3339(
                value(f, "expiry_date"),
                value(f, "expiry_time"),
                value(f, "utc_offset"),
              );
            } catch (e) {
              setLocalError(
                e instanceof Error ? e.message : "Kiểm tra thông tin cấp key.",
              );
              return;
            }
            void w
              .run<IssuedKey>("/gateway-admin/api-keys", "IssuedKey", "POST", {
                project_id:
                  value(f, "project_id") === "tenant"
                    ? ""
                    : value(f, "project_id"),
                scopes,
                ...(expires ? { expires_at: expires } : {}),
              })
              .then((v) => {
                if (v) {
                  setFormVersion((v) => v + 1);
                  setSecret(v.secret);
                }
              });
          }}
        >
          <Field label="Project">
            <select required name="project_id" defaultValue={projectID}>
              {projectID &&
                !projects.data?.data?.some((p) => p.id === projectID) && (
                  <option value={projectID}>{projectID}</option>
                )}
              <option value="" disabled hidden>
                Chọn phạm vi
              </option>
              <option value="tenant">Toàn tenant</option>
              {projects.data?.data
                ?.filter((p) => p.active)
                .map((p) => (
                  <option value={p.id} key={p.id}>
                    {p.name} · {p.id}
                  </option>
                ))}
            </select>
          </Field>
          <fieldset className="scope-options">
            <legend>Quyền đề nghị cấp</legend>
            <p>
              Bạn chỉ được cấp các quyền mà key hiện tại có. Gateway kiểm tra
              quyền khi bạn gửi yêu cầu.
            </p>
            {scopeOptions.map(([scope, label, description]) => (
              <label key={scope} className="scope-option">
                <input
                  type="checkbox"
                  name="scopes"
                  value={scope}
                  defaultChecked={scope === "inference:invoke"}
                />
                <span>
                  <strong>{label}</strong>
                  <small>{description}</small>
                  <code>{scope}</code>
                </span>
              </label>
            ))}
          </fieldset>
          <fieldset>
            <legend>Hết hạn (tùy chọn)</legend>
            <p>
              Để trống cả ngày và giờ nếu không đặt ngày hết hạn. Giờ được tính
              theo độ lệch UTC bạn chọn.
            </p>
            <div className="grid">
              <Field label="Ngày hết hạn">
                <input type="date" name="expiry_date" />
              </Field>
              <Field label="Giờ hết hạn">
                <input type="time" name="expiry_time" />
              </Field>
            </div>
            <Field label="Múi giờ (độ lệch UTC)">
              <select
                name="utc_offset"
                defaultValue={String(-new Date().getTimezoneOffset())}
              >
                {Array.from({ length: 105 }, (_, i) => i * 15 - 720).map(
                  (offset) => (
                    <option key={offset} value={offset}>
                      {offsetLabel(offset)}
                    </option>
                  ),
                )}
              </select>
            </Field>
          </fieldset>
        </Form>
      </section>
      {secret && <SecretDialog secret={secret} onClose={() => setSecret("")} />}
      {confirm && (
        <Confirm
          action={confirm.rotate ? "Thay API key" : "Thu hồi API key"}
          onClose={() => setConfirm(null)}
          onConfirm={() => {
            if (confirm.rotate) rotate(confirm.id);
            else
              void w.run(
                `/gateway-admin/api-keys/${confirm.id}`,
                undefined,
                "DELETE",
              );
          }}
        >
          API key có ID <code>{confirm.id}</code> sẽ mất hiệu lực ngay. Các ứng
          dụng và phiên dùng key này sẽ mất quyền truy cập.{" "}
          {confirm.rotate
            ? "Hãy lưu API key mới và cập nhật các ứng dụng liên quan."
            : "Bạn không thể khôi phục API key đã thu hồi."}
        </Confirm>
      )}
    </>
  );
}
