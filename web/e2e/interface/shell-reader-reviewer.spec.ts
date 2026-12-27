// Ritocchi della struttura comune (giro J): senza DORA nessuna etichetta «DORA» in
// architettura e nella scheda dell'incidente; il revisore (sola lettura) non vede i moduli di scrittura; il
// portale di un Lettore spiega che cosa può fare e fa decidere; la nota dei pulsanti disattivati si legge; il
// referente conta nel team; il fondo della pagina libero a 375 px; il CSV del registro con chiave e titolo.
import { test, expect, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { apiAs, call, createTenant, login, memberId, newRequest, scegli, uniq, openSection } from "../fixtures";
import { networkStalled } from "../fixtures";

const SHOTS = process.env.E2E_SHOTS ?? "test-results/schermate/voltaria-j";
const MOBILE = { width: 375, height: 812 };
const DESKTOP = { width: 1400, height: 900 };

async function photo(page: Page, nome: string) {
  mkdirSync(SHOTS, { recursive: true });
  for (const [tag, size] of [
    ["1400", DESKTOP],
    ["375", MOBILE],
  ] as const) {
    await page.setViewportSize(size);
    await page.screenshot({ path: `${SHOTS}/${nome}-${tag}.png`, fullPage: false });
  }
  await page.setViewportSize(DESKTOP);
}

test("senza DORA, architettura e scheda dell'incidente non portano l'etichetta «DORA»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: platform } = await apiAs(playwright, baseURL!, "admin");
  const slug = `ritocchi-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(platform, "Org ritocchi " + slug, slug);
  await platform.dispose();
  const { req } = await apiAs(playwright, baseURL!, "admin", slug);
  await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, grc: true } });
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nPAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n",
  });
  await call(req, "PUT", "/api/v1/regulations", { dora: false });
  const apps = await call<{ items: { key: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  const inc = await call<{ key: string }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Incidente con impatti"),
    description: "Creato dai test.",
    detected_at: new Date(Date.now() - 3_600_000).toISOString(),
  });
  await call(req, "POST", `/api/v1/incidents/${inc.key}/links`, { target: apps.items[0].key });

  await login(page, "admin", slug);
  await page.goto("/architecture");
  await expect(page.getByRole("button", { name: /Modulo pagamenti/ }).first()).toBeVisible();
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await page.goto("/architecture?tab=applications");
  await expect(page.getByText("Modulo pagamenti").first()).toBeVisible();
  await expect(page.getByText("Funzione critica", { exact: true }).first()).toBeVisible();
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await page
    .getByRole("button", { name: /Nuova applicazione|Aggiungi/ })
    .first()
    .click()
    .catch(() => undefined);
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await photo(page, "architettura-senza-dora");

  await page.goto(`/e/${inc.key}`);
  // L'applicazione collegata sta in «Collegamenti», che nella colonna laterale parte chiusa.
  await openSection(page, "Collegamenti");
  await expect(page.getByText("Modulo pagamenti").first()).toBeVisible();
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await photo(page, "incidente-senza-dora");

  // La scheda di un'applicazione critica e la politica delle vulnerabilità.
  await page.goto(`/e/${apps.items[0].key}`);
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await page.goto("/settings/vulnerabilities");
  await expect(page.getByText("Funzione essenziale o importante: durata dello SLA")).toBeVisible();
  expect(await page.locator("body").innerText()).not.toContain("DORA");
  await req.dispose();
});

test("il revisore non vede i moduli di scrittura: nuova richiesta e trasferimento del budget", async ({ page }) => {
  await login(page, "revisore");
  await page.goto("/requests/new");
  await expect(page.getByText("Non puoi creare richieste con il tuo ruolo")).toBeVisible();
  await expect(page.getByRole("button", { name: "Crea in bozza" })).toHaveCount(0);
  await photo(page, "nuova-richiesta-revisore");
  await page.goto("/budget");
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
  const rows = page.getByTestId("aree-anno").locator("tr[data-area] button");
  await rows.first().click();
  await expect(page.getByTestId("area-aperta")).toBeVisible();
  await expect(page.getByRole("form", { name: "Porta qui altri soldi" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Cambia gli importi" })).toHaveCount(0);
  await photo(page, "budget-revisore");
  // Chi può scrivere lo vede ancora.
  await login(page, "admin");
  await page.goto("/budget");
  await rows.first().click();
  await expect(page.getByRole("form", { name: "Porta qui altri soldi" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Cambia gli importi" })).toBeVisible();
});

test("il Lettore apre il portale: una pagina che spiega, non un errore", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/portal");
  const explain = page.getByTestId("portale-solo-lettura");
  await expect(explain).toContainText("Il tuo ruolo non può aprire richieste");
  await expect(explain).toContainText("amministratore dell'organizzazione");
  await expect(page.getByText("operazione non consentita")).toHaveCount(0);
  await photo(page, "portale-lettore");
});

test("il Lettore decide dal portale e la nota dei pulsanti disattivati si legge", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const sponsor = await memberId(admin.req, "Marta Ferri"); // sponsor@demo.test: solo il ruolo Lettore
  const { key } = await newRequest(admin.req, uniq("Richiesta da decidere al Lettore"), {
    extra: { sponsor_id: sponsor },
  });
  const ov = await call<{ fiscal_years: { id: string; status: string }[]; categories: { id: string }[] }>(
    admin.req,
    "GET",
    "/api/v1/finance/overview",
  );
  let fy = ov.fiscal_years.find((f) => f.status === "open")?.id;
  if (!fy) {
    const year = 9100 + Math.floor(Math.random() * 800);
    fy = (
      await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/fiscal-years", {
        name: `E2E ${year}`,
        start_date: `${year}-01-01`,
        end_date: `${year}-12-31`,
      })
    ).id;
  }
  const b = await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy,
    note: "Budget",
    lines: [{ cost_category_id: ov.categories[0].id, amount_cents: 700_000 }],
  });
  await call(admin.req, "POST", `/api/v1/finance/budgets/${b.id}/submit`);

  await login(page, "sponsor");
  await page.goto("/portal");
  await expect(page.getByTestId("portale-solo-lettura")).toBeVisible();
  const da = page.getByTestId("portale-da-decidere");
  await expect(da).toContainText(key);
  await page.goto(`/portal/requests/${key}`);
  const box = page.getByTestId("portale-decisione");
  await expect(box).toBeVisible();
  await expect(box.getByTestId("portale-nota-motivo")).toContainText(
    "Per rinviare, respingere o mettere condizioni scrivi la nota",
  );
  await expect(box.getByRole("button", { name: "Rinvia" })).toHaveAttribute("aria-describedby", /portale-nota-/);
  await photo(page, "portale-decisione-nota");
  await box.getByRole("textbox", { name: /Nota o condizioni/ }).fill("Servono i numeri");
  await expect(box.getByTestId("portale-nota-motivo")).toHaveCount(0);
  await expect(box.getByRole("button", { name: "Rinvia" })).toBeEnabled();
  await admin.req.dispose();
});

test("un team con il solo referente non è «senza persone»", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const nome = uniq("Team del referente");
  const t = await call<{ id: string }>(admin.req, "POST", "/api/v1/teams", { name: nome });
  await call(admin.req, "PATCH", `/api/v1/teams/${t.id}`, { name: nome, lead_id: admin.me.active_tenant!.member_id });
  await login(page, "admin");
  await page.goto("/time/team");
  const sez = page.getByRole("region", { name: nome });
  await expect(sez).toBeVisible();
  await expect(sez).toContainText("solo il referente");
  await expect(sez).not.toContainText("senza persone");
  // Aggiunto anche fra le persone resta il referente, e la riga lo dice.
  const people = await call<{ items: { id: string; display_name: string }[] }>(admin.req, "GET", "/api/v1/members");
  const me = people.items.find((m) => m.id === admin.me.active_tenant!.member_id)!.display_name;
  await scegli(sez.getByRole("combobox", { name: "Aggiungi una persona" }), me);
  await sez.getByRole("button", { name: "Aggiungi", exact: true }).click();
  await expect(sez.getByRole("combobox", { name: `Ruolo di ${me}` })).toContainText("Referente");
  await expect(sez.getByTestId(`team-referente-${t.id}`)).toContainText(me);
  await admin.req.dispose();
});

test("a 375 px «+ Crea» resta in testata e lascia libero il fondo della pagina", async ({ page }) => {
  await login(page, "admin");
  await page.setViewportSize(MOBILE);
  for (const path of ["/budget", "/time/team"]) {
    await page.goto(path);
    await expect(page.getByRole("button", { name: /Crea/ }).first()).toBeVisible();
    await networkStalled(page);
    await expect(page.getByText("Caricamento")).toHaveCount(0);
    const crea = page.locator("header").getByRole("button", { name: "+ Crea", exact: true });
    await expect(crea).toBeInViewport();
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await expect(crea).toBeInViewport();
    await expect(page.locator("button.fixed").filter({ hasText: "Crea" })).toHaveCount(0);
    const fine = page
      .locator("main#contenuto")
      .locator("table:visible, [role=table]:visible, section:visible, form:visible")
      .last();
    await expect(fine).toBeInViewport();
    expect(await fine.evaluate((node) => node.getBoundingClientRect().bottom <= innerHeight + 1)).toBe(true);
    await page.screenshot({ path: `${SHOTS}/fondo-${path.replace(/\W/g, "")}-375.png` });
  }
});

test("il CSV del registro di audit ha chiave e titolo dell'elemento", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const titolo = uniq("Elemento per il CSV");
  const { key } = await newRequest(admin.req, titolo);
  await login(page, "admin");
  const r = await page.request.get("/api/v1/audit/export?action=element.create");
  const csv = await r.text();
  expect(csv.split("\n")[0]).toContain("chiave_oggetto,titolo_oggetto");
  expect(csv).toContain(`${key},${titolo}`);
  await admin.req.dispose();
});

test("a 375 px Esc chiude prima la ricerca e poi il menu, il piano di continuità ha comandi da 44 px", async ({
  page,
}) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  await page.goto("/architecture/continuity/test");
  const menu = page.locator('header button[aria-controls="menu-principale"]');
  await menu.click();
  await page.locator("header.ux-mobile .ux-search").click();
  const search = page.getByRole("combobox", { name: "Cerca elementi, pagine e azioni" });
  await expect(search).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(search).toBeHidden();
  await expect(menu).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Escape");
  await expect(menu).toHaveAttribute("aria-expanded", "false");
  await expect(menu).toBeFocused();
  const tabs = page.getByRole("navigation", { name: "Sezioni della continuità" }).getByRole("link");
  await expect(tabs).toHaveCount(3);
  for (const el of [
    ...(await tabs.all()),
    page.getByRole("button", { name: "Anno precedente" }),
    page.getByRole("button", { name: "Anno successivo" }),
  ]) {
    const box = await el.boundingBox();
    expect(box?.width).toBeGreaterThanOrEqual(44);
    expect(box?.height).toBeGreaterThanOrEqual(44);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBe(0);
});
