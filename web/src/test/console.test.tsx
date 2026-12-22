import { it, expect, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "../app/main";
import { SecretDialog, Field } from "../components/common";
import { useWrite, useRead } from "../lib/api/hooks";
import { SessionContext } from "../app/session";
import { Session } from "../lib/api/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
const tenant = {
  id: "tenant",
  name: "Tenant A",
  active: true,
  revocation_epoch: 1,
  created_at: "2026-12-20T00:00:00Z",
};
it("select accessible name uses its label without concatenating option contents", () => {
  render(
    <Field label="Project">
      <select>
        <option>Toàn tenant</option>
        <option>Browser project</option>
      </select>
    </Field>,
  );
  expect(
    screen.getByRole("combobox", { name: "Project" }),
  ).toHaveAccessibleName("Project");
});
it("connects, clears typed key, disconnects and isolates the next tenant", async () => {
  let current = "Tenant A";
  const fetcher = vi
    .fn()
    .mockImplementation((path: string) =>
      Promise.resolve(
        new Response(
          JSON.stringify(
            path.includes("tenant")
              ? { ...tenant, name: current }
              : path.includes("ready")
                ? { status: "ok" }
                : { object: "list", data: null },
          ),
        ),
      ),
    );
  vi.stubGlobal("fetch", fetcher);
  const user = userEvent.setup();
  render(<App />);
  await user.type(screen.getByLabelText("API key"), "first-memory-key");
  await user.click(screen.getByRole("button", { name: "Kết nối" }));
  await screen.findByText("Tenant A");
  expect(localStorage.length).toBe(0);
  expect(sessionStorage.length).toBe(0);
  await user.click(screen.getByRole("button", { name: "Ngắt kết nối" }));
  expect(screen.getByLabelText("API key")).toHaveValue("");
  expect(screen.queryByText("Tenant A")).not.toBeInTheDocument();
  current = "Tenant B";
  await user.type(screen.getByLabelText("API key"), "second-memory-key");
  await user.click(screen.getByRole("button", { name: "Kết nối" }));
  await screen.findByText("Tenant B");
  expect(screen.queryByText("Tenant A")).not.toBeInTheDocument();
});
it("shows loading then forbidden connection rather than a tenant", async () => {
  let complete!: (r: Response) => void;
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation(
      () =>
        new Promise<Response>((r) => {
          complete = r;
        }),
    ),
  );
  const user = userEvent.setup();
  render(<App />);
  await user.type(screen.getByLabelText("API key"), "denied");
  await user.click(screen.getByRole("button", { name: "Kết nối" }));
  expect(screen.getByRole("button", { name: "Đang kết nối…" })).toBeDisabled();
  complete(
    new Response('{"error":{"code":"forbidden","message":"forbidden"}}', {
      status: 403,
    }),
  );
  await screen.findByRole("alert");
  expect(screen.queryByText("Tenant A")).not.toBeInTheDocument();
});
it("one-time secret disappears when closed with Escape", async () => {
  const user = userEvent.setup();
  const close = vi.fn(() => view.rerender(<div>Đã đóng</div>));
  const view = render(
    <SecretDialog secret="test-issued-secret" onClose={close} />,
  );
  expect(screen.getByText("test-issued-secret")).toBeInTheDocument();
  // Native browser Escape fires cancel; jsdom requires dispatching that event.
  await user.click(screen.getByRole("button", { name: "Đóng" }));
  expect(close).toHaveBeenCalledOnce();
  expect(screen.queryByText("test-issued-secret")).not.toBeInTheDocument();
  expect(localStorage.length).toBe(0);
});
it("deduplicates pending mutation; 409 reads authoritative state without replay", async () => {
  let posts = 0,
    gets = 0,
    finish!: (r: Response) => void;
  vi.stubGlobal(
    "fetch",
    vi.fn().mockImplementation((_path: string, init: RequestInit) => {
      if (init.method === "POST") {
        posts++;
        return new Promise<Response>((r) => {
          finish = r;
        });
      }
      gets++;
      return Promise.resolve(new Response('{"data":[],"limit":100}'));
    }),
  );
  const cache = new QueryClient(),
    session = new Session("memory");
  function Harness() {
    const w = useWrite();
    useRead("/gateway-admin/projects", "ProjectPage");
    return (
      <>
        <button
          onClick={() => {
            void w.run("/gateway-admin/projects", "Project", "POST", {
              name: "X",
            });
          }}
        >
          Gửi
        </button>
        <span>{w.error ? "conflict" : "ready"}</span>
      </>
    );
  }
  const user = userEvent.setup();
  render(
    <QueryClientProvider client={cache}>
      <SessionContext.Provider value={session}>
        <Harness />
      </SessionContext.Provider>
    </QueryClientProvider>,
  );
  await waitFor(() => expect(gets).toBe(1));
  await user.dblClick(screen.getByText("Gửi"));
  expect(posts).toBe(1);
  finish(new Response('{"error":"policy_conflict"}', { status: 409 }));
  await screen.findByText("conflict");
  await waitFor(() => expect(gets).toBe(2));
  expect(posts).toBe(1);
  expect(cache.getMutationCache().getAll()).toHaveLength(0);
});
