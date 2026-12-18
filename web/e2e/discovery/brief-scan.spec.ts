import { strToU8, zipSync } from "fflate";
import { test, expect } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";

test("PDF misto, consenso separato, correzione e pulizia", async ({ page }) => {
  const me = await login(page, "admin");
  const path = "/api/v1/ai/ocr/" + me.active_tenant!.tenant_id;
  const job = "e".repeat(32);
  const calls: string[] = [];
  let generation = false;
  await page.route("**/api/v1/ai/status", (r) =>
    r.fulfill({ json: { ocr: true, enabled: true, features: { bozze: true, impatti: true } } }),
  );
  await page.route("**/api/v1/ai/brief", (r) => {
    generation = true;
    return r.abort();
  });
  await page.route("**/api/v1/ai/ocr/**", (r) => {
    const method = r.request().method();
    calls.push(method);
    expect(new URL(r.request().url()).pathname).toBe(method === "POST" ? path : path + "/" + job);
    if (method === "POST") return r.fulfill({ status: 202, json: { id: job } });
    if (method === "DELETE") return r.fulfill({ status: 204 });
    if (calls.length === 2) return r.fulfill({ json: { state: "reading", done: 1, total: 2 } });
    return r.fulfill({
      json: {
        state: "ready",
        pages: [
          { text: "Rinnovi", ocr: false, check: false, tables: 0 },
          { text: "Premio 15%", ocr: true, check: true, tables: 1 },
        ],
      },
    });
  });
  await page.goto("/progetti/nuovo");
  const box = page.getByTestId("brief");
  const btn = (name: string) => box.getByRole("button", { name, exact: true });
  await btn("Apri").click();
  const pick = () =>
    box.locator('input[accept*="pdf"]').setInputFiles({
      name: "Rinnovo.pdf",
      mimeType: "application/pdf",
      buffer: Buffer.from("%PDF-1.6"),
    });
  await pick();
  await btn("Annulla").click();
  expect(calls).toEqual([]);
  await pick();
  await btn("Leggi il documento").click();
  await expect(box.getByText(/1 di 2 pagine completate/)).toBeVisible();
  const text = box.getByLabel("Testo della pagina");
  await expect(text).toHaveValue("Premio 15%");
  expect(calls).toEqual(["POST", "GET", "GET", "DELETE"]);
  await text.fill("Il premio dovrà essere ridotto del 12,5% per le nuove coperture.");
  await expectNoHorizontalScroll(page);
  await btn("Prepara gli estratti").click();
  await expect(box.getByText(/2 estratti su 2/)).toBeVisible();
  await expect(btn("Invia estratti all’AI e genera")).toBeDisabled();
  await expect(box.getByTestId("project-import")).toContainText("12,5%");
  expect(generation).toBe(false);
});

test("Word resta nel browser e solo la figura selezionata passa al lettore", async ({ page }) => {
  await login(page, "admin");
  const uploads: Buffer[] = [];
  await page.route("**/api/v1/ai/status", (r) => r.fulfill({ json: { ocr: true, enabled: false } }));
  await page.route("**/api/v1/ai/ocr/**", (r) => {
    if (r.request().method() === "POST") {
      uploads.push(r.request().postDataBuffer()!);
      return r.fulfill({ status: 202, json: { id: "f".repeat(32) } });
    }
    if (r.request().method() === "DELETE") return r.fulfill({ status: 204 });
    return r.fulfill({ json: { state: "ready", pages: [{ text: "Riduzione 15%", ocr: true, tables: 1 }] } });
  });
  const image = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIW2P4//8/AwAI/AL+KDvXAAAAAElFTkSuQmCC",
    "base64",
  );
  const buffer = Buffer.from(
    zipSync({
      "word/document.xml": strToU8(
        '<w:document xmlns:w="urn:test"><w:body><w:p><w:r><w:t>Documento privato per rinnovi</w:t></w:r></w:p></w:body></w:document>',
      ),
      "word/media/logo.png": Buffer.concat([image, Buffer.from("ignored")]),
      "word/media/canale.png": image,
      "word/media/old.emf": Buffer.from("unreadable"),
    }),
  );
  await page.goto("/progetti/nuovo");
  const box = page.getByTestId("brief");
  const btn = (name: string) => box.getByRole("button", { name, exact: true });
  await btn("Apri").click();
  await box.getByLabel("Scegli anche le immagini da leggere nei file Word").check();
  await box
    .locator('input[accept*="docx"]')
    .setInputFiles({ name: "Rinnovo.docx", mimeType: "application/octet-stream", buffer });
  await box.getByLabel("canale.png").check();
  expect(uploads).toHaveLength(0);
  await btn("Leggi immagini selezionate · 1").click();
  await expect(box.getByLabel("Testo da aggiungere al documento per gli estratti")).toHaveValue("Riduzione 15%");
  await btn("Prepara gli estratti").click();
  await expect(box.getByText(/2 estratti su 2/)).toBeVisible();
  expect(uploads).toEqual([image]);
});
