import {
  useEffect,
  useRef,
  useId,
  useState,
  cloneElement,
  isValidElement,
  type ReactElement,
  type ReactNode,
  type FormEvent,
} from "react";
import { explain, json } from "../lib/api/client";
export function ErrorBox({ error }: { error: unknown }) {
  return error ? (
    <div role="alert" className="error">
      {explain(error)} <a href="/audit">Mở Audit</a>
    </div>
  ) : null;
}
export function Field({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <label className="field">
      <span id={id}>{label}</span>
      {isValidElement(children)
        ? cloneElement(children as ReactElement<Record<string, unknown>>, {
            "aria-labelledby": id,
          })
        : children}
    </label>
  );
}
export function Form({
  children,
  onSubmit,
  pending = false,
}: {
  children: ReactNode;
  onSubmit: (form: FormData, element: HTMLFormElement) => void;
  pending?: boolean;
}) {
  return (
    <form
      onSubmit={(e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (!pending) onSubmit(new FormData(e.currentTarget), e.currentTarget);
      }}
    >
      <fieldset disabled={pending}>
        {children}
        <button type="submit">{pending ? "Đang gửi…" : "Lưu"}</button>
      </fieldset>
    </form>
  );
}
export const value = (f: FormData, k: string) => String(f.get(k) ?? "").trim();
export function Input({
  name,
  label,
  required = true,
  defaultValue = "",
  type = "text",
}: {
  name: string;
  label: string;
  required?: boolean;
  defaultValue?: string;
  type?: string;
}) {
  return (
    <Field label={label}>
      <input
        name={name}
        required={required}
        defaultValue={defaultValue}
        type={type}
        autoComplete="off"
      />
    </Field>
  );
}
export function Check({
  name,
  label,
  defaultChecked = false,
}: {
  name: string;
  label: string;
  defaultChecked?: boolean;
}) {
  return (
    <Field label={label}>
      <input type="checkbox" name={name} defaultChecked={defaultChecked} />
    </Field>
  );
}
export function Inspect({ data }: { data: unknown }) {
  return <pre>{json(data)}</pre>;
}
export function Dialog({
  title,
  children,
  onClose,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current!;
    const previous = document.activeElement as HTMLElement;
    d.showModal();
    return () => {
      d.close();
      previous?.focus();
    };
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
    >
      <h2>{title}</h2>
      {children}
      <button autoFocus onClick={onClose}>
        Đóng
      </button>
    </dialog>
  );
}
export function SecretDialog({
  secret,
  onClose,
}: {
  secret: string;
  onClose: () => void;
}) {
  const [copyStatus, setCopyStatus] = useState("");
  return (
    <Dialog title="Secret chỉ hiển thị một lần" onClose={onClose}>
      <p>
        Lưu secret ở nơi riêng. Đóng cửa sổ sẽ xóa secret; không thể lấy lại.
      </p>
      <output className="secret">{secret}</output>
      <button
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(secret);
            setCopyStatus("Đã sao chép");
          } catch {
            setCopyStatus(
              "Không thể sao chép tự động. Hãy chọn và sao chép secret thủ công.",
            );
          }
        }}
      >
        Sao chép
      </button>
      <p role="status">{copyStatus}</p>
    </Dialog>
  );
}
export function Confirm({
  onConfirm,
  onClose,
}: {
  onConfirm: () => void;
  onClose: () => void;
}) {
  return (
    <Dialog title="Xác nhận thay đổi quyền truy cập" onClose={onClose}>
      <p>
        Thao tác có thể làm mất quyền ngay, kể cả phiên đang dùng. Bạn có thể
        cần key quản trị khác để khôi phục.
      </p>
      <button
        className="danger"
        onClick={() => {
          onClose();
          onConfirm();
        }}
      >
        Xác nhận
      </button>
    </Dialog>
  );
}
export function Table<T>({
  rows,
  columns,
}: {
  rows: T[];
  columns: { label: string; cell: (row: T) => ReactNode }[];
}) {
  return rows.length ? (
    <div
      className="table-scroll"
      tabIndex={0}
      role="region"
      aria-label="Bảng dữ liệu, có thể cuộn ngang"
    >
      <table>
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c.label}>{c.label}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {columns.map((c) => (
                <td key={c.label}>{c.cell(r)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  ) : (
    <p className="empty">Chưa có dữ liệu.</p>
  );
}
