import { it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { SessionContext } from "../../app/session";
import { Session } from "../../lib/api/client";
import { ResourceField } from "./ResourceField";

it("submits a server ID from the chooser and permits an explicit ID outside the loaded page", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          data: [
            {
              id: "provider-1",
              name: "Local GPU",
              kind: "vllm",
              active: true,
              revision: 1,
              created_at: "2026-12-20T00:00:00Z",
            },
          ],
          limit: 100,
        }),
      ),
    ),
  );
  const user = userEvent.setup();
  render(
    <MemoryRouter>
      <QueryClientProvider client={new QueryClient()}>
        <SessionContext.Provider value={new Session("test")}>
          <form data-testid="resource">
            <ResourceField source="providers" name="provider_id" />
          </form>
        </SessionContext.Provider>
      </QueryClientProvider>
    </MemoryRouter>,
  );
  await screen.findByRole("option", { name: /Local GPU/ });
  const select = screen.getByRole("combobox", { name: "Provider" });
  const form = screen.getByTestId("resource") as HTMLFormElement;
  await user.selectOptions(select, "provider-1");
  expect(new FormData(form).getAll("provider_id")).toEqual(["provider-1"]);
  await user.selectOptions(select, "manual");
  await user.type(
    screen.getByLabelText("ID · Provider"),
    "provider-outside-page",
  );
  expect(new FormData(form).getAll("provider_id")).toEqual([
    "provider-outside-page",
  ]);
  await user.selectOptions(select, "provider-1");
  expect(screen.queryByLabelText("ID · Provider")).not.toBeInTheDocument();
  expect(new FormData(form).getAll("provider_id")).toEqual(["provider-1"]);
});
