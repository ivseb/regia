// Proposte scritte da un assistente collegato con il server MCP (ondata E): con l'AI di Regia
// spenta e il server MCP acceso, l'assistente registra le story di un epic con «proponi_story»;
// nella scheda dell'epic compaiono con l'etichetta «Dall'assistente (MCP)», senza il pulsante per
// chiederne altre a Regia, e si creano come le altre; la resa le conta in una riga a parte. Anche a
// 375 px, con axe. In un'organizzazione creata apposta: niente cambia per gli altri test.
import { test, expect, type Page } from "@playwright/test";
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

test.describe("Proposte dall'assistente MCP", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `aimcp-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org MCP " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "POST", "/api/v1/teams", { name: "Web" });
    const epic = await call<{ key: string }>(req, "POST", "/api/v1/work/spaces/WEB/items", {
      type: "epic",
      title: "Bonifici istantanei",
      body_text: "- Ricevuta in PDF del bonifico\n- Limite giornaliero configurabile",
    });
    EPIC = epic.key;
    // AI di Regia spenta, server MCP acceso; il token è dell'amministratore.
    await call(req, "PUT", "/api/v1/ai/settings", { enabled: false, mcp_enabled: true });
    const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", { name: "Claude Code e2e" });
    await req.dispose();

    const mcp = await playwright.request.newContext({
      baseURL,
      extraHTTPHeaders: { Authorization: `Bearer ${token}`, Accept: "application/json, text/event-stream" },
    });
    const r = await mcp.post("/api/v1/mcp", {
      data: {
        jsonrpc: "2.0",
        id: 1,
        method: "tools/call",
        params: {
          name: "proponi_story",
          arguments: {
            epic: EPIC,
            story: [
              {
                titolo: "Come cliente voglio la ricevuta in PDF del bonifico",
                criteri: ["La ricevuta si scarica", "Contiene l'importo"],
                punti: 3,
                confidenza: "alta",
              },
              { titolo: "Senza criteri", criteri: [] },
            ],
          },
        },
      },
    });
    const body = await r.text();
    expect(r.ok(), `MCP: ${r.status()} ${body.slice(0, 300)}`).toBeTruthy();
    expect(body).toContain("1 proposte di story registrate");
    await mcp.dispose();
  });

  test("le story dell'assistente si vedono con l'etichetta e si creano", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/e/${EPIC}`);
    const box = page.getByTestId("proposte-story");
    await expect(box.getByText("Proposte scritte da un assistente collegato con il server MCP")).toBeVisible();
    await expect(box.getByRole("button", { name: "Proponi le story" })).toHaveCount(0);
    const items = box.getByTestId("proposta-story");
    await expect(items).toHaveCount(1);
    await expect(items.first().getByRole("textbox")).toHaveValue("Come cliente voglio la ricevuta in PDF del bonifico");
    await expect(items.first().getByTestId("origine-mcp")).toHaveText("Dall'assistente (MCP)");
    await expect(items.first().getByText("3 punti")).toBeVisible();
    await items.first().getByRole("checkbox").check();
    await box.getByRole("button", { name: "Crea le story selezionate (1)" }).click();
    await expect(box.getByText("Create 1 story:")).toBeVisible();
    await expect(items).toHaveCount(0);

    // La resa le conta in una riga a parte, senza costo.
    await page.goto("/configurazione/ai/consumo");
    const row = page.getByTestId("resa-proposte").locator('tr[data-feature="story:mcp"]');
    await expect(row).toContainText("dall'assistente (MCP), senza costo");
    await expect(row.locator("td").nth(2)).toHaveText("1"); // accettate
  });

  test("a 375 px l'etichetta non fa scorrere la pagina e passa axe", async ({ page, playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", { name: "Claude Code e2e 2" });
    await req.dispose();
    const mcp = await playwright.request.newContext({
      baseURL,
      extraHTTPHeaders: { Authorization: `Bearer ${token}`, Accept: "application/json, text/event-stream" },
    });
    const r = await mcp.post("/api/v1/mcp", {
      data: {
        jsonrpc: "2.0",
        id: 2,
        method: "tools/call",
        params: {
          name: "proponi_story",
          arguments: {
            epic: EPIC,
            story: [
              {
                titolo: "Come cliente voglio un limite giornaliero configurabile",
                criteri: ["Il limite si imposta nel profilo"],
              },
            ],
          },
        },
      },
    });
    expect(r.ok()).toBeTruthy();
    await mcp.dispose();

    await page.setViewportSize({ width: 375, height: 812 });
    await login(page, "admin", TENANT);
    await page.goto(`/e/${EPIC}`);
    const items = page.getByTestId("proposte-story").getByTestId("proposta-story");
    await expect(items).toHaveCount(1);
    await expect(items.first().getByTestId("origine-mcp")).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  });
});
