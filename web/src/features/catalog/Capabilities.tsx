import { Check, Input } from "../../components/common";
import { int64 } from "../../lib/api/client";
export const capabilityFlags = [
  "chat",
  "embeddings",
  "streaming",
  "images",
  "audio",
  "tools",
  "structured_output",
  "sampling",
  "stop",
  "embedding_dimensions",
] as const;
export function Capabilities() {
  return (
    <details>
      <summary>Capabilities</summary>
      <div className="grid">
        <Input
          name="context_tokens"
          label="Context tokens"
          defaultValue="4096"
        />
        <Input
          name="max_output_tokens"
          label="Max output tokens"
          defaultValue="512"
        />
        {capabilityFlags.map((k) => (
          <Check key={k} name={k} label={k} defaultChecked={k === "chat"} />
        ))}
      </div>
    </details>
  );
}
export function capabilities(f: FormData) {
  return {
    ...Object.fromEntries(capabilityFlags.map((k) => [k, f.has(k)])),
    context_tokens: int64(String(f.get("context_tokens"))),
    max_output_tokens: int64(String(f.get("max_output_tokens"))),
  };
}
