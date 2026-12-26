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
import { Link } from "react-router-dom";
import { ApiError, explain, json } from "../lib/api/client";
export function ErrorBox({
  error,
  connecting = false,
}: {
  error: unknown;
  connecting?: boolean;
}) {
  return error ? (
    <div role="alert" className="error">
      {explain(error, connecting)}{" "}
      {!connecting &&
        error instanceof ApiError &&
        error.code === "outcome_unknown" && (
          <Link to="/audit">Mở nhật ký Audit</Link>
        )}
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
  submit,
  blocked,
  onChange,
}: {
  children: ReactNode;
  onSubmit: (form: FormData, element: HTMLFormElement) => void;
  pending?: boolean;
  submit: string;
  blocked?: string;
  onChange?: () => void;
}) {
  const reason = useId();
  return (
    <form
      onChange={onChange}
      onSubmit={(e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (!pending && !blocked)
          onSubmit(new FormData(e.currentTarget), e.currentTarget);
      }}
    >
      <fieldset disabled={pending}>
        {children}
        {blocked && (
          <p id={reason} role="status">
            {blocked}
          </p>
        )}
        <button
          type="submit"
          aria-describedby={blocked ? reason : undefined}
          disabled={!!blocked}
        >
          {pending ? "Đang gửi…" : submit}
        </button>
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
    <Dialog title="API key chỉ hiển thị một lần" onClose={onClose}>
      <p>
        Sao chép và lưu API key ở nơi an toàn trước khi đóng. Bạn sẽ không thể
        xem lại giá trị này.
      </p>
      <output className="secret">{secret}</output>
      <button
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(secret);
            setCopyStatus("Đã sao chép");
          } catch {
            setCopyStatus(
              "Không thể sao chép tự động. Hãy chọn và sao chép API key thủ công.",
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
  action,
  children,
  onConfirm,
  onClose,
}: {
  action: string;
  children: ReactNode;
  onConfirm: () => void;
  onClose: () => void;
}) {
  return (
    <Dialog title={action + "?"} onClose={onClose}>
      <p>{children}</p>
      <button
        className="danger"
        onClick={() => {
          onClose();
          onConfirm();
        }}
      >
        {action}
      </button>
    </Dialog>
  );
}
export function Table<T>({
  empty,
  rows,
  columns,
}: {
  empty: ReactNode;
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
    <p className="empty" role="status">
      {empty}
    </p>
  );
}
