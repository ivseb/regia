// Registro DORA delle entità e modelli delle notifiche NIS2 e volontarie (docs/development/grc.md):
// la scheda «Entità del gruppo» con le entità demo e una nuova creata dal modulo, l'entità nel
// contratto del fornitore; la bozza NIS2 del preallarme precompilata dal modello e la notifica
// volontaria DORA di una minaccia, con i dati dell'entità che tiene il registro. Anche a 375 px con axe.
import { createRequire } from "node:module";
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

async function seriousA11y(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        help: v.help,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

/** Un LEI di prova con le cifre di controllo giuste (ISO 17442, modulo 97). */
function lei(): string {
  const base = ("E2E" + Date.now().toString(36) + Math.floor(Math.random() * 1e6).toString(36))
    .toUpperCase()
    .padEnd(18, "0")
    .slice(0, 18);
  const num = (s: string) => BigInt([...s].map((c) => parseInt(c, 36).toString()).join(""));
  const check = 98n - (num(base + "00") % 97n);
  return base + check.toString().padStart(2, "0");
}

const HOLDER = "8156DEMOBANCAIT00139";

test("entità del gruppo: elenco demo, nuova entità dal modulo e nel contratto del fornitore", async ({ page }) => {
  await login(page, "rischi");
  await page.goto("/risks?tab=entities");
  await expect(page.getByRole("tab", { name: "Entità del gruppo" })).toHaveAttribute("aria-selected", "true");
  const elenco = page.getByTestId("entita-elenco");
  await expect(elenco.getByTestId(`entita-${HOLDER}`)).toContainText("Banca Demo S.p.A.");
  await expect(elenco.getByTestId(`entita-${HOLDER}`)).toContainText("tiene il registro");
  await expect(elenco).toContainText("Demo Pagamenti S.r.l.");

  // Un LEI sbagliato non passa; quello giusto sì, con la madre letta dal registro.
  const code = lei();
  const name = uniq("Demo Assicurazioni");
  await page.getByRole("button", { name: "Nuova entità" }).click();
  const form = page.getByRole("form", { name: "Nuova entità del registro" });
  await form.getByLabel("Codice LEI", { exact: true }).fill("NONVALIDO");
  await form.getByLabel("Nome", { exact: true }).fill(name);
  await form.getByRole("button", { name: "Crea l'entità" }).click();
  await expect(form.getByRole("alert")).toBeVisible();
  await form.getByLabel("Codice LEI", { exact: true }).fill(code);
  await form.getByLabel("Tipo di entità finanziaria").fill("impresa di assicurazione");
  await form.getByLabel("Autorità competente").fill("IVASS");
  await form.getByLabel("LEI dell'entità madre").fill(HOLDER);
  await form.getByRole("button", { name: "Crea l'entità" }).click();
  const riga = elenco.getByTestId(`entita-${code}`);
  await expect(riga).toContainText(name);
  await expect(riga).toContainText("Banca Demo S.p.A.");
  await expect(riga).toContainText("IVASS");

  // Il contratto demo del cloud è usato dalle due entità demo.
  const contracts = await call<{ items: { reference: string; provider_key: string; entities: { lei: string }[] }[] }>(
    page.request,
    "GET",
    "/api/v1/ict/contracts",
  );
  const cloud = contracts.items.find((c) => c.reference === "NA-2024-031")!;
  expect(cloud.entities.map((e) => e.lei)).toContain(HOLDER);
  await page.goto(`/e/${cloud.provider_key}?tab=details`);
  await expect(page.getByText("Usato da").first()).toBeVisible();
  await expect(page.getByText("Banca Demo S.p.A., Demo Pagamenti S.r.l.").first()).toBeVisible();

  // Pulizia: l'entità di prova si cancella (resta l'elenco demo).
  await call(page.request, "DELETE", `/api/v1/ict/entities/${code}`);
});

test("notifiche: preallarme NIS2 e minaccia DORA volontaria precompilati dal modello", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  // Fermo di 5 ore senza funzioni critiche: significativo per NIS2, non grave per DORA.
  const inc = await call<{ key: string; element: { id: string } }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Portale fermo"),
    description: "Creato dai test end-to-end.",
    detected_at: new Date(Date.now() - 2 * 3_600_000).toISOString(),
    downtime_minutes: 300,
    cause: "cyber",
  });
  await call(req, "POST", `/api/v1/elements/${inc.element.id}/transitions`, { to: "Classificato" });
  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);
  const notices = page.getByRole("region", { name: "Notifiche normative" });
  const preallarme = notices.locator("article").filter({ hasText: "Preallarme" });
  await preallarme.getByRole("button", { name: "prepara", exact: true }).click();
  await preallarme.getByRole("button", { name: "Precompila dal modello" }).click();
  await expect(preallarme.getByTestId("bozza-dal-modello")).toContainText("NIS2");
  const testo = preallarme.getByLabel("Contenuto");
  await expect(testo).toHaveValue(/## Preallarme \(entro 24 ore\)/);
  await expect(testo).toHaveValue(new RegExp(inc.key));
  await expect(testo).toHaveValue(/Banca Demo S\.p\.A\./);

  // Volontarie: NIS2 è già obbligatoria, la minaccia DORA si prepara.
  const volontarie = notices.getByTestId("notifiche-volontarie");
  await expect(volontarie).toContainText("L'incidente va già notificato per obbligo");
  await volontarie.getByRole("button", { name: "Prepara la notifica volontaria" }).click();
  const minaccia = notices.locator("article").filter({ hasText: "volontaria · senza scadenza" });
  await expect(minaccia).toBeVisible();
  await expect(volontarie).toContainText("Già creata");
  await minaccia.getByRole("button", { name: "prepara", exact: true }).click();
  await minaccia.getByRole("button", { name: "Precompila dal modello" }).click();
  await expect(minaccia.getByLabel("Contenuto")).toHaveValue(new RegExp(HOLDER));
  await expect(minaccia.getByLabel("Contenuto")).toHaveValue(/Banca d'Italia/);
  await minaccia.getByRole("button", { name: "Salva la bozza" }).click();
  await expect(minaccia).toContainText("Bozza");
});

test("a 375 px: entità del gruppo e notifiche volontarie senza scorrimento orizzontale e con axe pulito", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "incidenti");
  const inc = await call<{ key: string }>(req, "POST", "/api/v1/incidents", {
    title: uniq("Phishing mirato"),
    detected_at: new Date(Date.now() - 3_600_000).toISOString(),
    cause: "cyber",
  });
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "rischi");
  await page.goto("/risks?tab=entities");
  await expect(page.getByTestId(`entita-${HOLDER}`)).toBeVisible();
  await page.getByRole("button", { name: "Nuova entità" }).click();
  await expect(page.getByRole("form", { name: "Nuova entità del registro" })).toBeVisible();
  await expectNoHorizontalScroll(page);
  expect(await seriousA11y(page)).toEqual([]);

  await login(page, "incidenti");
  await page.goto(`/e/${inc.key}`);
  await expect(page.getByTestId("notifiche-volontarie")).toBeVisible();
  await expectNoHorizontalScroll(page);
  expect(await seriousA11y(page)).toEqual([]);
});
