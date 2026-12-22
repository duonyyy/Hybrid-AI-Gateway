import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
// Fixed routes and loopback targets only. No user-controlled proxy destination.
export default defineConfig({
  plugins: [react()],
  server: {
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    fs: {
      deny: [
        "**/.git/**",
        "**/.env",
        "**/.env.*",
        "**/*.{crt,pem}",
        "**/.runtime/**",
      ],
    },
    proxy: {
      "^/gateway-admin(?:/|$)": {
        target: "http://127.0.0.1:8081",
        rewrite: (p) => p.replace(/^\/gateway-admin/, "/admin/v1"),
      },
      "^/gateway-models(?:\\?|$)": {
        target: "http://127.0.0.1:8080",
        rewrite: (p) => p.replace(/^\/gateway-models/, "/v1/models"),
      },
      "^/gateway-ready$": {
        target: "http://127.0.0.1:8081",
        rewrite: () => "/readyz",
      },
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
  },
});
