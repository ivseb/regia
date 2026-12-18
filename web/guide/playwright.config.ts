// Video delle guide pratiche (docs/guide/): ogni capitolo è uno script che guida l'interfaccia
// sui dati di esempio e lo «studio» (studio.ts) lo riprende, una volta per lingua. Si usa lo
// stesso server delle prove e2e (seed + dati demo); niente di ciò che è qui entra nel binario.
//
//   pnpm guide                 registra tutti i capitoli, in inglese e in italiano
//   pnpm guide -g richieste    solo i capitoli che contengono «richieste» nel titolo
//   pnpm guide --project=en    una sola lingua
import { defineConfig } from "@playwright/test";

const port = Number(process.env.E2E_PORT || 8149);
const baseURL = process.env.E2E_URL || `http://e2e.localhost:${port}`;
process.env.E2E_PORT = String(port);
const use = {
  baseURL,
  channel: "chrome",
  viewport: { width: 1280, height: 720 },
  deviceScaleFactor: 2,
  timezoneId: "Europe/Rome",
  colorScheme: "light" as const,
  bypassCSP: true,
};

export default defineConfig({
  testDir: "capitoli",
  testMatch: "*.ts",
  globalSetup: "../e2e/global-setup.ts",
  timeout: 600_000,
  expect: { timeout: 15_000 },
  // Una ripresa alla volta: il tempo dei gesti deve essere quello vero, non quello di una macchina carica.
  workers: 1,
  fullyParallel: false,
  retries: 0,
  reporter: "list",
  projects: [
    { name: "en", use: { ...use, locale: "en-US" } },
    { name: "it", use: { ...use, locale: "it-IT" } },
  ],
});
