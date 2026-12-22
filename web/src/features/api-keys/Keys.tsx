import { useState } from "react";
import type { KeyPage, IssuedKey, ProjectPage } from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import {
  Confirm,
  ErrorBox,
  Field,
  Form,
  Input,
  SecretDialog,
  Table,
  value,
} from "../../components/common";
export function Keys() {
  const q = useRead<KeyPage>("/gateway-admin/api-keys", "KeyPage"),
    projects = useRead<ProjectPage>("/gateway-admin/projects", "ProjectPage"),
    w = useWrite();
  const [secret, setSecret] = useState(""),
    [confirm, setConfirm] = useState<(() => void) | null>(null);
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
      <p>Metadata tối đa 100 key. Secret chỉ xuất hiện khi cấp hoặc rotate.</p>
      <ErrorBox error={q.error || projects.error || w.error} />
      {q.isPending ? (
        <p>Đang tải…</p>
      ) : (
        q.isSuccess && (
          <Table
            rows={q.data.data ?? []}
            columns={[
              {
                label: "ID / project",
                cell: (r) => (
                  <>
                    <code>{r.id}</code>
                    <p>{r.project_id || "Toàn tenant"}</p>
                  </>
                ),
              },
              { label: "Scope", cell: (r) => (r.scopes ?? []).join(", ") },
              {
                label: "Hiệu lực",
                cell: (r) =>
                  r.revoked_at
                    ? `Đã thu hồi ${r.revoked_at}`
                    : `Hết hạn: ${r.expires_at || "Không giới hạn"}`,
              },
              {
                label: "Thao tác",
                cell: (r) => (
                  <div className="actions">
                    <button
                      disabled={w.pending || !!r.revoked_at}
                      onClick={() => setConfirm(() => () => rotate(r.id))}
                    >
                      Rotate
                    </button>
                    <button
                      disabled={w.pending || !!r.revoked_at}
                      onClick={() =>
                        setConfirm(() => () => {
                          void w.run(
                            `/gateway-admin/api-keys/${r.id}`,
                            undefined,
                            "DELETE",
                          );
                        })
                      }
                    >
                      Revoke
                    </button>
                  </div>
                ),
              },
            ]}
          />
        )
      )}
      <section>
        <h2>Cấp key mới</h2>
        <Form
          pending={w.pending}
          onSubmit={(f, el) => {
            void w
              .run<IssuedKey>("/gateway-admin/api-keys", "IssuedKey", "POST", {
                project_id: value(f, "project_id"),
                scopes: value(f, "scopes")
                  .split(/[\s,]+/)
                  .filter(Boolean),
                ...(value(f, "expires_at")
                  ? { expires_at: value(f, "expires_at") }
                  : {}),
              })
              .then((v) => {
                if (v) {
                  el.reset();
                  setSecret(v.secret);
                }
              });
          }}
        >
          <Field label="Project">
            <select name="project_id">
              <option value="">Toàn tenant</option>
              {projects.data?.data?.map((p) => (
                <option value={p.id} key={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </Field>
          <Input
            name="scopes"
            label="Scopes (cách nhau bằng dấu phẩy)"
            defaultValue="inference:invoke"
          />
          <Input
            name="expires_at"
            label="Hết hạn RFC3339 (tùy chọn)"
            required={false}
          />
        </Form>
      </section>
      {secret && <SecretDialog secret={secret} onClose={() => setSecret("")} />}
      {confirm && (
        <Confirm onClose={() => setConfirm(null)} onConfirm={confirm} />
      )}
    </>
  );
}
