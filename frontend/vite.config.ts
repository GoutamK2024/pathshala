import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const backendURL = process.env.PATHSHALA_BACKEND_URL ?? "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": backendURL,
    },
  },
});
