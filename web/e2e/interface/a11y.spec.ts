// Accessibilità di base con axe-core (MPL-2.0, solo sviluppo) sulle pagine principali:
// regole WCAG 2.1 A e AA; il test fallisce per le violazioni gravi (serious, critical).
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { login } from "../fixtures";
import { networkStalled } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
// La CSP dell'app (script-src 'self') blocca lo script iniettato: solo qui la si ignora.
test.use({ bypassCSP: true });

type Violation = { id: string; impact: string; help: string; nodes: { target: string[]; failureSummary: string }[] };

async function axe(page: Page): Promise<Violation[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations.map((v: Violation) => ({
      id: v.id,
      impact: v.impact,
      help: v.help,
      nodes: v.nodes.slice(0, 5).map((n) => ({ target: n.target, failureSummary: n.failureSummary })),
    }));
  });
}

const pages: { who: string; path: string; ready: RegExp }[] = [
  { who: "dm", path: "/home", ready: /, Sara$/ },
  { who: "admin", path: "/home?view=overview", ready: /, Admin$/ },
  { who: "sicurezza", path: "/charts/new?source=vulnerabilities", ready: /Crea grafico/ },
  { who: "dm", path: "/charts", ready: /I miei grafici/ },
  { who: "dm", path: "/requests", ready: /^Richieste$/ },
  { who: "dm", path: "/requests?view=table", ready: /^Richieste$/ },
  { who: "dm", path: "/e/DEM-3", ready: /Portale clienti B2B/ },
  { who: "dm", path: "/e/DEM-3?tab=analysis", ready: /Portale clienti B2B/ },
  { who: "dm", path: "/e/DEM-3?tab=requirements", ready: /Portale clienti B2B/ },
  { who: "dm", path: "/requests/DEM-3/plan", ready: /Portale clienti B2B|Piano/ },
  { who: "sponsor", path: "/approvals", ready: /Le mie approvazioni/ },
  { who: "pmo", path: "/dashboard", ready: /Cruscotto di portafoglio/ },
  { who: "pmo", path: "/control-room", ready: /Portafoglio/ },
  { who: "pmo", path: "/roadmap", ready: /Roadmap/ },
  { who: "lead", path: "/delivery/board?space=WEB", ready: /Board · Web/ },
  { who: "lead", path: "/delivery/backlog?space=WEB", ready: /Backlog/ },
  { who: "sicurezza", path: "/assessments", ready: /valutazioni/i },
  { who: "sicurezza", path: "/requirements", ready: /Da verificare/ },
  { who: "admin", path: "/settings/fields", ready: /Campi personalizzati/ },
  { who: "admin", path: "/settings/types", ready: /Tipi di elemento/ },
  { who: "admin", path: "/processes/demand_standard", ready: /Ciclo di vita della domanda/ },
  { who: "admin", path: "/settings/people", ready: /Persone e accessi/ },
  { who: "dm", path: "/notifications", ready: /Attività/ },
  { who: "dm", path: "/profile", ready: /Sara Villa/ },
  { who: "richiedente", path: "/portal", ready: /^Ciao / },
  { who: "richiedente", path: "/portal/new?kind=business_request", ready: /Nuova richiesta/ },
];

for (const p of pages) {
  test(`axe: ${p.path}`, async ({ page }) => {
    await login(page, p.who);
    await page.goto(p.path);
    await expect(page.getByRole("heading", { level: 1, name: p.ready })).toBeVisible();
    await networkStalled(page);
    const bad = (await axe(page)).filter((v) => v.impact === "serious" || v.impact === "critical");
    expect(bad, JSON.stringify(bad, null, 1)).toEqual([]);
  });
}

test("axe: pagina di accesso", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Accedi" })).toBeVisible();
  const bad = (await axe(page)).filter((v) => v.impact === "serious" || v.impact === "critical");
  expect(bad, JSON.stringify(bad, null, 1)).toEqual([]);
});
