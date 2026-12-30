// Lingua dell'interfaccia, passo 2, area governance: le pagine di
// conformità, rischi, incidente, vulnerabilità e DevSecOps si aprono in inglese e non
// lasciano parole italiane tipiche dell'interfaccia. La lingua viene dal browser
// (Accept-Language), perché la persona non ha scelto: non tocca gli altri test.
import { test, expect, type Locator, type Page } from "@playwright/test";
import { apiAs, call, login, networkStalled, uniq } from "../fixtures";

test.use({ locale: "en-US" });

/** Parole che in inglese non devono più comparire nel testo visibile (sono testi del prodotto, non dati). */
const ITALIANO =
  /\b(Nessun|Nessuna|Aggiungi|Salva|Annulla|Scadenza|Scadute|Elenco|Vulnerabilità|Conformità|Controlli|Evidenze|Requisiti|Normative|Perimetri|Cruscotto|Fornitori|Incidenti|Rilasci|Politica|Chiudi|Cerca|Tutte|Tutti|Rischi|Applicazioni|Panoramica|Cataloghi|Servizi|Eccezioni|Gravità|Filtri|Mostra|Nascondi|Crea|Esporta|Importa)\b/;

/** Testi che non sono di questa area: arrivano dal server (passo 3) o da componenti comuni di altre aree. */
const ALTROVE =
  /Requisiti generali|Tutte le altre|Politica di sicurezza|Requisiti di progetto|Fornitori ICT censiti|Nessuna richiesta di change|Servizi critici colpiti|Nessun campo per questo tipo|Nessun collegamento/;

async function noItalian(page: Page, where: string, area: Locator = page.locator("main")) {
  const text = await area.innerText();
  const found = [...text.matchAll(new RegExp(`.{0,25}${ITALIANO.source}.{0,25}`, "g"))]
    .map((m) => m[0].replace(/\s+/g, " "))
    .filter((x) => !ALTROVE.test(x));
  expect(found, `${where}: parole italiane rimaste`).toEqual([]);
}

test("conformità in inglese: schede, panoramica, controlli e requisiti", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/compliance");
  await expect(page.getByRole("heading", { name: "Compliance", exact: true })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Overview" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Regulations" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Controls" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Evidence" })).toBeVisible();
  await expect(page.getByText("Coverage weighted by criticality")).toBeVisible();
  await noItalian(page, "conformità, panoramica");
  await page.getByRole("tab", { name: "Controls" }).click();
  await expect(page.getByRole("heading", { name: /Internal controls|Controls/ }).first()).toBeVisible();
  await noItalian(page, "conformità, controlli");
  await page.getByRole("tab", { name: "Applicability" }).click();
  await expect(page.getByText("Add a rule")).toBeVisible();
  await noItalian(page, "conformità, applicabilità");
  await page.getByRole("tab", { name: "Catalogs" }).click();
  await expect(page.getByText("Import a catalog")).toBeVisible();
  await noItalian(page, "conformità, cataloghi");
});

test("rischi in inglese: cruscotto, registro, fornitori e incidenti", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/risks");
  await expect(page.getByText("Risks and incidents").first()).toBeVisible();
  await expect(page.getByRole("tab", { name: "Dashboard" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "ICT providers" })).toBeVisible();
  await noItalian(page, "rischi, cruscotto");
  await page.getByRole("tab", { name: "Risks", exact: true }).click();
  await expect(page.locator("#contenuto .label").filter({ hasText: /^Search$/ })).toBeVisible();
  await noItalian(page, "rischi, registro");
  await page.getByRole("tab", { name: "ICT providers" }).click();
  await expect(page.getByText("New provider")).toBeVisible();
  await noItalian(page, "rischi, fornitori");
  await page.getByRole("tab", { name: "Incidents" }).click();
  await expect(page.getByRole("button", { name: "Report an incident" })).toBeVisible();
  await noItalian(page, "rischi, incidenti");
});

