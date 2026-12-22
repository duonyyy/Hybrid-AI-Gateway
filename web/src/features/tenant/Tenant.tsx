import { useState } from "react";
import type { Tenant as TenantDTO } from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import {
  Check,
  Confirm,
  ErrorBox,
  Form,
  Input,
  Inspect,
  value,
} from "../../components/common";
export function Tenant() {
  const q = useRead<TenantDTO>("/gateway-admin/tenant", "Tenant"),
    w = useWrite();
  const [confirm, setConfirm] = useState<(() => void) | null>(null);
  return (
    <>
      <h1>Tenant</h1>
      <ErrorBox error={q.error || w.error} />
      {q.isPending && <p>Đang tải…</p>}
      {q.data && (
        <>
          <Inspect data={q.data} />
          <section>
            <h2>Cập nhật tenant</h2>
            <Form
              key={String(q.data.revocation_epoch) + q.data.name}
              pending={w.pending}
              onSubmit={(f) => {
                const body = {
                  name: value(f, "name"),
                  active: f.has("active"),
                };
                const save = () => {
                  void w.run("/gateway-admin/tenant", "Tenant", "PATCH", body);
                };
                if (!body.active) setConfirm(() => save);
                else save();
              }}
            >
              <Input
                name="name"
                label="Tên tenant"
                defaultValue={q.data.name}
              />
              <Check
                name="active"
                label="Hoạt động"
                defaultChecked={q.data.active}
              />
            </Form>
          </section>
        </>
      )}
      {confirm && (
        <Confirm onClose={() => setConfirm(null)} onConfirm={confirm} />
      )}
    </>
  );
}
