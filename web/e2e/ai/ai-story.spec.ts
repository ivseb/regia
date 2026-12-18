// Story dall'epic (funzione «story»): nella scheda di un epic, con l'AI accesa, «Proponi le story»
// elenca le story proposte con caselle, titolo modificabile e criteri di accettazione in elenco
// («Modifica» apre criteri, descrizione e punti); «Crea le story selezionate» le crea sotto l'epic
// con i criteri nel loro campo, «Scarta» le toglie; la resa delle proposte le conta. Senza AI il
// pulsante non c'è. Anche a 375 px, con axe. Fornitore finto, in un'organizzazione creata
// apposta: niente cambia per gli altri test.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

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

let TENANT = "";
let EPIC = "";

async function setAI(req: APIRequestContext, on: boolean) {
  await call(req, "PUT", "/api/v1/ai/settings", { enabled: false });
  if (!on) return;
  const v = await call<{ providers: { id: string }[] }>(req, "GET", "/api/v1/ai/settings");
  for (const p of v.providers) await call(req, "DELETE", `/api/v1/ai/providers/${p.id}`);
  const p = await call<{ id: string }>(req, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Finto e2e" });
  await call(req, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: p.id, model: "finto-approfondito" },
  });
}

test.describe("Story dall'epic", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `aist-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org story AI " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "POST", "/api/v1/teams", { name: "Web" });
    const epic = await call<{ key: string }>(req, "POST", "/api/v1/work/spaces/WEB/items", {
      type: "epic",
      title: "Bonifici istantanei",
      body_text:
        "Pagamenti più rapidi per i clienti.\n- Bonifico istantaneo dall'app\n- Ricevuta in PDF del bonifico\n- Limite giornaliero configurabile\n- Notifica all'arrivo del bonifico",
    });
    EPIC = epic.key;
    await call(req, "POST", "/api/v1/work/spaces/WEB/items", {
      type: "story",
      title: "Bonifico istantaneo dall'app",
      parent: EPIC,
    });
    await setAI(req, false);
    await req.dispose();
  });

  test("senza AI non ci sono proposte", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/e/${EPIC}`);
    await expect(page.getByText("Limite giornaliero configurabile").first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Proponi le story" })).toHaveCount(0);
  });

  test("con l'AI si propongono, si creano e si scartano le story", async ({ page, playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await setAI(req, true);
    await req.dispose();
    await login(page, "admin", TENANT);
    await page.goto(`/e/${EPIC}`);
    const box = page.getByTestId("proposte-story");
    await box.getByRole("button", { name: "Proponi le story" }).click();
    const items = box.getByTestId("proposta-story");
    await expect(items).toHaveCount(3);
    await expect(box.getByText("3 scartate da Regia")).toBeVisible();
    await expect(items.first().getByRole("textbox")).toHaveValue("Come cliente voglio ricevuta in PDF del bonifico");
    await expect(items.first().getByText("confidenza alta")).toBeVisible();
    await expect(items.first().getByText("3 punti")).toBeVisible();
    await expect(
      items.first().getByRole("listitem").filter({ hasText: "In caso di errore compare un messaggio chiaro" }),
    ).toBeVisible();

    // Prima com'è, seconda con titolo e criteri cambiati.
    await items.nth(0).getByRole("checkbox").check();
    await items.nth(1).getByRole("checkbox").check();
    await items.nth(1).getByRole("textbox").fill("Come cliente voglio un limite giornaliero configurabile");
    await items.nth(1).getByRole("button", { name: "Modifica" }).click();
    await items
      .nth(1)
      .getByLabel("Criteri di accettazione")
      .fill("- Il limite si imposta nel profilo\n- Oltre il limite il bonifico è rifiutato");
    await items.nth(1).getByLabel("Punti (stima indicativa)").fill("5");
    await items.nth(1).getByRole("button", { name: "Fatto" }).click();
    await expect(
      items.nth(1).getByRole("listitem").filter({ hasText: "Oltre il limite il bonifico è rifiutato" }),
    ).toBeVisible();
    await box.getByRole("button", { name: "Crea le story selezionate (2)" }).click();
    await expect(box.getByText("Create 2 story:")).toBeVisible();
    const edited = (await box.getByRole("link").last().textContent())!.trim();
    const { req: api } = await apiAs(playwright, baseURL!, "admin", TENANT);
    const st = await call<{ element: { title: string; parent_id: string; fields: Record<string, unknown> } }>(
      api,
      "GET",
      `/api/v1/elements/${edited}`,
    );
    await api.dispose();
    expect(st.element.title).toBe("Come cliente voglio un limite giornaliero configurabile");
    expect(st.element.fields.criteri_accettazione).toBe(
      "- Il limite si imposta nel profilo\n- Oltre il limite il bonifico è rifiutato",
    );
    expect(st.element.fields.punti).toBe(5);
    await expect(items).toHaveCount(1);

    // La terza si scarta.
    await items.first().getByRole("checkbox").check();
    await box.getByRole("button", { name: "Scarta", exact: true }).click();
    await expect(box.getByText("1 proposte scartate.")).toBeVisible();
    await expect(items).toHaveCount(0);

    // La resa delle proposte conta gli esiti.
    await page.goto("/configurazione/ai/consumo");
    const row = page.getByTestId("resa-proposte").locator('tr[data-feature="story"]');
    await expect(row).toContainText("Story dall'epic");
    await expect(row.locator("td").nth(2)).toHaveText("2"); // accettate
    await expect(row.locator("td").nth(3)).toHaveText("1"); // modificate
  });

  test("a 375 px le proposte non scorrono in orizzontale e passano axe", async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    await page.goto(`/e/${EPIC}`);
    const box = page.getByTestId("proposte-story");
    await box.getByRole("button", { name: /Proponi (le story|di nuovo)/ }).click();
    // Le story create non si ripropongono: resta quella scartata.
    const items = box.getByTestId("proposta-story");
    await expect(items).toHaveCount(1);
    await expect(items.first().getByRole("textbox")).toHaveValue(
      "Come cliente voglio notifica all'arrivo del bonifico",
    );
    await items.first().getByRole("button", { name: "Modifica" }).click();
    await expect(items.first().getByLabel("Criteri di accettazione")).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
