import { readFileSync } from "node:fs";
import { randomUUID } from "node:crypto";
import { resolve } from "node:path";
import type { Page } from "@playwright/test";
import { call, createTenant, login } from "./fixtures";

// Percorsi statici del router, compresi quelli registrati con eaPage.
// I rimandi portano a pagine già incluse. Il consenso OAuth richiede parametri specifici.
const router = readFileSync(resolve(import.meta.dirname, "..", "src", "router.tsx"), "utf8");
const excluded = new Set(["/", "/continuity", "/ranking", "/settings/path", "/authorize"]);
const percorsi = router.matchAll(/(?:\bpath\s*:\s*|\beaPage\(\s*)["'](\/[^"'$]*)["']/g);
export const staticPages = [...new Set(Array.from(percorsi, (m) => m[1]))].filter((p) => !excluded.has(p)).sort();

// Discovery richiede un'attivazione esplicita. Lascia intatta la demo condivisa
// fra i worker e misura la pagina operativa in un'organizzazione dedicata.
export async function accediPerVista(page: Page, utente: string, path: string) {
  await login(page, utente);
  if (path !== "/discovery" && path !== "/settings/discovery") return;
  const slug = "visiva-" + randomUUID().slice(0, 12);
  await createTenant(page.request, "Collaudo " + slug, slug);
  await login(page, utente, slug);
  await call(page.request, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
}
