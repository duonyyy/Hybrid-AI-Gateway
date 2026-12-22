import { useState } from "react";
import type { ProjectPage, Project } from "../../lib/api/contract";
import { useRead, useWrite } from "../../lib/api/hooks";
import {
  Confirm,
  ErrorBox,
  Form,
  Input,
  Check,
  Table,
  value,
} from "../../components/common";
export function Projects() {
  const q = useRead<ProjectPage>("/gateway-admin/projects", "ProjectPage"),
    w = useWrite();
  const [edit, setEdit] = useState<Project | null>(null),
    [confirm, setConfirm] = useState<(() => void) | null>(null);
  return (
    <>
      <h1>Project</h1>
      <p>Danh sách tối đa 100 bản ghi theo API hiện tại.</p>
      <ErrorBox error={q.error || w.error} />
      {q.isPending ? (
        <p role="status">Đang tải…</p>
      ) : (
        q.isSuccess && (
          <Table
            rows={q.data.data ?? []}
            columns={[
              { label: "Tên", cell: (r) => r.name },
              { label: "ID", cell: (r) => <code>{r.id}</code> },
              {
                label: "Trạng thái",
                cell: (r) => (r.active ? "Hoạt động" : "Vô hiệu hóa"),
              },
              {
                label: "Thao tác",
                cell: (r) => <button onClick={() => setEdit(r)}>Sửa</button>,
              },
            ]}
          />
        )
      )}
      <section>
        <h2>{edit ? "Cập nhật project" : "Tạo project"}</h2>
        <Form
          key={edit?.id ?? "new"}
          pending={w.pending}
          onSubmit={(f, el) => {
            const name = value(f, "name"),
              active = f.has("active");
            const save = () => {
              void w
                .run(
                  "/gateway-admin/projects" + (edit ? `/${edit.id}` : ""),
                  "Project",
                  edit ? "PATCH" : "POST",
                  edit ? { name, active } : { name },
                )
                .then((result) => {
                  if (result) {
                    setEdit(null);
                    el.reset();
                  }
                });
            };
            if (edit && !active) setConfirm(() => save);
            else save();
          }}
        >
          <Input name="name" label="Tên project" defaultValue={edit?.name} />
          {edit && (
            <Check
              name="active"
              label="Hoạt động"
              defaultChecked={edit.active}
            />
          )}
        </Form>
        {edit && <button onClick={() => setEdit(null)}>Hủy sửa</button>}
      </section>
      {confirm && (
        <Confirm onConfirm={confirm} onClose={() => setConfirm(null)} />
      )}
    </>
  );
}
