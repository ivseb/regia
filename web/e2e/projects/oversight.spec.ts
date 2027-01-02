// Governo dei progetti: quali guardare, chi aspetta chi, passi saltati e tempi; dal telefono, e senza violazioni gravi di accessibilità.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";
import { readyAnswers } from "./oversight-data";

// La CSP dell'app blocca lo script di axe: solo qui la si ignora.
test.use({ bypassCSP: true });
const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");

async function grave(page: Page): Promise<string[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, { resultTypes: ["violations"] });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { html: string }[] }) => `${v.id}: ${v.nodes[0].html}`);
  });
}

const tab = (page: Page, name: string) =>
  page.getByRole("group", { name: "Domande sul governo dei progetti" }).getByRole("button", { name });

test("un progetto appena nato è in regola e mostra il percorso; la riunione si segna; chi non coordina non entra", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const title = uniq("Governo");
  await call(req, "POST", "/api/v1/projects", { title, template: "waterfall" });
  await req.dispose();

  await login(page, "pmo");
  await page.goto("/projects/oversight");
  await expect(page.getByTestId("governo-sintesi")).toContainText("progetti aperti");
  await page.getByRole("button", { name: /Mostra i \d+ in regola/ }).click();
  const row = page.getByRole("button", { name: title });
  // L'elenco è a pagine: il progetto nuovo può stare dopo la prima.
  while (!(await row.count())) await page.getByRole("button", { name: "Avanti" }).last().click();
  await row.click();
  const panel = page.getByRole("complementary", { name: "Il percorso seguito dal progetto" });
  await expect(panel.getByRole("heading", { name: title })).toBeFocused();
  await expect(panel.getByRole("heading", { name: /, adesso$/ })).toBeVisible();
  await panel.getByRole("button", { name: "Chiudi" }).click();
  await expect(panel).toHaveCount(0);

  await page.getByTestId("segna-riunione").click();
  await page.getByRole("button", { name: "Segna la riunione", exact: true }).click();
  await expect(page.getByTestId("governo-sintesi")).toContainText("non è cambiato niente");

  await login(page, "richiedente");
  const denied = await page.request.get("/api/v1/projects/oversight");
  expect(denied.status()).toBe(403);
});

test("le quattro schede dicono chi deve muoversi, con il nome solo sui ritardi", async ({ page }) => {
  await login(page, "admin");
  const sent: { url: string; body: unknown }[] = [];
  await readyAnswers(page, sent);
  await page.goto("/projects/oversight");
  await expect(page.getByTestId("governo-sintesi")).toHaveText(
    "5 progetti aperti. 3 hanno bisogno di attenzione: 1 fermo, 1 a rischio, 1 da seguire. Dalla riunione del 18 dicembre: 1 nuovo, 1 peggiorato, 1 tornato in regola.",
  );
  const stuck = page.getByTestId("governo-PRJ-1");
  await expect(stuck).toContainText("da 31 giorni su 20");
  await expect(stuck).toContainText("aspetta Sicurezza informatica da 14 giorni, il termine era 5.");
  await stuck.getByRole("button").click();
  await expect(page.getByTestId("percorso-seguito")).toContainText("4 nei tempi, 2 saltati con un motivo");
  expect(await grave(page)).toEqual([]);

  await tab(page, "Chi aspetta chi").click();
  const waits = page.getByTestId("chi-aspetta-chi");
  await expect(waits.getByText("Beatrice Ondei")).toBeVisible();
  await expect(page.getByText("Finanza e controllo")).toHaveCount(0);
  await page.getByLabel("Solo in ritardo").uncheck();
  await expect(waits.getByText("Finanza e controllo")).toBeVisible();
  await waits.getByRole("button", { name: /^Sollecita: Risposta a «Sicurezza del progetto»/ }).click();
  await expect(waits.getByText("Sollecitato ora")).toBeVisible();
  expect(sent).toEqual([{ url: "/api/v1/projects/oversight/remind", body: { kind: "review", id: "w1" } }]);
  expect(await grave(page)).toEqual([]);

  // I filtri valgono per tutte le schede.
  await scegli(page.getByLabel("Chi coordina"), "Nicolò Baricelli");
  await expect(waits.getByText("Beatrice Ondei")).toHaveCount(0);
  await tab(page, "Processo non seguito").click();
  await expect(page.getByTestId("passi-mancanti")).toHaveCount(0);
  await expect(page.getByTestId("saltati-con-motivo")).toContainText("«La scadenza di legge è il 31 gennaio»");
  await scegli(page.getByLabel("Chi coordina"), "Tutti");
  await expect(page.getByTestId("passi-mancanti")).toContainText("Documento «Verbale di collaudo»");
  await page.getByRole("button", { name: /^Ho riletto: Passato a «In esecuzione»/ }).click();
  await expect
    .poll(() => sent.at(-1))
    .toEqual({
      url: "/api/v1/projects/oversight/read",
      body: { kind: "passage", id: "s1" },
    });
  expect(await grave(page)).toEqual([]);

  await tab(page, "Tempi").click();
  await expect(page.getByTestId("governo-sintesi")).toHaveText("Su tutti i progetti, negli ultimi tre mesi.");
  await expect(page.getByTestId("tempi-dei-team")).toContainText("5 su 14");
  await expect(page.getByText("Beatrice Ondei")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Cambia il termine" })).toHaveAttribute(
    "href",
    /settings\/elements\/project\?tab=reviews&review=project_security/,
  );
  expect(await grave(page)).toEqual([]);
});

test("dal telefono le tabelle si impilano e nulla esce dallo schermo", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  await readyAnswers(page);
  for (const [tabKey, list] of [
    ["", "governo-progetti"],
    ["?tab=waits", "chi-aspetta-chi"],
    ["?tab=skipped", "progetto-per-progetto"],
    ["?tab=times", "tempi-dei-team"],
  ]) {
    await page.goto(`/projects/oversight${tabKey}`);
    await expect(page.getByTestId(list)).toBeVisible();
    await expectNoHorizontalScroll(page);
  }
});
