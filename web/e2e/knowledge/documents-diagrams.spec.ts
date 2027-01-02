import { test, expect } from "@playwright/test";
import { call, login, uniq, expectNoHorizontalScroll } from "../fixtures";
import { readFile } from "node:fs/promises";

test("pagina con diagramma, aggiornamento della vista e copia esportabile", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Percorso pagamento");
  const layout = {
    nodes: [
      { id: "p-00000000-0000-4000-8000-000000000001", shape: "application", title: "Portale", x: 0, y: 0 },
      { id: "p-00000000-0000-4000-8000-000000000002", shape: "application", title: "Incassi", x: 310, y: 0 },
    ],
    proposals: [
      {
        source: "p-00000000-0000-4000-8000-000000000001",
        target: "p-00000000-0000-4000-8000-000000000002",
        label: "Paga premio",
      },
    ],
    notes: [],
  };
  const base = "/api/v1/architecture/diagrams";
  const d = await call(page.request, "POST", base, { name, layout, kind: "free" });
  const { page: doc } = await call(page.request, "POST", "/api/v1/kb/spaces/DOC/pages", {
    title: uniq("Flussi di incasso"),
    body: "## Pagamento del premio\n\nIl portale invia la richiesta al servizio di incasso.",
  });
  const route = "/documents/" + doc.key;
  const btn = (name: string) => page.getByRole("button", { name, exact: true });
  await page.goto(route + "?view=edit");
  await btn("Diagramma").click();
  const dialog = page.getByRole("dialog", { name: "Inserisci un diagramma di architettura" });
  await dialog.getByRole("searchbox").fill(name);
  await dialog.getByRole("button", { name: name + " · v1" }).click();
  await expect(dialog.getByRole("img")).toBeVisible();
  await dialog.getByRole("radio", { name: /Vista aggiornata/ }).check();
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 940 });
  await btn("Inserisci nel documento").click();
  await expect(dialog).toHaveCount(0);
  await btn("Salva la versione").click();
  const inline = page.getByTestId("diagram-inline");
  await expect(inline.getByRole("link", { name: "Apri in Architettura" })).toHaveAttribute(
    "href",
    "/architecture/diagrams/" + d.id,
  );
  await expect(inline).toContainText("Vista aggiornata · v1");
  const version = await call(page.request, "GET", "/api/v1/kb/pages/" + doc.key);
  expect(version.page.body).toContain("#regia-" + d.id + "-v1-live");
  await call(page.request, "PUT", base + "/" + d.id, {
    version: 1,
    layout: { ...layout, nodes: [layout.nodes[0]], proposals: [] },
  });
  await page.reload();
  await expect(inline).toContainText("Vista aggiornata · v2");
  await expect(inline.getByRole("img")).toHaveAttribute("src", /^blob:/);
  for (const ext of ["PDF", "DOCX"]) {
    await btn("Esporta").click();
    await page.getByRole("menuitem", { name: "Scarica " + ext }).click();
    const modal = page.getByRole("dialog", { name: "Scarica " + ext });
    const result = page.waitForEvent("download");
    await modal.getByRole("button", { name: "Scarica " + ext }).click();
    const file = await readFile(await (await result).path());
    expect(file.includes(Buffer.from(ext === "DOCX" ? "word/media/" : "/Subtype /Image"))).toBe(true);
    await expect(modal).toHaveCount(0);
  }
  await page.goto(route + "?view=edit");
  await btn("Aggiorna o cambia diagramma").click();
  await dialog.getByRole("radio", { name: /Copia salvata/ }).check();
  await btn("Aggiorna la copia").click();
  await expect(dialog).toHaveCount(0);
  await btn("Salva la versione").click();
  await expect(inline).toContainText("Copia salvata · v2");
  await expect(inline.getByRole("img")).toHaveAttribute("src", /^\/api\/v1\/attachments/);
  await page.goto(route + "?view=edit");
  await btn("Aggiorna o cambia diagramma").click();
  await dialog.getByRole("radio", { name: /Vista aggiornata/ }).check();
  await btn("Aggiorna la copia").click();
  await expect(dialog).toHaveCount(0);
  await btn("Salva la versione").click();
  await expect(inline).toContainText("Vista aggiornata · v2");
  await call(page.request, "DELETE", base + "/" + d.id);
  await page.reload();
  await expect(inline).toContainText("Vista non disponibile. Copia salvata · v2");
  await expect(inline.getByRole("img")).toBeVisible();
});

test("un collega che cambia qualcosa non spegne il pulsante del diagramma e non sposta il cursore", async ({
  page,
}) => {
  await login(page, "admin");
  const name = uniq("Percorso rimborsi");
  const layout = {
    nodes: [{ id: "p-00000000-0000-4000-8000-000000000001", shape: "application", title: "Portale", x: 0, y: 0 }],
    proposals: [],
    notes: [],
  };
  const d = await call(page.request, "POST", "/api/v1/architecture/diagrams", { name, layout, kind: "free" });
  const { page: doc } = await call(page.request, "POST", "/api/v1/kb/spaces/DOC/pages", {
    title: uniq("Rimborsi"),
    body: "## Rimborsi",
  });
  await page.goto("/documents/" + doc.key + "?view=edit");
  await page.getByRole("button", { name: "Diagramma", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Inserisci un diagramma di architettura" });
  await dialog.getByRole("button", { name: name + " · v1" }).click();
  const insert = dialog.getByRole("button", { name: "Inserisci nel documento" });
  await expect(insert).toBeEnabled();
  const live = dialog.getByRole("radio", { name: /Vista aggiornata/ });
  await live.check();
  await expect(live).toBeFocused();

  // La modifica del collega fa rileggere la pagina; la rilettura del diagramma resta in sospeso finché non la si libera.
  let free = () => {};
  const held = new Promise<void>((done) => (free = done));
  await page.route("**/api/v1/architecture/diagrams/" + d.id, async (r) => {
    await held;
    await r.continue();
  });
  const reread = page.waitForRequest("**/api/v1/architecture/diagrams/" + d.id);
  await call(page.request, "POST", "/api/v1/kb/spaces/DOC/pages", { title: uniq("Di un collega"), body: "" });
  await reread;
  await expect(insert).toBeEnabled();
  await expect(live).toBeFocused();
  await insert.click();
  await expect(dialog).toHaveCount(0);
  free();
});

test("Pagine sul telefono mantiene il focus nel pannello e lo restituisce alla chiusura", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  await page.goto("/documents/DOC-6");
  const open = page.getByRole("button", { name: "Pagine", exact: true });
  await open.click();
  const panel = page.getByRole("dialog", { name: "Pagine dello spazio" });
  const close = panel.getByRole("button", { name: "Chiudi", exact: true });
  await expect(close).toBeFocused();
  const link = panel.locator('[role="treeitem"] a[href]').first();
  await expect(link).toBeVisible();
  expect((await link.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  expect((await close.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  await page.keyboard.press("Shift+Tab");
  await expect(panel.locator(":focus")).toHaveCount(1);
  await expect(close).not.toBeFocused();
  await page.keyboard.press("Tab");
  await expect(close).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(panel).toBeHidden();
  await expect(open).toBeFocused();
  await open.click();
  await close.click();
  await expect(open).toBeFocused();
  await expectNoHorizontalScroll(page);
});
