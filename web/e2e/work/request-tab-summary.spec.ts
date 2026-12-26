// Ogni scheda si apre sulla sintesi giusta.
// Richiesta «decisione prima» (numeri coerenti con la graduatoria), apertura predefinita per ruolo
// invariata, applicazione 360, telefono a 375 px e una vista in inglese.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

const MOBILE = { width: 375, height: 812 };

type Rank = { items: { key: string; position: number }[]; cut: number | null };

test("richiesta: si apre sulla sintesi, con i numeri della graduatoria e cosa manca", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "pmo");
  const rk = await call<Rank>(req, "GET", "/api/v1/portfolio/ranking");
  const me = rk.items.find((i) => i.key === "DEM-5")!;
  expect(me).toBeTruthy();
  const sum = await call<{ rank: { position: number; total: number }; missing: { kind: string }[] }>(
    req,
    "GET",
    "/api/v1/elements/DEM-5/summary",
  );
  // Una sola fonte: la posizione della sintesi è quella della graduatoria.
  expect(sum.rank.position).toBe(me.position);
  expect(sum.rank.total).toBe(rk.items.length);

  await login(page, "pmo");
  await page.goto("/e/DEM-5");
  await expect(page.getByRole("tab", { name: "Sintesi" })).toHaveAttribute("aria-selected", "true");
  const panel = page.getByRole("tabpanel");
  // Gli altri test creano richieste in parallelo: posizione e totale possono cambiare tra la
  // lettura dell'API e la pagina, quindi si controlla la forma «N di M», non i numeri.
  await expect(panel.getByText(/\d+ di \d+/).first()).toBeVisible();
  await expect(panel.getByRole("heading", { name: "Cosa serve per andare avanti" })).toBeVisible();
  await expect(panel.getByRole("heading", { name: "I numeri per decidere" })).toBeVisible();
  await expect(panel.getByText("Decisione in attesa")).toBeVisible();
  // Il pulsante porta alla scheda giusta.
  await panel.getByRole("button", { name: "Apri la decisione" }).click();
  await expect(page.getByRole("tab", { name: /Approvazioni/ })).toHaveAttribute("aria-selected", "true");
});

test("apertura predefinita per ruolo: la decisione in attesa batte la sintesi", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Una richiesta propria in approvazione (sotto 50 k€ decide lo sponsor): DEM-3 della demo è già
  // approvata dal comitato (scripts/dev-demo-project.sh).
  const r = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(r.req, uniq("Archivio delle decisioni"));
  await r.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key); // in Approvazione con il budget approvato
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();

  await login(page, "sponsor");
  await page.goto(`/e/${key}`);
  await expect(page.getByRole("tab", { name: /Approvazioni/ })).toHaveAttribute("aria-selected", "true");
  // Con la scheda indicata nel link vale il link.
  await page.goto(`/e/${key}?tab=summary`);
  await expect(page.getByRole("tab", { name: "Sintesi" })).toHaveAttribute("aria-selected", "true");
  // I link ai commenti (notifiche) aprono l'attività.
  await page.goto(`/e/${key}#commenti`);
  await expect(page.getByRole("tab", { name: "Attività" })).toHaveAttribute("aria-selected", "true");
});

test("applicazione 360: ciò che richiede azione in cima, numeri uguali alle pagine di dettaglio", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const dash = await call<{ kpis: { critical_open: number; overdue: number } }>(
    req,
    "GET",
    "/api/v1/devsecops/vuln/dashboard?application=ARC-6",
  );
  const a = await call<{
    vulns: { critical_open: number; overdue: number };
    requests: unknown[];
    incidents: unknown[];
    actions: { kind: string }[];
  }>(req, "GET", "/api/v1/architecture/applications/ARC-6/360");
  expect(a.vulns.critical_open).toBe(dash.kpis.critical_open);
  expect(a.vulns.overdue).toBe(dash.kpis.overdue);

  await login(page, "admin");
  await page.goto("/e/ARC-6");
  await expect(page.getByRole("tab", { name: "Scheda" })).toHaveAttribute("aria-selected", "true");
  const panel = page.getByRole("tabpanel");
  const attention = panel.getByRole("region", { name: "Da sistemare" });
  await expect(attention).toBeVisible();
  if (dash.kpis.critical_open > 0) await expect(attention.getByText(/vulnerabilit/).first()).toBeVisible();
  for (const name of ["Che cosa fa", "Con che tecnologie gira", "Con chi parla", "Responsabili e importanza"])
    await expect(panel.getByRole("region", { name, exact: true })).toBeVisible();
  await expect(panel.getByTestId("application-talks")).toContainText("Backend API clienti");
  // «Adesso» riassume le altre aree: ogni riga apre la scheda che la racconta.
  const now = page.getByTestId("application-now");
  await now.getByRole("button", { name: /^In produzione/ }).click();
  await expect(page.getByRole("tab", { name: "Codice e rilasci" })).toHaveAttribute("aria-selected", "true");
  await now.getByRole("button", { name: /^Rischi/ }).click();
  await expect(page.getByRole("tab", { name: "Sicurezza e continuità" })).toHaveAttribute("aria-selected", "true");
  for (const name of ["Vulnerabilità e SLA", "Rischi"])
    await expect(panel.getByRole("region", { name, exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "Lavori" }).click();
  // Un elenco vuoto non si mostra: senza niente che la tocchi resta una riga sola.
  await expect(panel.getByRole("region", { name: "Richieste e impatti aperti", exact: true })).toHaveCount(
    a.requests.length > 0 ? 1 : 0,
  );
  await expect(panel.getByRole("region", { name: "Incidenti", exact: true })).toHaveCount(
    a.incidents.length > 0 ? 1 : 0,
  );
});

test("telefono a 375 px: la sintesi è subito in vista e senza scorrimento laterale", async ({ page }) => {
  await page.setViewportSize(MOBILE);
  await login(page, "pmo");
  await page.goto("/e/DEM-5");
  const panel = page.getByRole("tabpanel");
  await expect(panel.getByRole("heading", { name: "Cosa serve per andare avanti" })).toBeVisible();
  await expect(panel.getByRole("button", { name: "Apri la decisione" })).toBeInViewport();
  const box = await panel.getByRole("button", { name: "Apri la decisione" }).boundingBox();
  expect(box!.height).toBeGreaterThanOrEqual(43.5);
  await expectNoHorizontalScroll(page);

  await login(page, "admin");
  await page.goto("/e/ARC-6");
  await expect(page.getByRole("tabpanel").getByRole("region", { name: "Da sistemare" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test.describe("in inglese", () => {
  test.use({ locale: "en-US" });
  test("richiesta e applicazione", async ({ page }) => {
    await login(page, "pmo");
    await page.goto("/e/DEM-5");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    const panel = page.getByRole("tabpanel");
    await expect(page.getByRole("tab", { name: "Summary" })).toHaveAttribute("aria-selected", "true");
    await expect(panel.getByRole("heading", { name: "What's needed to move forward" })).toBeVisible();
    await expect(panel.getByRole("heading", { name: "The numbers to decide on" })).toBeVisible();
    await expect(panel.getByText(/^\d+ of \d+$/)).toBeVisible();
    await page.goto("/e/ARC-6");
    await expect(page.getByRole("tabpanel").getByRole("region", { name: "To fix" })).toBeVisible();
    await expect(page.getByRole("tabpanel").getByRole("region", { name: "What it does" })).toBeVisible();
    const text = await page.getByRole("tabpanel").innerText();
    expect(text).not.toMatch(/\b(Apri|Dettaglio|Tocca a|Nessun[aoi]?)\b/);
  });
});
