// Scheda «Documenti» del progetto (simulazione «Voltaria»): stato vuoto, «Scrivi la scheda di
// progetto» dal modello (già collegata, compilata con ciò che il progetto sa), «Collega una pagina
// esistente», il riquadro «Questo documento riguarda…». Screenshot a 1400 e 375 px da guardare a occhio.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

async function photo(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1400, 1000, "1400"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1400, height: 1000 });
}

async function newSpace(req: Parameters<typeof call>[0]) {
  const key = "P" + Math.random().toString(36).slice(2, 6).toUpperCase();
  const name = uniq("Documentazione progetti");
  await call(req, "POST", "/api/v1/kb/spaces", { key, name });
  return { key, name };
}

test("scheda Documenti: senza documenti bastano i pulsanti, scheda di progetto dal modello, la pagina compare nell'elenco", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const spazio = await newSpace(req);
  const titolo = uniq("Portale fornitori");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: titolo,
    template: "agile",
    no_phases: true,
  });
  await call(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "milestone",
    title: "Collaudo finale",
    date: "2031-06-30",
  });
  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=documents`);
  const tab = page.getByTestId("progetto-documenti");
  await expect(page.getByRole("tab", { name: "Documenti" })).toBeVisible();
  await expect(tab.getByRole("button", { name: "Scrivi la scheda di progetto" })).toBeVisible();
  await expect(tab.getByText("Nessun documento collegato")).toHaveCount(0);
  await expect(tab.getByRole("button", { name: "Collega una pagina esistente" })).toBeVisible();
  await photo(page, "documenti-vuoto");

  await tab.getByRole("button", { name: "Scrivi la scheda di progetto" }).click();
  const form = tab.getByRole("form", { name: "Scrivi la scheda di progetto" });
  if (await form.isVisible().catch(() => false)) {
    await photo(page, "documenti-scelta-spazio");
    await scegli(form.getByRole("combobox", { name: "Spazio di documentazione" }), spazio.name);
    await form.getByRole("button", { name: "Crea la scheda" }).click();
  }
  await expect(page).toHaveURL(/\/documents\//);
  const key = page.url().split("/documents/")[1].split("?")[0];
  const doc = await call<{ page: { title: string; body: string; template_key: string }; links: { key: string }[] }>(
    req,
    "GET",
    `/api/v1/kb/pages/${key}`,
  );
  expect(doc.page.title).toBe(`${p.key} · ${titolo}: scheda di progetto`);
  expect(doc.page.template_key).toBe("project_sheet");
  for (const s of [
    "Obiettivo e benefici attesi",
    "Perimetro",
    "Persone e ruoli",
    "Piano e milestone",
    "Budget",
    "Rischi e dipendenze",
    "Decisioni",
    "Stato",
  ])
    expect(doc.page.body).toContain(`## ${s}`);
  expect(doc.page.body).toContain("| Collaudo finale | 30/06/2031 |");
  expect(doc.links.map((l) => l.key)).toContain(p.key);

  // Il documento riguarda un progetto, non è l'evidenza di un controllo.
  await expect(
    page.getByTestId("evidence-panel").getByRole("heading", { name: "Questo documento riguarda…" }),
  ).toBeVisible();
  await photo(page, "documento-scheda");

  await page.goto(`/e/${p.key}?tab=documents`);
  const elenco = page.getByTestId("progetto-documenti-elenco");
  await expect(elenco.getByRole("link", { name: new RegExp(`${titolo}: scheda di progetto`) })).toBeVisible();
  await expect(elenco).toContainText(/aggiornata (il |l')/);
  await expect(page.getByText("Nessun documento collegato")).toHaveCount(0);
  await photo(page, "documenti-elenco");
  await req.dispose();
});

test("collega una pagina esistente dalla scheda Documenti", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const spazio = await newSpace(req);
  const pagina = uniq("Verbale di avvio");
  await call(req, "POST", `/api/v1/kb/spaces/${spazio.key}/pages`, { title: pagina, body: "Si parte." });
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Migrazione posta"),
    template: "agile",
    no_phases: true,
  });
  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=documents`);
  const tab = page.getByTestId("progetto-documenti");
  await tab.getByRole("button", { name: "Collega una pagina esistente" }).click();
  await photo(page, "documenti-collega");
  await scegli(tab.getByRole("combobox", { name: "Pagina da collegare" }), pagina, { cerca: pagina });
  await expect(
    tab.getByTestId("progetto-documenti-elenco").getByRole("link", { name: new RegExp(pagina) }),
  ).toBeVisible();
  // La stessa pagina non si ripete tra i «Documenti collegati» e ha il suo posto nel documento.
  const docs = await call<{ items: { title: string }[] }>(req, "GET", `/api/v1/kb/elements/${p.key}/documents`);
  expect(docs.items.map((d) => d.title)).toEqual([pagina]);
  await req.dispose();
});
