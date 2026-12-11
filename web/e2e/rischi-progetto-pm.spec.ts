// Il project manager collega un rischio che c'è al progetto di cui è project manager e toglie i collegamenti che ha
// messo lui; quelli messi da chi gestisce i rischi restano. Chi non è project manager non vede i comandi.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "./fixtures";

test("il project manager collega i rischi ai suoi progetti e toglie solo i suoi", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const pm = await apiAs(playwright, baseURL!, "dm");
  const perms = (await call<{ active_tenant: { permissions: string[] } }>(pm.req, "GET", "/api/v1/me")).active_tenant.permissions;
  expect(perms).not.toContain("risk.admin");
  expect(perms).not.toContain("tenant.admin");
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", { title: uniq("Progetto con rischi"), template: "agile", no_phases: true });
  const altro = await call<{ key: string }>(req, "POST", "/api/v1/projects", { title: uniq("Progetto di altri"), template: "agile", no_phases: true });
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/project_manager`, { reason: "prova", member_id: pm.me.active_tenant!.member_id, replace: true });
  const titolo = uniq("Fornitore in ritardo");
  const mio = await call<{ key: string }>(req, "POST", "/api/v1/risks", { title: titolo });
  const suo = await call<{ key: string }>(req, "POST", "/api/v1/risks", { title: uniq("Rischio del risk manager"), targets: [p.key] });

  await login(page, "dm");
  await page.goto(`/e/${p.key}`);
  await page.getByTestId("rischi-collega").click();
  // Anche il pulsante si chiama «Cerca un rischio…»: il campo di ricerca è il secondo.
  await page.getByTestId("rischi-cerca").click();
  await page.getByRole("combobox", { name: /^Cerca/ }).last().fill(titolo);
  await page.getByRole("option").filter({ hasText: titolo }).first().click();
  await page.getByRole("button", { name: "Collega", exact: true }).click();
  const togli = page.getByTestId(`rischio-togli-${mio.key}`);
  await expect(togli).toBeVisible();
  // Il collegamento messo da chi gestisce i rischi si vede ma non si toglie. Il project manager qui non legge il
  // registro dei rischi (lettura per modulo): li vede in breve, chiave e titolo, senza poterli aprire.
  // Compare due volte, nei rischi del progetto e tra i collegamenti (chiusi in partenza): mai come collegamento.
  const breve = page.getByLabel(`${suo.key}: lo vedi in breve, non hai il permesso di aprirlo`).filter({ visible: true }).first();
  await expect(breve).toBeVisible();
  await expect(breve).toContainText("senza accesso al dettaglio");
  await expect(page.getByRole("link", { name: new RegExp(suo.key) })).toHaveCount(0);
  await expect(page.getByTestId(`rischio-togli-${suo.key}`)).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("pm-1400.png"), fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await togli.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("pm-375.png") });
  await togli.click();
  await page.getByRole("button", { name: "Sì, togli" }).click();
  await expect(togli).toHaveCount(0);

  // Su un progetto che non è suo i comandi non ci sono.
  await page.goto(`/e/${altro.key}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect(page.getByTestId("rischi-collega")).toHaveCount(0);
  await req.dispose();
  await pm.req.dispose();
});
