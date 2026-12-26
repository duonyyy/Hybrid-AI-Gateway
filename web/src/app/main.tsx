import { useState } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter, NavLink, Routes, Route } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Session } from "../lib/api/client";
import { SessionContext } from "./session";
import { Connection } from "../features/connection/Connection";
import { Overview } from "../features/overview/Overview";
import { Tenant } from "../features/tenant/Tenant";
import { Projects } from "../features/projects/Projects";
import { Keys } from "../features/api-keys/Keys";
import { Catalog } from "../features/catalog/Catalog";
import { Policies } from "../features/policies/Policies";
import { Audit } from "../features/audit/Audit";
import { useRead } from "../lib/api/hooks";
import type { Tenant as TenantDTO } from "../lib/api/contract";
import { ErrorBox } from "../components/common";
import "../styles/main.css";
const nav = [
  ["/", "Tổng quan"],
  ["/projects", "Project"],
  ["/keys", "API key"],
  ["/catalog", "Catalog"],
  ["/policies", "Policy"],
  ["/audit", "Audit"],
  ["/tenant", "Tenant"],
];
export function App() {
  const [session, setSession] = useState<Session | null>(null),
    [cache, setCache] = useState(() => new QueryClient());
  const disconnect = () => {
    session?.close();
    void cache.cancelQueries();
    cache.clear();
    setSession(null);
    setCache(new QueryClient());
  };
  return (
    <BrowserRouter>
      {session ? (
        <QueryClientProvider client={cache}>
          <SessionContext.Provider value={session}>
            <Shell key={session.cacheID} disconnect={disconnect} />
          </SessionContext.Provider>
        </QueryClientProvider>
      ) : (
        <Connection onConnect={setSession} />
      )}
    </BrowserRouter>
  );
}
function Shell({ disconnect }: { disconnect: () => void }) {
  const q = useRead<TenantDTO>("/gateway-admin/tenant", "Tenant");
  return (
    <div className="shell">
      <a className="skip" href="#content">
        Đến nội dung
      </a>
      <aside>
        <div className="brand">Hybrid AI Gateway</div>
        <p className="sidebar-label">QUẢN TRỊ</p>
        <nav aria-label="Điều hướng chính">
          {nav.map(([path, label]) => (
            <NavLink key={path} to={path} end={path === "/"}>
              {label}
            </NavLink>
          ))}
        </nav>
        <div className="sidebar-foot">Quản trị cục bộ</div>
      </aside>
      <div className="workspace">
        <header>
          <div>
            <span
              className="dot"
              style={q.error ? { background: "#ad3024" } : undefined}
            />{" "}
            {q.data?.name ||
              (q.error ? "Không tải được tenant" : "Đang tải tenant…")}
            <small>{q.data?.id}</small>
          </div>
          <div className="actions">
            <span>
              {q.error
                ? "Không xác minh được kết nối"
                : q.isPending
                  ? "Đang kiểm tra…"
                  : "Đã kết nối cục bộ"}
            </span>
            <button onClick={disconnect}>Ngắt kết nối</button>
          </div>
        </header>
        <main id="content">
          <ErrorBox error={q.error} />
          <Routes>
            <Route path="/" element={<Overview />} />
            <Route path="/projects" element={<Projects />} />
            <Route path="/keys" element={<Keys />} />
            <Route path="/catalog" element={<Catalog />} />
            <Route path="/policies" element={<Policies />} />
            <Route path="/audit" element={<Audit />} />
            <Route path="/tenant" element={<Tenant />} />
            <Route path="*" element={<h1>Không tìm thấy trang</h1>} />
          </Routes>
        </main>
      </div>
    </div>
  );
}
const root = document.getElementById("root");
if (root) createRoot(root).render(<App />);
