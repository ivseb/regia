import { test, expect } from "@playwright/test";
import { call, login, uniq, expectNoHorizontalScroll } from "../fixtures";
import type { ImportReport } from "../../src/knowledgeApi";

test("grafico e schizzo restano modificabili dopo il salvataggio e il passaggio da ZIP", async ({ page }) => {
  await login(page, "admin");
  const space = "/api/v1/kb/spaces/DOC";
  const { page: doc } = await call(page.request, "POST", space + "/pages", {
    title: uniq("Riscontro Agenzie"),
    body: "Controllo dei flussi.",
  });
  const edit = "/documents/" + doc.key + "?vista=modifica";
  const btn = (name: string) => page.getByRole("button", { name, exact: true });
  const dialog = page.getByRole("dialog", { name: "Grafico o disegno" });
  const insert = btn("Inserisci nel documento");
  const save = async () => {
    const saved = page.waitForResponse(
      (r) =>
        (r.request().method() === "PUT" && r.url().endsWith("/kb/pages/" + doc.key)) ||
        (r.request().method() === "POST" && /\/kb\/drafts\/[^/]+\/publish$/.test(r.url())),
    );
    await btn("Salva la versione").click();
    expect((await saved).ok()).toBe(true);
    await expect(page).toHaveURL(new RegExp("/documents/" + doc.key + "$"));
  };
  await page.goto(edit);
  await btn("Grafico o disegno").click();
  await dialog.getByLabel("Titolo della figura").fill("Premi per filiale");
  await dialog.getByLabel("Etichetta 1").fill("Milano");
  await dialog.getByLabel("Valore 1", { exact: true }).fill("22,5");
  await dialog.getByLabel("Etichetta 2").fill("Firenze");
  await dialog.getByLabel("Valore 2", { exact: true }).fill("xx");
  await expect(insert).toBeDisabled();
  await dialog.getByLabel("Valore 2", { exact: true }).fill("-15");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await insert.click();
  await expect(dialog).toHaveCount(0);
  await page.setViewportSize({ width: 1440, height: 940 });
  await save();
  const img = page.getByRole("img", { name: "Premi per filiale", exact: true }).first();
  await expect(img).toBeVisible();
  const initial = await img.getAttribute("src");
  expect(initial).toContain("#regia-figure");
  await page.goto(edit);
  await btn("Modifica figura").click();
  await expect(dialog.getByLabel("Valore 1", { exact: true })).toHaveValue("22,5");
  await btn("Linea").click();
  await dialog.getByLabel("Valore 1", { exact: true }).fill("24");
  // Fai arrivare l'autosalvataggio mentre si disegna il secondo blocco.
  // La prima bozza remota e l'evento di aggiornamento non devono chiudere il dialogo.
  let resume!: () => void;
  const drawing = new Promise<void>((resolve) => {
    resume = resolve;
  });
  await page.route("**/api/v1/kb/drafts", async (route) => {
    if (route.request().method() === "POST") await drawing;
    await route.continue();
  });
  const synced = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/kb/drafts"));
  await btn("Aggiorna figura").click();
  await expect(dialog).toHaveCount(0);
  await btn("Grafico o disegno").click();
  await btn("Disegno").click();
  await dialog.getByLabel("Titolo della figura").fill("Passaggi fra uffici");
  await btn("Freccia").click();
  const canvas = dialog.locator("canvas");
  await canvas.scrollIntoViewIfNeeded();
  const box = (await canvas.boundingBox())!;
  const stroke = async () => {
    await page.mouse.move(box.x + 70, box.y + 110);
    await page.mouse.down();
    await page.mouse.move(box.x + 360, box.y + 170, { steps: 12 });
    await page.mouse.up();
  };
  await stroke();
  await expect(insert).toBeEnabled();
  resume();
  expect((await synced).ok()).toBe(true);
  const updated = page.waitForResponse(
    (r) => r.request().method() === "GET" && r.url().endsWith("/kb/pages/" + doc.key),
  );
  await call(page.request, "POST", space + "/pages", { title: uniq("Altra verifica"), body: "Controllo parallelo." });
  await updated;
  await btn("Annulla tratto").click();
  await expect(insert).toBeDisabled();
  await stroke();
  await insert.click();
  await expect(dialog).toHaveCount(0);
  await save();
  await expect(img).toBeVisible();
  expect(await img.getAttribute("src")).not.toBe(initial);
  await expect(page.getByRole("img", { name: "Passaggi fra uffici" }).first()).toBeVisible();
  const zip = await page.request.get(space + "/export?pagina=" + doc.key);
  expect(zip.ok()).toBe(true);
  const result = await page.request.post(space + "/import", {
    multipart: {
      file: { name: "figure.zip", mimeType: "application/zip", buffer: await zip.body() },
    },
  });
  expect(result.ok()).toBe(true);
  const report: ImportReport = await result.json();
  expect(report.attachments).toBe(2);
  await page.goto("/documents/" + report.items[0].key + "?vista=modifica");
  await expect(btn("Modifica figura")).toHaveCount(2);
  await btn("Modifica figura").first().click();
  await expect(dialog.getByLabel("Valore 1", { exact: true })).toHaveValue("24");
  await expect(btn("Linea")).toHaveAttribute("aria-pressed", "true");
  await dialog.getByRole("button", { name: "Annulla", exact: true }).click();
  await btn("Modifica figura").last().click();
  await expect(btn("Annulla tratto")).toBeEnabled();
});
