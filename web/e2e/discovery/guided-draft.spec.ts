import { axeSevere } from "../sdlc-regulated-helpers";
import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { call, fillInUnits, createTenant, login } from "../fixtures";

test.use({ bypassCSP: true });

async function setup(page: Page) {
  const slug = "guided-" + randomUUID().slice(0, 10);
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  const me = await login(page, "admin", slug);
  return me.active_tenant!.tenant_id;
}
async function shot(page: Page, name: string, width = 1440) {
  await page.setViewportSize({ width, height: 960 });
  const desk = page.getByTestId("guided-desk");
  expect(await desk.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThan(2);
  await page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
}

test("Bozza guidata · consenso, domande, contesto, ripresa, richiesta unica", async ({ page }) => {
  const tenant = await setup(page);
  const api = page.request;
  await call(api, "POST", "/api/v1/architecture/applications", { code: "PREMI", name: "Pagamento imposte sui premi" });
  await page.goto("/settings/ai");
  await page.getByTestId("guided-config").getByRole("button", { name: "Attiva il pilota" }).click();
  await expect(page.getByTestId("guided-config")).toContainText("Bozze guidate attive");
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Redazione" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  let sends = 0;
  page.on("request", (r) => {
    if (r.url().includes("/guides/") && r.url().endsWith("/suggest")) sends++;
  });
  await page.goto("/requests/new");
  await page.getByTestId("guide-open").click();
  const desk = page.getByTestId("guided-desk");
  await desk.getByText("Prova un esempio assicurativo").click();
  await shot(page, "partenza");
  await desk.getByText("Prepara la bozza").click();
  await expect(desk.getByTestId("guide-question")).toContainText("Quale data");
  await expect(desk.getByTestId("guide-impact")).toContainText("PREMI");
  await shot(page, "domanda");
  await shot(page, "mobile", 375);
  expect(await axeSevere(page)).toEqual([]);
  await page.setViewportSize({ width: 1440, height: 960 });
  const ai = desk.getByTestId("guide-ai");
  await ai.locator("summary").click();
  const generate = ai.getByText("Genera il suggerimento");
  await expect(generate).toBeDisabled();
  expect(sends).toBe(0);
  await ai.getByRole("checkbox").check();
  await generate.click();
  await expect(ai).toContainText("Proposta da verificare");
  await expect(ai).toContainText("Verificare il premio al pagamento");
  await ai.screenshot({ path: test.info().outputPath("suggerimento-simulato.png"), animations: "disabled" });
  expect(sends).toBe(1);
  await ai.getByText("Usa questa sintesi").click();
  await desk.getByTestId("guide-save").click();
  await expect(desk).toContainText("Salvata in Regia · v2");
  await desk.getByText("Data di incasso", { exact: true }).click();
  await desk.getByTestId("guide-save").click();
  await expect(desk).toContainText("Salvata in Regia · v3");
  await page.reload();
  await page.getByTestId("guide-open").click();
  await desk.locator(".gd-resume").first().click();
  await expect(desk.getByTestId("guide-preview")).toContainText("Data di incasso");
  let revision = 3;
  for (const answer of [
    "Agenti e amministrazione",
    "Eliminare i ricalcoli manuali",
    "Solo premi annuali, esclusi i rinnovi",
    "Polizza di dicembre incassata il 5 gennaio",
    "Prima del prossimo rinnovo",
  ]) {
    await desk.getByTestId("guide-answer").fill(answer);
    await desk.getByTestId("guide-save").click();
    await expect(desk).toContainText("Salvata in Regia · v" + ++revision);
  }
  await desk.getByTestId("guide-impact").locator("summary").click();
  await expect(desk).toContainText("5–20 giornate persona");
  await shot(page, "proposta");
  for (const kind of ["pdf", "docx"]) {
    const download = page.waitForEvent("download");
    await desk.getByTestId("guide-" + kind).click();
    const file = await download;
    expect(file.suggestedFilename()).toMatch(new RegExp("\\." + kind + "$"));
    await file.saveAs(test.info().outputPath("bozza." + kind));
  }
  await desk.getByText("Rivedi e crea la richiesta").click();
  await desk.getByText("Conferma e crea").click();
  await expect(desk.getByRole("link", { name: /Apri DEM-/ })).toBeVisible();
  const drafts = (await call(api, "GET", "/api/v1/demand/guides")).items;
  expect(drafts).toHaveLength(1);
  expect(drafts[0].published).toBeTruthy();
  expect(
    (
      await api.patch("/api/v1/demand/guides/" + drafts[0].id, { data: { tenant, revision, field: "publish" } })
    ).status(),
  ).toBe(409);
});

test("Bozza guidata · un collega del portale riprende la bozza senza il catalogo tecnico", async ({ page }) => {
  const tenant = await setup(page);
  const api = page.request;
  const roles = await call(api, "GET", "/api/v1/admin/roles");
  const id = roles.items.find((r: { key: string }) => r.key === "requester").id;
  const { member_id } = await call(api, "POST", "/api/v1/admin/members", {
    email: "business-" + randomUUID().slice(0, 8) + "@demo.test",
    display_name: "Elisa Bianchi",
    mode: "create",
    member_type: "requester",
    role_ids: [id],
  });
  await call(api, "PUT", "/api/v1/tenant/guided-drafts", { tenant, enabled: true });
  await call(api, "POST", "/api/v1/architecture/applications", { code: "PREMI", name: "Pagamento imposte sui premi" });
  await call(api, "POST", "/api/v1/demand/guides", { tenant, text: "Ridurre i tempi di verifica dei premi" });
  await page.goto("/requests");
  await page.getByTestId("guide-open").first().click();
  const desk = page.getByTestId("guided-desk");
  await desk.locator(".gd-resume").first().click();
  await expect(desk.getByTestId("guide-ai")).toHaveCount(0);
  const who = desk.getByTestId("guide-people");
  await who.locator("summary").click();
  await who.locator("input").fill("Elisa");
  await who.getByRole("button", { name: "Invita Elisa Bianchi" }).click();
  await expect(who).toContainText("Rimuovi Elisa Bianchi");
  await call(api, "POST", "/api/v1/admin/impersonation", { member_id, read_only: true });
  await page.goto("/portal");
  await page.getByTestId("guide-open").click();
  await desk.locator(".gd-resume").first().click();
  await expect(desk.getByTestId("guide-question")).toBeVisible();
  await expect(desk.getByTestId("guide-impact")).toHaveCount(0);
  await expect(desk).not.toContainText("PREMI");
  await shot(page, "collega");
  await call(api, "DELETE", "/api/v1/admin/impersonation");
});

test("Bozza guidata · il portale conserva il suo modulo e genera una sola richiesta", async ({ page }) => {
  const tenant = await setup(page);
  const api = page.request;
  await call(api, "POST", "/api/v1/org-units", { name: "Ufficio rete", kind: "business_unit" });
  await call(api, "PUT", "/api/v1/tenant/guided-drafts", { tenant, enabled: true });
  const base = "/api/v1/demand/guides";
  const draft = await call(api, "POST", base, { tenant, text: "Semplifichiamo la verifica delle quietanze" });
  const path = base + "/" + draft.id;
  let revision = 1;
  for (const [field, text] of Object.entries({
    people: "Agenti",
    goal: "Ridurre i tempi di verifica",
    scope: "Agenzie pilota",
    boundary: "Al pagamento",
    example: "Un pagamento fatto nel fine settimana",
    constraint: "Prima del rinnovo",
  })) {
    await call(api, "PATCH", path, { tenant, revision, field, text });
    revision++;
  }
  await page.goto("/portal");
  await page.getByTestId("guide-open").click();
  const desk = page.getByTestId("guided-desk");
  await desk.locator(".gd-resume").click();
  await desk.getByText("Rivedi e prepara il modulo").click();
  await desk.getByText("Precompila il modulo").click();
  const proceed = desk.getByRole("link", { name: /Continua nel modulo/ });
  await expect(proceed).toBeVisible();
  const sent = await call(api, "GET", path);
  expect(sent.portal).toBeTruthy();
  expect(sent.published).toBeFalsy();
  expect(
    (
      await api.patch(path, {
        data: { tenant, revision: sent.revision, field: "publish", title: "Duplicato", text: "Duplicato" },
      })
    ).status(),
  ).toBe(409);
  await proceed.click();
  await expect(page.getByRole("textbox", { name: /In una riga, cosa ti serve/ })).toHaveValue(
    "Semplifichiamo la verifica delle quietanze",
  );
  await expect(page.getByRole("textbox", { name: /Raccontaci il bisogno/ })).toHaveValue(/Agenzie pilota/);
  await page.screenshot({ path: test.info().outputPath("portale-modulo.png") });
  const next = page.getByRole("button", { name: "Avanti" });
  await next.click();
  await expect(page.getByRole("combobox", { name: /Per quale unità/ })).toBeVisible();
  await expect(next).toBeDisabled();
  await fillInUnits(page);
  await next.click();
  const altri = page.getByRole("heading", { name: "Altri dettagli", level: 2 });
  const send = page.getByRole("heading", { name: "Controlla e invia", level: 2 });
  await expect(altri.or(send)).toBeVisible();
  if (await altri.isVisible()) await next.click();
  await expect(send).toBeVisible();
  await page.getByRole("button", { name: /^Invia/ }).click();
  await expect(page).toHaveURL(/\/portal\/requests\/DEM-\d+/);
  const updated = await call(api, "GET", path);
  expect(updated.portal).toBeFalsy();
  expect(updated.published).toBe(/DEM-\d+/.exec(page.url())![0]);
});

test("Bozza guidata · se il fornitore sospende la generazione il business può continuare", async ({ page }) => {
  const tenant = await setup(page);
  await call(page.request, "PUT", "/api/v1/tenant/guided-drafts", { tenant, enabled: true });
  let calls = 0;
  await page.route("**/api/v1/ai/status", (r) =>
    r.fulfill({
      json: {
        enabled: true,
        features: { drafts: !calls },
        billing_paused: { drafts: !!calls },
        budget: { state: "ok" },
      },
    }),
  );
  await page.route("**/api/v1/demand/guides/*/suggest", (r) => {
    calls++;
    return r.fulfill({ status: 409, json: { code: "ai.provider_billing", status: 409 } });
  });
  await page.goto("/requests/new");
  await page.getByTestId("guide-open").click();
  const desk = page.getByTestId("guided-desk");
  await desk.getByText("Prova un esempio assicurativo").click();
  await desk.getByText("Prepara la bozza").click();
  const ai = desk.getByTestId("guide-ai");
  await ai.locator("summary").click();
  await ai.getByRole("checkbox").check();
  await ai.getByText("Genera il suggerimento").click();
  await expect(desk.getByTestId("guide-billing")).toContainText("La bozza è salva");
  await expect(ai).toHaveCount(0);
  await desk.getByText("Data di incasso", { exact: true }).click();
  await desk.getByTestId("guide-save").click();
  await expect(desk).toContainText("Salvata in Regia · v2");
  await page.reload();
  await page.getByTestId("guide-open").click();
  await desk.locator(".gd-resume").click();
  await expect(desk.getByTestId("guide-billing")).toBeVisible();
  await expect(ai).toHaveCount(0);
  await shot(page, "credito", 375);
  expect(calls).toBe(1);
});
