import { test, expect } from "@playwright/test";
import { strToU8, zipSync } from "fflate";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";
import { readFile } from "node:fs/promises";

test("documento e tabella in locale, bozza e decisione separata sugli impatti", async ({
  page,
  playwright,
  baseURL,
}) => {
  const slug = "br-" + Date.now().toString(36) + Math.random().toString(36).slice(2, 7);
  const { req: platform } = await apiAs(playwright, baseURL!, "admin");
  await createTenant(platform, "Org documento " + slug, slug);
  await platform.dispose();
  const me = await login(page, "admin", slug);
  const req = page.request;
  await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, demand: true } });
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nPAY;Pagamenti rapidi;alta;no;finanziari;Cassa;\n",
  });
  // Solo per lo scambio di file abilitiamo local_brief sullo stato reale del tenant.
  // Leggiamo lo stato una volta, senza lasciare fetch in corso alla chiusura del test.
  const status = await call<Record<string, unknown>>(req, "GET", "/api/v1/ai/status");
  const statusUrl = "**/api/v1/ai/status";
  await page.route(statusUrl, (route) => route.fulfill({ json: { ...status, local_brief: true } }));
  const xml = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
    <w:p><w:r><w:t>Liquidazione da controllare</w:t></w:r></w:p>
    <w:tbl><w:tr><w:tc><w:p><w:r><w:t>PAY deve aggiornare il riepilogo incassi.</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
    <w:del><w:p><w:r><w:t>Obsoleto</w:t></w:r></w:p></w:del>
    <w:p><w:commentReference w:id="1"/></w:p></w:body></w:document>`;
  const file = Buffer.from(
    zipSync({ "word/document.xml": strToU8(xml), "word/embeddings/document1.bin": strToU8("Allegato") }),
  );
  await page.setViewportSize({ width: 375, height: 825 });
  await page.goto("/richieste/nuova");
  const box = page.getByTestId("brief");
  const open = () => box.getByRole("button", { name: "Apri", exact: true }).click();
  const upload = (value: unknown) =>
    box.locator('input[accept=".json"]').setInputFiles({
      name: "risultato.regia.json",
      mimeType: "application/json",
      buffer: Buffer.from(JSON.stringify(value)),
    });
  const sent: string[] = [];
  page.on("request", (r) => {
    if (r.postData()?.includes("riepilogo incassi")) sent.push(r.url());
  });
  await open();
  await box
    .locator('input[accept*="docx"]')
    .setInputFiles({ name: "breve.docx", mimeType: "application/octet-stream", buffer: file });
  await expect(box.getByText(/2 estratti su 2/)).toBeVisible();
  await expect(box.getByText(/1 allegati incorporati/)).toBeVisible();
  await expectNoHorizontalScroll(page);
  const downloading = page.waitForEvent("download");
  await box.getByRole("button", { name: /Scarica per/ }).click();
  const packet = JSON.parse(await readFile(await (await downloading).path(), "utf8"));
  expect(packet.tenant).toBe(me.active_tenant!.tenant_id);
  expect(packet.apps[0].refs).toEqual([2]);
  expect(JSON.stringify(packet)).not.toContain("Obsoleto");
  const answer = {
    title: "Riepilogo pagamenti",
    summary: "Quadratura giornaliera",
    driver: "operational",
    fields: [
      { key: "obiettivi", ref: 1, text: "Confrontare i movimenti" },
      { key: "is_mandatory", ref: 1, text: "true" },
    ],
    requirements: [{ ref: 2, text: "Aggiornare il prospetto", test: "Confronta il totale" }],
    impacts: [{ ref: 2, key: packet.apps[0].key, kind: "change", why: "Aggiornare il riepilogo" }],
  };
  await upload({ packet: { ...packet, tenant: "altro" }, answer });
  await expect(box.getByRole("alert")).toBeVisible();
  await upload({ packet, answer });
  await box.getByRole("checkbox", { name: "Obiettivi", exact: true }).check();
  await box.getByText("Aggiornare il prospetto").click();
  await expect(box.locator("details[open]").getByText("PAY deve aggiornare il riepilogo incassi.")).toBeVisible();
  await box.getByRole("textbox", { name: "Criterio di accettazione" }).fill("Verificare il saldo netto");
  await box.getByRole("textbox", { name: "Testo del requisito" }).fill("");
  await expect(box.getByRole("button", { name: "Usa nella richiesta" })).toBeDisabled();
  await box.getByRole("textbox", { name: "Testo del requisito" }).fill("Riconciliare il netto");
  await expectNoHorizontalScroll(page);
  expect(sent).toEqual([]);
  await box.getByRole("button", { name: "Usa nella richiesta" }).click();
  await expect(page.locator('input[value="Riepilogo pagamenti"]')).toBeVisible();
  await expect(page.locator("form textarea").first()).toHaveValue("Quadratura giornaliera");
  await expect(page.getByRole("textbox", { name: /^Requisiti di business/ })).toHaveValue(
    /Riconciliare il netto[\s\S]*Verificare il saldo netto/,
  );
  await expect(page.getByRole("textbox", { name: /^Obiettivi/ })).toHaveValue(/Confrontare i movimenti/);
  const br = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", { title: "Riepilogo pagamenti" });
  await page.goto(`/e/${br.key}?scheda=analisi`);
  await open();
  await upload({ packet, answer });
  const action = box.getByRole("button", { name: /Registra da decidere/ });
  await expect(action).toBeDisabled();
  await box.getByRole("checkbox", { name: /PAY/ }).check();
  await action.click();
  await expect(box.getByText("Registrato", { exact: true })).toBeVisible();
  await expect(action).toBeDisabled();
  await expectNoHorizontalScroll(page);
  const audit = await call<{ impacts: { change_kind: string }[] }>(
    req,
    "GET",
    `/api/v1/demand/requests/${br.key}/analysis`,
  );
  expect(audit.impacts.map((i) => i.change_kind)).toEqual(["pending"]);
  // Da qui verifichiamo lo stato effettivo, anche dopo aver abilitato il provider di prova.
  await page.unroute(statusUrl);
  const body = { tenant: packet.tenant, apps: packet.apps, sources: packet.sources };
  const disabled = await req.post("/api/v1/ai/brief", { data: body });
  expect(disabled.ok()).toBeFalsy();
  const provider = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", {
    kind: "fake",
    name: "Provider e2e",
  });
  await call(req, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "finto-approfondito" },
  });
  const generated = await call<{ answer: { title: string }; usage: { input: number } }>(
    req,
    "POST",
    "/api/v1/ai/brief",
    body,
  );
  expect(generated.answer.title).toBe("Riepilogo di prova");
  expect(generated.usage.input).toBeGreaterThan(0);
  await page.goto("/richieste/nuova");
  await open();
  await box.getByText("Incolla testo o trascrizione").click();
  await box.getByRole("textbox", { name: "Incolla testo o trascrizione" }).fill("Riconciliazione giornaliera");
  await box.getByRole("button", { name: "Leggi il testo" }).click();
  const generate = box.getByRole("button", { name: /Invia estratti/ });
  await expect(generate).toBeDisabled();
  await box.getByRole("checkbox", { name: /autorizzo/ }).check();
  await generate.click();
  await expect(box.getByRole("textbox", { name: "Titolo proposto" })).toHaveValue("Riepilogo di prova");
});

test("portale senza accesso al catalogo e senza invio automatico", async ({ page }) => {
  await login(page, "richiedente");
  await page.goto("/portale/nuova");
  const box = page.getByTestId("brief");
  const fresh = page.getByRole("button", { name: "Inizia una richiesta nuova" });
  await box.or(fresh).first().waitFor();
  if (await fresh.isVisible()) await fresh.click();
  await box.getByRole("button", { name: "Apri", exact: true }).click();
  const sent: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/architecture/") || r.postData()?.includes("bozza riservata")) sent.push(r.url());
  });
  await box.getByText("Incolla testo o trascrizione").click();
  await box.getByRole("textbox", { name: "Incolla testo o trascrizione" }).fill("bozza riservata");
  await box.getByRole("button", { name: "Leggi il testo" }).click();
  await expect(box.getByText("Anteprima degli estratti")).toBeVisible();
  await expect(box.getByTestId("brief-impacts")).toHaveCount(0);
  expect(sent).toEqual([]);
});
