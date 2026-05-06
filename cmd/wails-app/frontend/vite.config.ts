import { defineConfig } from "vite"
import react from "@vitejs/plugin-react"
import tailwindcss from "@tailwindcss/vite"
import path from "node:path"

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
      // In a real Wails build, wailsjs/ is generated and takes over.
      // For browser preview/dev, this falls back to the mock.
      "@wails/app": path.resolve(__dirname, "./src/mocks/wails.ts"),
    },
  },
  build: {
    // Output to the path that go:embed expects
    outDir: "dist",
  },
  server: {
    host: "0.0.0.0",
    port: 5173,
  },
})
