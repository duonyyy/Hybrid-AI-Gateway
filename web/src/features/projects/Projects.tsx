import { Link, useSearchParams } from "react-router-dom";
import { ProjectDetails } from "./ProjectDetails";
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
  const [params] = useSearchParams();
  const id = params.get("id") ?? "";
  const q = useRead<ProjectPage>("/gateway-admin/projects", "ProjectPage"),
    w = useWrite();
  const [edit, setEdit] = useState<Project | null>(null),
    [confirm, setConfirm] = useState<(() => void) | null>(null);
  if (id)
    return (
      <ProjectDetails
        key={id}
        id={id}
        project={q.data?.data?.find((p) => p.id === id)}
        loading={q.isPending}
        error={q.error}
      />
    );
  return (
    <>
      <h1>Project</h1>
      <p>
        Mỗi project giới hạn phạm vi sử dụng của các API key được cấp cho
        project đó. Danh sách hiển thị tối đa 100 project.
      </p>
      <ErrorBox error={q.error || w.error} />
      {q.isPending ? (
        <p role="status">Đang tải…</p>
      ) : (
        q.isSuccess && (
          <Table
            empty="Chưa có project. Nhập tên bên dưới để tạo project đầu tiên."
            rows={q.data.data ?? []}
            columns={[
              {
                label: "Tên",
                cell: (r) => (
                  <Link to={`/projects?id=${encodeURIComponent(r.id)}`}>
                    {r.name}
                  </Link>
                ),
              },
              { label: "ID", cell: (r) => <code>{r.id}</code> },
              {
                label: "Trạng thái",
                cell: (r) => (r.active ? "Hoạt động" : "Đã tắt"),
              },
              {
                label: "Thao tác",
                cell: (r) => (
                  <button disabled={w.pending} onClick={() => setEdit(r)}>
                    Sửa
                  </button>
                ),
              },
            ]}
          />
        )
      )}
      <section>
        <h2>{edit ? "Cập nhật project" : "Tạo project"}</h2>
        <Form
          submit={edit ? "Lưu thay đổi" : "Tạo project"}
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
            if (edit?.active && !active) setConfirm(() => save);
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
        {edit && (
          <button disabled={w.pending} onClick={() => setEdit(null)}>
            Hủy sửa
          </button>
        )}
      </section>
      {confirm && (
        <Confirm
          action="Tắt project"
          onConfirm={confirm}
          onClose={() => setConfirm(null)}
        >
          Các API key của project <strong>{edit?.name}</strong> sẽ mất quyền
          truy cập, kể cả API key đang dùng nếu thuộc project này.
        </Confirm>
      )}
    </>
  );
}
