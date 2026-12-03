import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // dist/.keep stays committed so the Go embed always compiles; the app goes in dist/app.
  build: { outDir: "dist/app", emptyOutDir: true },
  // `npm run dev` proxies the API to a locally running Go server.
  server: { proxy: { "/api": "http://localhost:8080" } },
});
