import { it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import type { PolicySpec } from "../../lib/api/contract";
import { PolicySummary, microAmount } from "./PolicySummary";

it("converts exact micro-unit integers without losing precision", () => {
  expect(microAmount(9007199254740993n)).toBe("9007199254.740993");
  expect(microAmount(1000000)).toBe("1");
  expect(microAmount(1)).toBe("0.000001");
});
it("shows constraints and fallback IDs from the actual spec including values beyond JS safe integer", () => {
  const spec: PolicySpec = {
    aliases: ["rag"],
    local_only: true,
    allow_cloud: false,
    regions: ["vn"],
    strategies: ["direct"],
    allowed_models: [],
    allowed_providers: [],
    allowed_endpoints: [],
    candidates: [],
    fallback_endpoints: ["endpoint-second"],
    required_capabilities: {
      chat: true,
      embeddings: false,
      streaming: true,
      images: false,
      audio: false,
      tools: false,
      structured_output: false,
      sampling: false,
      stop: false,
      embedding_dimensions: false,
      context_tokens: 8192,
      max_output_tokens: 1024,
    },
    spending: {
      currency: "USD",
      max_request_micros: 9007199254740993n,
      max_period_micros: 9007199254740994n,
      period_seconds: 3600,
    },
  };
  const view = render(<PolicySummary spec={spec} />);
  expect(screen.getByText("8192 token")).toBeInTheDocument();
  expect(screen.getByText("1024 token")).toBeInTheDocument();
  expect(screen.getByText(/9007199254.740993 USD/)).toBeInTheDocument();
  expect(screen.getByText("endpoint-second")).toBeInTheDocument();
  view.rerender(
    <PolicySummary
      spec={{ ...spec, spending: null, fallback_endpoints: [] }}
    />,
  );
  expect(screen.queryByText("endpoint-second")).not.toBeInTheDocument();
  expect(screen.queryByText(/9007199254.740993 USD/)).not.toBeInTheDocument();
});
