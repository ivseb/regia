// Piano documentale: la configurazione si apre e si salva, il progetto riceve il documento richiesto
// dai suoi dati, lo scrive l'autore e lo segna completo (senza approvatore), il fascicolo si apre e il modello di
// piano si aggiunge. Screenshot a 1440 e 375 px da guardare a occhio.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

async function photo(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1440, 1000, "1440"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    if (!process.env.CI || process.env.E2E_PHOTOS)
      await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
}

test("piano documentale: configurazione, documento nato dai dati, completamento, fascicolo, modelli di piano", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Percorso lungo, con le schermate a due larghezze: su una macchina lenta il minuto di partenza non basta.
  test.setTimeout(150_000);
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const sfx = Math.random().toString(36).slice(2, 7);
  const campo = `taglia_${sfx}`;
  const key = "Q" + sfx.toUpperCase();
  await call(req, "POST", "/api/v1/kb/spaces", { key, name: uniq("Documenti di progetto") });
  await call(req, "POST", "/api/v1/fields", {
    key: campo,
    name: "Taglia",
    data_type: "enum",
    options: [{ name: "Piccola" }, { name: "Grande" }],
  });
  await call(req, "PUT", `/api/v1/fields/${campo}/types/project`, {});
  const current = await call<{ rows: Record<string, unknown>[] }>(req, "GET", "/api/v1/projects/document-plan");
  const riga = {
    key: `piano_${sfx}`,
    name: `Piano di collaudo ${sfx}`,
    condition: `${campo}: Grande`,
    phase: "",
    author_role: "business_owner",
    template: "",
    source: "Procedura di prova",
  };
  await call(req, "PUT", "/api/v1/projects/document-plan", {
    rows: [...current.rows, riga],
    settings: { space_key: key, gate_mode: "warn" },
  });

  await login(page, "admin");
  await page.goto("/settings/document-plan");
  const cfg = page.getByTestId("docplan-config");
  await expect(page.getByRole("heading", { name: "Piano documentale", level: 1 })).toBeVisible();
  // una riga per documento in tabella; si apre per cambiarlo, e «Serve quando» si sceglie da tendine.
  const ui_row = cfg.getByTestId("docplan-row").filter({ hasText: `Piano di collaudo ${sfx}` });
  await expect(ui_row).toHaveCount(1);
  await expect(ui_row).toContainText("Taglia");
  const groups = cfg.getByRole("group", { name: "Quando serve il documento" });
  await groups.getByRole("button", { name: /^Archiviati/ }).click();
  await expect(ui_row).toHaveCount(0);
  await groups.getByRole("button", { name: /^Condizionali/ }).click();
  await expect(ui_row).toHaveCount(1);
  await groups.getByRole("button", { name: /^Tutti/ }).click();
  await photo(page, "piano-config");
  await ui_row.getByRole("button", { name: /^Modifica/ }).click();
  const editor = cfg.getByTestId("docplan-editor");
  await expect(editor.getByLabel("Nome del documento")).toHaveValue(`Piano di collaudo ${sfx}`);
  await expect(editor.getByTestId("docplan-condition")).toBeVisible();
  // cambiare qualcosa mostra «Cosa cambia se salvi»; si salva e compare la versione.
  await editor.getByLabel("Fase entro cui serve").fill("Collaudo");
  await expect(page.getByTestId("docplan-change")).toContainText(`Piano di collaudo ${sfx}`);
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: /Salvato: il piano è alla versione/ })).toBeVisible();
  await page.getByTestId("docplan-history").getByText("Versioni precedenti").click();
  await expect(page.getByTestId("docplan-history").getByText("in vigore")).toBeVisible();
  await photo(page, "piano-config-versioni");

  const p = await call<{ key: string; id: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Portale ordini"),
    template: "agile",
    no_phases: true,
  });
  // L'autore è un'altra persona: chi pianifica può sollecitarlo.
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/business_owner`, {
    reason: "prova",
    member_id: await memberId(req, "Luca Neri"),
  });
  const el = await call<{ element: { id: string; version: number } }>(req, "GET", `/api/v1/elements/${p.key}`);
  await call(req, "PATCH", `/api/v1/elements/${el.element.id}`, {
    version: el.element.version,
    fields: { [campo]: "Grande" },
  });

  await page.goto(`/e/${p.key}?tab=documents`);
  const piano = page.getByTestId("piano-documentale");
  await expect(piano.getByTestId("piano-documento")).toHaveCount(1);
  await expect(piano.getByText(`Piano di collaudo ${sfx}`)).toBeVisible();
  await expect(piano.getByText("senza approvatore")).toBeVisible();
  await photo(page, "piano-scheda");
  // il titolo si legge come un collegamento; «Stampa» c'è solo quando il documento ha un testo; «Sollecita» avvisa l'autore.
  await expect(piano.getByRole("link", { name: `Piano di collaudo ${sfx}` })).toHaveClass(/underline/);
  await expect(piano.getByRole("link", { name: "Stampa" })).toHaveCount(0);
  await piano.getByRole("button", { name: /^Sollecita/ }).click();
  await expect(piano.getByRole("status").filter({ hasText: "Avviso mandato a Luca Neri" })).toBeVisible();
  await expect(piano.getByRole("button", { name: /^Sollecita/ })).toBeDisabled();

  // L'autore scrive una versione e il pulsante «Segna completo» compare.
  const view = await call<{ items: { id: string; page_key: string }[] }>(
    req,
    "GET",
    `/api/v1/projects/${p.key}/document-plan`,
  );
  const doc = await call<{ page: { version: number } }>(req, "GET", `/api/v1/kb/pages/${view.items[0].page_key}`);
  await call(req, "PUT", `/api/v1/kb/pages/${view.items[0].page_key}`, {
    base_version: doc.page.version,
    body: "## Prove\nElenco delle prove di collaudo.",
    note: "Prima stesura",
  });
  await page.reload();
  await expect(piano.getByRole("link", { name: "Stampa" })).toBeVisible();
  const apps = await call(req, "GET", "/api/v1/architecture/applications");
  const cycle = await call(req, "POST", "/api/v1/testing/cycles", {
    name: uniq("Prova documentata"),
    application: apps.items[0].id,
    version: "1.2.3",
    kind: "acceptance",
    project: p.key,
  });
  // Dal documento si torna al progetto dalle briciole.
  await piano.getByRole("link", { name: `Piano di collaudo ${sfx}` }).click();
  await page.getByRole("button", { name: /Test e rilasci/ }).click();
  await expect(page.getByRole("link", { name: cycle.name })).toHaveAttribute("href", "/test/cycles/" + cycle.id);
  await page.goto("/documents/" + view.items[0].page_key + "?view=edit");
  await page.getByRole("button", { name: /Inserisci esiti di test/ }).click();
  await page.getByRole("button", { name: "Inserisci riepilogo" }).click();
  await expect(page.getByRole("group", { name: "Editor a blocchi" })).toContainText(cycle.name);
  await page.getByRole("button", { name: "Salva la versione" }).click();
  await expect(page.getByRole("link", { name: "Apri il ciclo e le prove" })).toBeVisible();
  await page.getByTestId("briciola-progetto").click();
  await expect(page).toHaveURL(new RegExp(`/e/${p.key}\\?tab=documents`));
  await piano.getByRole("button", { name: "Segna completo" }).click();
  await expect(piano.getByText("Completo", { exact: true })).toBeVisible();
  await expect(piano.getByText("Tutti i documenti richiesti sono pronti.")).toBeVisible();

  await piano.getByRole("link", { name: "Fascicolo del progetto" }).click();
  await expect(page.getByTestId("fascicolo")).toContainText(`Piano di collaudo ${sfx}`);
  await expect(page.getByTestId("fascicolo-documento")).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Stampa o PDF" })).toBeVisible();
  await photo(page, "piano-fascicolo");
  for (const ext of ["PDF", "DOCX"]) {
    const name = "Scarica " + ext;
    await page.getByRole("button", { name }).click();
    const dialog = page.getByRole("dialog", { name });
    const done = page.waitForEvent("download", { timeout: 20_000 });
    await dialog.getByRole("button", { name }).click();
    const file = await done;
    expect(await file.failure()).toBeNull();
    expect(file.suggestedFilename()).toMatch(new RegExp(ext + "$", "i"));
    await expect(dialog).toHaveCount(0);
  }
  // Stampa o PDF: in modalità stampa si vede solo il fascicolo, senza l'interfaccia attorno.
  await page.evaluate(() => {
    window.print = () => undefined;
  });
  await page.getByRole("button", { name: "Stampa o PDF" }).click();
  await expect(page.locator("#print-root")).toContainText(`Piano di collaudo ${sfx}`);
  await page.emulateMedia({ media: "print" });
  await expect(page.getByRole("button", { name: "Stampa o PDF" })).toBeHidden();
  if (!process.env.CI || process.env.E2E_PHOTOS)
    await page.screenshot({ path: test.info().outputPath("piano-stampa.png"), fullPage: true });
  await page.emulateMedia({ media: "screen" });

  // Modelli di piano: se ne aggiunge uno con il cancello.
  await page.goto("/settings/plan-templates");
  const mod = page.getByTestId("docplan-templates-list");
  await mod.getByRole("button", { name: "Aggiungi un modello" }).click();
  const form = mod.getByRole("form", { name: "Modello di piano" });
  await form.getByLabel("Nome", { exact: true }).fill(`Ciclo ${sfx}`);
  await form.getByLabel("Chiave").fill(`ciclo_${sfx}`);
  await form.getByLabel("Nome della fase 1").fill("Analisi");
  await form.getByRole("checkbox", { name: "Cancello" }).check();
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(mod.getByText(`Ciclo ${sfx}`)).toBeVisible();
  await photo(page, "piano-modelli");
});
