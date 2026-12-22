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
      <div className="brand">G / HYBRID GATEWAY</div>
      <h1>Console quản trị</h1>
      <p>
        Kết nối tenant bằng API key đã bootstrap. Key chỉ giữ trong tab; tải lại
        trang cần nhập lại.
      </p>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (pending) return;
          setPending(true);
          setError(null);
          const form = e.currentTarget;
          const s = new Session(String(new FormData(form).get("key") ?? ""));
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
            disabled={pending}
          />
        </Field>
        <button disabled={pending}>
          {pending ? "Đang kết nối…" : "Kết nối"}
        </button>
      </form>
      <ErrorBox error={error} />
    </main>
  );
}
