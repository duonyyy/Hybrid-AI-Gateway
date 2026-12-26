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
export const capabilityNames = {
  chat: "Trò chuyện",
  embeddings: "Embedding",
  streaming: "Trả kết quả theo luồng",
  images: "Hình ảnh",
  audio: "Âm thanh",
  tools: "Gọi công cụ",
  structured_output: "Đầu ra có cấu trúc",
  sampling: "Lấy mẫu",
  stop: "Chuỗi dừng",
  embedding_dimensions: "Tùy chỉnh số chiều embedding",
};
export function Capabilities({ required = false }: { required?: boolean }) {
  return (
    <details>
      <summary>{required ? "Khả năng bắt buộc" : "Khả năng hỗ trợ"}</summary>
      <div className="grid">
        <Input
          name="context_tokens"
          label="Độ dài ngữ cảnh (token)"
          defaultValue="4096"
        />
        <Input
          name="max_output_tokens"
          label="Số token đầu ra tối đa"
          defaultValue="512"
        />
        {capabilityFlags.map((k) => (
          <Check
            key={k}
            name={k}
            label={capabilityNames[k]}
            defaultChecked={k === "chat"}
          />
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
