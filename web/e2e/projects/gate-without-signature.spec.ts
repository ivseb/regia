// Cancello di fase senza firma: si sceglie in «Chi approva» con parole chiare, e nel piano al posto di chi firma si
// legge che cosa manca, con il collegamento al documento. Completato l'ultimo documento il cancello è aperto.
import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

type Phase = { id: string; name: string; gate_status: string };

test("il cancello si apre da solo quando i documenti richiesti sono a posto", async ({ page }) => {
  const slug = "gate-" + randomUUID().slice(0, 10);
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  const me = await login(page, "admin", slug);
  const req = page.request;
  await call(req, "POST", "/api/v1/kb/spaces", { key: "DOC", name: "Documentazione" });
  await call(req, "PUT", "/api/v1/projects/document-plan", {
    settings: { space_key: "DOC", gate_mode: "block" },
    rows: [{ key: "analysis", name: "Analisi dei requisiti", phase: "Analisi", author_role: "business_owner" }],
  });

  // La scelta, in «Chi approva».
  const policies = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/approval-policies?area=project_gate");
  await page.goto(`/settings/who-approves#chi-approva-${policies.items[0].id}`);
  const card = page.locator(`#chi-approva-${policies.items[0].id}`);
  await card.getByRole("button", { name: "Modifica", exact: true }).click();
  const choice = card.getByTestId("chi-approva-firma");
  await choice.getByRole("radio", { name: /^Nessuna firma/ }).check();
  await expect(choice).toContainText("Una fase senza documenti richiesti si apre quando il suo lavoro è concluso.");
  await expect(card).toContainText("non serve più nessuna firma");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("chi-approva-nessuna-firma.png"), fullPage: true });
  await card.getByRole("button", { name: "Pubblica", exact: true }).click();
  await expect(card).toContainText("Nessuna firma: si apre da solo");

  // Nel piano: che cosa manca, senza niente da chiedere.
  const p = await call<{ id: string; key: string }>(req, "POST", "/api/v1/projects", {
    title: "Portale clienti",
    template: "waterfall",
  });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/business_owner`, {
    reason: "prova",
    member_id: me.active_tenant!.member_id,
  });
  await page.goto(`/e/${p.key}?tab=plan`);
  const phase = page.getByRole("listitem", { name: "Analisi", exact: true });
  await expect(phase.getByTestId("auto-gate")).toContainText("Si apre da solo quando è approvato:");
  await expect(phase.getByRole("link", { name: "Analisi dei requisiti" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Chiedi l'approvazione del cancello" })).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("piano-1400.png"), fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("piano-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1400, height: 1000 });

  // Completato il documento, il cancello è aperto e lo si legge.
  type Doc = { id: string; page_key: string };
  const docs = await call<{ items: Doc[] }>(req, "GET", `/api/v1/projects/${p.key}/document-plan`);
  const doc = docs.items[0];
  const kb = await call<{ page: { version: number } }>(req, "GET", `/api/v1/kb/pages/${doc.page_key}`);
  await call(req, "PUT", `/api/v1/kb/pages/${doc.page_key}`, {
    body: "I requisiti del portale.",
    note: "Stesura",
    base_version: kb.page.version,
  });
  await call(req, "POST", `/api/v1/deliverables/${doc.id}/complete`);
  const phases = (await call<{ phases: Phase[] }>(req, "GET", `/api/v1/projects/${p.key}/plan`)).phases;
  expect(phases[0].gate_status).toBe("approved");
  await page.reload();
  await expect(phase).toContainText("Si è aperto da solo il");
});
