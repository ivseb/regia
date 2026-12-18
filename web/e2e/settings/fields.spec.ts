// Campi personalizzati: l'amministratore crea un campo e lo associa alle richieste, il demand
// manager lo compila nel dettaglio e lo usa come filtro nella query.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq, scegli } from "../fixtures";

test("campi personalizzati: crea, compila e filtra con la query", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Rinnovo dei badge di accesso");
  const other = uniq("Rinnovo dei tornelli");
  const { key } = await newRequest(req, title);
  const { key: otherKey } = await newRequest(req, other);
  await req.dispose();

  const name = uniq("Utenti coinvolti");
  const fkey = name.toLowerCase().replace(/[^a-z0-9]+/g, "_");
  await login(page, "admin");
  await page.goto("/configurazione/campi");
  await page.getByRole("button", { name: "Nuovo campo" }).click();
  const editor = page.getByRole("complementary", { name: "Modifica del campo" });
  await editor.getByLabel("Nome", { exact: true }).fill(name);
  await expect(editor.getByLabel(/^Chiave/)).toHaveValue(fkey);
  await scegli(editor.getByLabel(/^Tipo di dato/), "Numero intero");
  await editor.getByRole("button", { name: "Crea il campo" }).click();

  // Associazione alle business request.
  const assoc = editor.locator("div.border", { hasText: "Richiesta" }).filter({ hasText: "business_request" }).first();
  await assoc.getByRole("button", { name: "Associa" }).click();
  await assoc.getByRole("button", { name: "Associa", exact: true }).last().click();
  await expect(assoc.getByText("Facoltativo")).toBeVisible();

  // Il campo compare nel dettaglio della richiesta e si compila sul posto.
  await page.goto(`/e/${key}`);
  await page.getByRole("button", { name: `Modifica ${name}` }).click();
  const form = page
    .locator("form")
    .filter({ has: page.getByRole("button", { name: "Salva", exact: true }) })
    .first();
  await form.locator("input").first().fill("250");
  await form.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByRole("button", { name: `Modifica ${name}` })).toContainText("250");

  // Filtro con la query: la richiesta con 250 utenti c'è, l'altra (vuota) no.
  await page.goto(`/richieste?q=${encodeURIComponent(`tipo: business_request ${fkey}: >100`)}`);
  await expect(page.getByRole("link", { name: key, exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: otherKey, exact: true })).toHaveCount(0);
  await page.goto(`/richieste?q=${encodeURIComponent(`tipo: business_request ${fkey}: <100`)}`);
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: key, exact: true })).toHaveCount(0);
  // Dalla barra della query, scrivendo.
  const bar = page.getByRole("combobox", { name: "QUERY" });
  await bar.fill(`${fkey}: 250`);
  await bar.press("Escape");
  await bar.press("Enter");
  await expect(page.getByRole("link", { name: key, exact: true })).toBeVisible();
});

test("campo calcolato: la classe si ricava dalla tabella, si forza con il motivo e torna al calcolo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const sfx = Date.now().toString(36) + Math.floor(Math.random() * 1e3).toString(36);
  const opts = (...n: string[]) => n.map((name) => ({ name }));
  const tipo = await call<{ options: { id: string; name: string }[] }>(admin, "POST", "/api/v1/fields", {
    key: `tipo_${sfx}`,
    name: `Tipo intervento ${sfx}`,
    data_type: "enum",
    options: opts("Nuovo", "Correttivo"),
  });
  const crit = await call<{ options: { id: string; name: string }[] }>(admin, "POST", "/api/v1/fields", {
    key: `crit_${sfx}`,
    name: `Criticità app ${sfx}`,
    data_type: "enum",
    options: opts("Alta", "Bassa"),
  });
  const id = (f: { options: { id: string; name: string }[] }, n: string) => f.options.find((o) => o.name === n)!.id;
  const classe = `classe_${sfx}`;
  await call(admin, "POST", "/api/v1/fields", {
    key: classe,
    name: `Classe sicurezza ${sfx}`,
    data_type: "computed",
    settings: {
      formula: {
        kind: "matrix",
        rows: `tipo_${sfx}`,
        cols: `crit_${sfx}`,
        options: ["Classe 1", "Classe 2"],
        cells: { [id(tipo, "Nuovo")]: { [id(crit, "Alta")]: "Classe 1", [id(crit, "Bassa")]: "Classe 2" } },
      },
    },
  });
  for (const k of [`tipo_${sfx}`, `crit_${sfx}`, classe])
    await call(admin, "PUT", `/api/v1/fields/${k}/types/business_request`, { section: "Classificazione" });
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(req, uniq("Nuovo portale interno"), {
    fields: { [`tipo_${sfx}`]: id(tipo, "Nuovo"), [`crit_${sfx}`]: id(crit, "Alta") },
  });
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/e/${key}`);
  const cell = page.getByTestId(`calcolato-${classe}`);
  await expect(cell).toContainText("Classe 1");
  await expect(cell).toContainText(`Calcolato da Tipo intervento ${sfx} × Criticità app ${sfx}`);
  // Forza il valore: serve il motivo.
  await cell.getByRole("button", { name: /^Forza il valore/ }).click();
  const form = page.locator("form").filter({ has: page.getByLabel("Motivo") });
  await scegli(form.getByLabel("Valore forzato"), "Classe 2");
  await expect(form.getByRole("button", { name: "Forza il valore" })).toBeDisabled();
  await form.getByLabel("Motivo").fill("Deciso dal comitato di sicurezza");
  await form.getByRole("button", { name: "Forza il valore" }).click();
  await expect(page.getByTestId(`forzato-${classe}`)).toContainText("Deciso dal comitato di sicurezza");
  await expect(cell).toContainText("Classe 2");
  // Torna al calcolo.
  await cell.getByRole("button", { name: /^Torna al calcolo/ }).click();
  await expect(page.getByTestId(`forzato-${classe}`)).toHaveCount(0);
  await expect(cell).toContainText("Classe 1");

  // Nella configurazione la tabella è una griglia che scorre dentro il suo riquadro, anche a 375 px.
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(`/configurazione/campi?campo=${classe}`);
  const grid = page.getByTestId("formula-griglia");
  await expect(grid).toBeVisible();
  await expect(grid.getByLabel(`Risultato per Nuovo e Alta`)).toBeVisible();
  await expectNoHorizontalScroll(page);
  await admin.dispose();
});

test("criticità: l'azienda sceglie i nomi e la scheda dell'applicazione li mostra", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ id: string; key: string }>(admin, "POST", "/api/v1/architecture/applications", {
    name: uniq("Anagrafica clienti"),
    criticality: "critical",
  });
  await login(page, "admin");
  await page.goto("/configurazione/applicazioni");
  await page.getByLabel("Nome dell'azienda per Critica").fill("Livello 1");
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByText("Nomi salvati.")).toBeVisible();
  try {
    await page.goto(`/e/${app.key || app.id}`);
    await expect(page.getByText("Livello 1").first()).toBeVisible();
  } finally {
    await call(admin, "PUT", "/api/v1/architecture/criticality-labels", { items: [{ value: "critical", label: "" }] });
    await admin.dispose();
  }
});
