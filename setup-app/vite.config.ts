import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  clearScreen: false,
  // TAURI_DEV_HOST is set by tauri android dev, for a real phone
  server: { port: 1420, strictPort: true, host: process.env.TAURI_DEV_HOST || false },
});
