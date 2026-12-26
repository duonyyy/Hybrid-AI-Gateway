import { useRef, useState, useEffect } from "react";
import { Session } from "../../lib/api/client";
import { ErrorBox, Field } from "../../components/common";
export function Connection({ onConnect }: { onConnect: (s: Session) => void }) {
  const [pending, setPending] = useState(false),
    [error, setError] = useState<unknown>(null);
  const inflight = useRef<Session | null>(null);
  useEffect(
    () => () => {
      inflight.current?.close();
    },
    [],
  );
  return (
    <main className="connect">
      <div className="brand">HYBRID AI GATEWAY</div>
      <h1>Kết nối với gateway</h1>
      <p>
        Nhập API key quản trị có quyền <code>identity:read</code> để mở tenant
        tương ứng. Bạn cần nhập lại khi tải lại trang hoặc ngắt kết nối.
      </p>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (pending) return;
          setPending(true);
          setError(null);
          const form = e.currentTarget;
          const s = new Session(
            String(new FormData(form).get("key") ?? "").trim(),
          );
          form.reset();
          inflight.current = s;
          try {
            await s.tenant();
            if (s.active) {
              inflight.current = null;
              onConnect(s);
            }
          } catch (e) {
            s.close();
            setError(e);
            form.querySelector("input")?.focus();
          } finally {
            setPending(false);
          }
        }}
      >
        <Field label="API key">
          <input
            type="password"
            name="key"
            autoComplete="off"
            required
            readOnly={pending}
            spellCheck={false}
          />
        </Field>
        <button disabled={pending}>
          {pending ? "Đang kết nối…" : "Kết nối"}
        </button>
      </form>
      <ErrorBox connecting error={error} />
    </main>
  );
}
