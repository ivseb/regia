import { test, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { call, login, expectNoHorizontalScroll } from "../fixtures";

test("bozza privata ripresa da un altro browser, pubblicazione e ricerca per contenuto", async ({
  page,
  browser,
  baseURL,
}) => {
  await login(page, "admin");
  const token = "testoverbale" + Date.now();
  const title = "Verbale " + Date.now();
  const draft = await call(page.request, "POST", "/api/v1/kb/drafts", { space: "DOC", title });
  await page.goto("/documents/drafts/" + draft.id);
  const editor = page.getByRole("group", { name: "Editor a blocchi" });
  await editor.getByRole("textbox", { name: "Paragrafo" }).first().fill(token);
  const bar = editor.getByRole("toolbar", { name: "Scrittura e inserimento" });
  await bar.getByRole("button", { name: "Titolo 2" }).click();
  await expect(editor.getByRole("textbox", { name: "Titolo 2" })).toHaveText(token);
  await bar.getByRole("button", { name: "Annulla modifica" }).click();
  await expect(editor.getByRole("textbox", { name: "Paragrafo" }).first()).toHaveText(token);
  await bar.getByRole("button", { name: "Ripeti modifica" }).click();
  await expect
    .poll(async () => (await call(page.request, "GET", "/api/v1/kb/drafts/" + draft.id)).body)
    .toContain("## " + token);
  expect((await call(page.request, "GET", "/api/v1/elements?q=" + token)).items).toHaveLength(0);
  const second = await browser.newPage({ baseURL });
  try {
    await login(second, "admin");
    await second.goto("/documents");
    await second.getByText(title, { exact: true }).locator("../..").getByRole("link", { name: "Riprendi" }).click();
    await expect(second.getByRole("textbox", { name: "Titolo 2" })).toHaveText(token);
    await second.getByRole("button", { name: "Condividi nello spazio" }).click();
    await expect(second).toHaveURL(/\/documents\/DOC-\d+$/);
    const key = second.url().split("/").pop()!;
    await second.getByRole("button", { name: /Cerca in tutta Regia/ }).click();
    await second.getByRole("combobox", { name: "Cerca elementi, pagine e azioni" }).fill(key);
    await expect(second.getByRole("option", { name: new RegExp(title) })).toBeVisible();
    await second.getByRole("button", { name: /Apri risultati e filtri/ }).click();
    await expect(second.getByRole("link", { name: title })).toBeVisible();
    await second.goto("/documents");
    await second.getByRole("searchbox", { name: "Cerca nei documenti" }).fill(token);
    await second.getByRole("searchbox", { name: "Cerca nei documenti" }).press("Enter");
    await expect(second.getByRole("article").filter({ hasText: title })).toContainText("Condivisa v1");
    await second.setViewportSize({ width: 375, height: 815 });
    await expectNoHorizontalScroll(second);
    await second.getByRole("link", { name: title }).click();
    await expect(second).toHaveURL(new RegExp("/documents/" + key + "$"));
  } finally {
    await second.close();
  }
});

test("pagina con tabella e accenti esportata in PDF e DOCX", async ({ page }) => {
  await login(page, "admin");
  const { page: doc } = await call(page.request, "POST", "/api/v1/kb/spaces/DOC/pages", {
    title: "Verifica esportazione " + Date.now(),
    body: "## Sintesi\n\nQualità e **conformità**. [Cicli](/test/cycles)\n\n| Prova | Stato |\n| --- | --- |\n| Login | Superata |\n\n- [x] Fatto",
  });
  await page.goto("/documents/" + doc.key);
  await expect(page.locator(".kb-page").getByRole("link", { name: "Cicli", exact: true })).toHaveAttribute(
    "href",
    "/test/cycles",
  );
  for (const format of ["PDF", "DOCX"]) {
    await page.getByRole("button", { name: "Esporta", exact: true }).click();
    await page.getByRole("menuitem", { name: "Scarica " + format }).click();
    const dialog = page.getByRole("dialog", { name: "Scarica " + format });
    await expect(dialog).toContainText("Condivisa v1");
    const file = page.waitForEvent("download", { timeout: 20000 });
    await dialog.getByRole("button", { name: "Scarica " + format }).click();
    const download = await file;
    expect(download.suggestedFilename()).toContain(doc.key);
    const bytes = await readFile(await download.path());
    expect(bytes.subarray(0, 2).toString()).toBe(format === "PDF" ? "%P" : "PK");
    expect(bytes.byteLength).toBeGreaterThan(3000);
    await expect(dialog).toHaveCount(0);
  }
});

test("inserisce nel testo le versioni del change e distingue l’anteprima dalla certificazione", async ({ page }) => {
  await login(page, "admin");
  const { page: doc } = await call(page.request, "POST", "/api/v1/kb/spaces/DOC/pages", {
    title: "Nota di rilascio " + Date.now(),
    body: "## Comunicazione\n\nImpatto sul portale.",
  });
  const url = "/documents/" + doc.key;
  await page.goto(url + "?vista=modifica");
  await page.getByRole("button", { name: /Inserisci nota di rilascio/ }).click();
  const board = await call<{ groups: { change: string; components: unknown[] }[] }>(
    page.request,
    "GET",
    "/api/v1/devsecops/release-board",
  );
  const change = board.groups.find((g) => g.change && g.components.length)?.change;
  expect(change).toBeTruthy();
  await page.getByLabel("Codice del change").fill(change!);
  await page.getByRole("button", { name: "Verifica change" }).click();
  await page.getByRole("button", { name: "Inserisci dati del rilascio" }).click();
  await page.getByRole("button", { name: "Salva la versione" }).click();
  await expect(page).toHaveURL(new RegExp(url + "$"));
  const body = page.locator(".kb-page");
  await expect(body.getByRole("link", { name: "Anteprima del rilascio" })).toHaveAttribute(
    "href",
    new URL("/change/" + encodeURIComponent(change!) + "/certification", page.url()).href,
  );
  await expect(body.getByRole("table").first()).toContainText("Dichiarata");
  await expect(body).toContainText("Impatto sul portale");
});
