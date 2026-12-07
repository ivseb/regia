import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// La build finisce dentro il pacchetto Go che la include nel binario (go:embed).
// In sviluppo le chiamate /api vanno al backend locale.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: "../internal/webui/dist/app",
    emptyOutDir: true,
    sourcemap: false,
    // I caratteri restano file: dentro il CSS (data:) la politica di sicurezza della pagina li blocca.
    assetsInlineLimit: (file) => (file.endsWith(".woff2") ? false : undefined),
  },
  server: {
    proxy: { "/api": "http://127.0.0.1:8080" },
  },
});
