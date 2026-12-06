import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

// In development proxy /api to the Go API so the browser sees one origin,
// exactly as nginx does in Kubernetes. `make dev` runs the API on API_PORT.
export default defineConfig(({ mode }) => {
  const apiPort = loadEnv(mode, ".", "API_").API_PORT || "8080";
  return {
    plugins: [react()],
    server: {
      port: 5173,
      proxy: { "/api": `http://localhost:${apiPort}` },
    },
  };
});