test("incidente in inglese: banda, impatto e notifiche normative", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  const inc = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Incident EN"),
    description: "Created by the end-to-end tests.",
    detected_at: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    clients_affected: 180000,
    clients_affected_pct: 14,
    downtime_minutes: 190,
    economic_impact_cents: 21000000,
    cause: "system",
  });
  await call(req, "POST", `/api/v1/elements/${inc.element.id}/transitions`, { to: "Classificato" });
  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);
  const band = page.getByLabel("To do on the incident");
  await expect(band.getByText("Next notification")).toBeVisible();
  await expect(band.getByRole("timer")).toContainText(/left|overdue/);
  await expect(page.getByRole("button", { name: "Prepare the notification" })).toBeVisible();
  const notices = page.getByRole("region", { name: "Regulatory notifications" });
  await expect(notices).toBeVisible();
  await noItalian(page, "incidente, banda", band);
  await noItalian(page, "incidente, notifiche", notices);
});

test("vulnerabilità in inglese: che cosa fare, elenco e decisioni", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/devsecops/vulnerabilities");
  await expect(page.getByRole("heading", { name: "Vulnerabilities", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByTestId("interventi-riepilogo")).toBeVisible();
  await noItalian(page, "vulnerabilità, che cosa fare");
  await page.getByTestId("vulnerabilita-altro").getByRole("link", { name: "Full list" }).click();
  await expect(page.getByText("Severity", { exact: true })).toBeVisible();
  await noItalian(page, "vulnerabilità, elenco");
  await page.getByRole("button", { name: "Decisions and exceptions" }).click();
  await expect(page.getByText("Vulnerability exceptions")).toBeVisible();
  await noItalian(page, "vulnerabilità, eccezioni");
});

test("DevSecOps in inglese: i pannelli, le metriche e l'aderenza della pipeline", async ({ page }) => {
  await login(page, "admin");
  for (const [path, title] of [
    ["/devsecops/map", "Map"],
    ["/devsecops/applications", "Applications"],
    ["/devsecops", "Overview"],
    ["/devsecops/dashboard", "Dashboard"],
    ["/devsecops/development", "Development"],
    ["/releases", "Releases and certifications"],
    ["/devsecops/environments", "Environments"],
    ["/settings/links", "Pipeline connections"],
  ]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: title, exact: true, level: 1 })).toBeVisible();
    await networkStalled(page);
    await noItalian(page, title);
  }
  await page.goto("/devsecops/metrics");
  await expect(page.getByRole("heading", { name: "Delivery metrics" })).toBeVisible();
  await noItalian(page, "metriche DORA");
  await page.goto("/settings/devsecops/policy?tab=adherence");
  await expect(page.getByRole("heading", { name: "Pipeline policy", exact: true })).toBeVisible();
  await networkStalled(page);
  await noItalian(page, "aderenza");
});

test("rischio, requisiti, architettura e politica della pipeline in inglese", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const risks = await call<{ items: { key: string }[] }>(req, "GET", "/api/v1/risks");
  expect(risks.items.length).toBeGreaterThan(0);
  await login(page, "admin");
  // La scadenza del trattamento si mostra solo se c'è: si simula nella risposta.
  await page.route(`**/api/v1/risks/${risks.items[0].key}`, async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), treatment_due: "2027-06-30" } });
  });
  await page.goto(`/e/${risks.items[0].key}?tab=details`);
  await expect(page.getByText("Inherent", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Treatment due date")).toBeVisible();
  // La cornice della pagina (schede, campi) è di un'altra area: si guarda solo la scheda dei dettagli.
  await noItalian(page, "dettaglio del rischio", page.getByRole("tabpanel").first());

  await page.goto("/requirements");
  await expect(page.getByText("To verify").first()).toBeVisible();
  await noItalian(page, "requisiti da verificare");

  await page.goto("/architecture");
  await expect(page.getByRole("heading", { name: "Architecture", exact: true })).toBeVisible();
  await expect(page.getByText("Logical assets").first()).toBeVisible();
  await noItalian(page, "architettura");

  await page.goto("/settings/devsecops/policy");
  await expect(page.getByRole("heading", { name: "Pipeline policy", exact: true })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Matrix" })).toBeVisible();
  await noItalian(page, "politica della pipeline");
});
