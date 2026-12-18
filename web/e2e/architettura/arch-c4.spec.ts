// Diagrammi C4 nell'area Architettura: il modulo di creazione a due strade (genera / disegna a mano),
// il riquadro «Da dove vengono i riquadri» con le fonti a zero, l'aggiunta di un sistema collegato e di
// un database dal diagramma, e i componenti disposti su più righe. Organizzazione creata apposta, senza
// dipendenze, tecnologie né servizi: è il caso del diagramma povero. Schermate a 1400 e 375 px in
// test-results/schermate/arch-c4/ (relativo a web/).
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, scegli } from "../fixtures";

const SHOTS = "test-results/schermate/arch-c4";
let TENANT = "";

async function foto(page: Page, nome: string) {
  for (const [w, h] of [
    [1400, 900],
    [375, 800],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForTimeout(300);
    await page.screenshot({ path: `${SHOTS}/${nome}-${w}.png`, fullPage: true });
    await expectNoHorizontalScroll(page);
  }
  await page.setViewportSize({ width: 1400, height: 900 });
}

test.describe("Diagrammi C4", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    TENANT = `c4g-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org diagrammi C4 " + TENANT, TENANT);
    await platform.dispose();
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, demand: true } });
    const mod = ["Anagrafe", "Fatture", "Ordini", "Magazzino", "Spedizioni", "Resi", "Contabilità"].map(
      (n, i) => `M${i};${n};media;no;Web;Piattaforma vendite`,
    );
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv:
        "codice;nome;criticita;funzione_critica;team;asset\n" +
        "SOLA;Applicazione sola;media;no;Web;\n" +
        "ALTRA;Applicazione vicina;media;no;Web;\n" +
        mod.join("\n") +
        "\n",
    });
    await call(req, "POST", "/api/v1/architecture/technologies", {
      name: "PostgreSQL",
      version: "16",
      category: "Database",
    });
    await req.dispose();
  });

  test("modulo a due strade: livelli non ammessi disattivati, genera il container dell'applicazione", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architettura/diagrammi");
    await expect(page.getByRole("heading", { name: "Genera da un'applicazione o da un asset" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Disegna a mano" })).toBeVisible();
    await expect(page.getByText("il sistema, i sistemi con cui scambia dati e chi lo usa")).toBeVisible();
    await expect(page.getByText("servizi e database dell'applicazione")).toBeVisible();
    await expect(page.getByText("le applicazioni che compongono l'asset e i legami tra loro")).toBeVisible();
    await foto(page, "modulo");

    await scegli(page.getByRole("combobox", { name: "Applicazione o asset" }), /Applicazione sola/, { cerca: "sola" });
    // Un'applicazione non ha componenti: il livello resta visibile ma disattivato, con la ragione.
    await expect(page.getByRole("radio", { name: /Componenti/ })).toBeDisabled();
    await expect(page.getByText("si genera da un asset logico")).toBeVisible();
    await expect(page.getByRole("radio", { name: /Container/ })).toBeEnabled();
    await page.getByRole("radio", { name: /Container/ }).check();
    await page.getByRole("button", { name: "Genera il diagramma" }).click();
    await expect(page).toHaveURL(/\/architettura\/diagrammi\/[0-9a-f-]{36}$/);
    await expect(page.getByRole("img", { name: /Diagramma C4 Container/ })).toBeVisible();
    await page.setViewportSize({ width: 350, height: 800 });
    await page.goto("/architettura/diagrammi");
    await expect(page.locator("table a[href*='/architettura/diagrammi/']").first()).toBeVisible();
    await expectNoHorizontalScroll(page);
  });

  test("senza elemento non si genera; un asset disattiva il container", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architettura/diagrammi");
    await page.getByRole("button", { name: "Genera il diagramma" }).click();
    await expect(page.getByText("Scegli un'applicazione o un asset logico dall'elenco.")).toBeVisible();
    await scegli(page.getByRole("combobox", { name: "Applicazione o asset" }), /Piattaforma vendite/, {
      cerca: "Piattaforma",
    });
    await expect(page.getByRole("radio", { name: /Container/ })).toBeDisabled();
    await expect(page.getByText(/si genera da un'applicazione/)).toBeVisible();
    await expect(page.getByRole("radio", { name: /Componenti/ })).toBeEnabled();
  });

  test("diagramma povero: il riquadro dice cosa manca; si aggiunge un sistema collegato e compare la freccia", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architettura/diagrammi");
    await scegli(page.getByRole("combobox", { name: "Applicazione o asset" }), /Applicazione sola/, { cerca: "sola" });
    await page.getByRole("radio", { name: /Container/ }).check();
    await page.getByRole("button", { name: "Genera il diagramma" }).click();
    await expect(page.getByRole("img", { name: /Diagramma C4 Container/ })).toBeVisible();

    const fonti = page.getByTestId("c4-fonti");
    await expect(fonti).toHaveAttribute("open", "");
    await expect(
      fonti.getByText(/Il diagramma è povero perché nel catalogo mancano questi dati, non perché è rotto/),
    ).toBeVisible();
    for (const f of ["deps", "services", "databases", "assets"])
      await expect(fonti.locator(`[data-fonte=${f}]`)).toHaveAttribute("data-count", "0");
    await expect(
      fonti.getByText("Nessun database: si indicano tra le tecnologie dell'applicazione, con categoria database."),
    ).toBeVisible();
    await expect(page.getByRole("img", { name: /2 riquadri, 1 frecce/ })).toBeVisible();
    await foto(page, "povero");

    // Aggiunta di un sistema collegato dal pannello.
    const add = page.locator("#c4-aggiungi");
    await add.getByRole("button", { name: "Aggiungi un sistema collegato" }).click();
    const form = add.getByRole("form", { name: "Aggiungi un sistema collegato" });
    await scegli(form.getByRole("combobox", { name: "L'altro sistema" }), /Applicazione vicina/, { cerca: "vicina" });
    await form.getByLabel("Protocollo (facoltativo)").fill("REST");
    await expect(form.getByText(/Nel catalogo: Applicazione sola · .+ · Applicazione vicina/)).toBeVisible();
    await form.getByRole("button", { name: "Aggiungi la dipendenza" }).click();
    await expect(form.getByText("Dipendenza aggiunta: il diagramma è stato ricalcolato.")).toBeVisible();
    // Il diagramma si è ricalcolato: un riquadro e una freccia in più, la fonte non è più a zero.
    await expect(page.getByRole("img", { name: /3 riquadri, 2 frecce/ })).toBeVisible();
    await expect(fonti.locator("[data-fonte=deps]")).toHaveAttribute("data-count", "1");
    await expect(page.locator("g[data-id]").filter({ hasText: "Applicazione vicina" })).toHaveCount(1);
    await expect(fonti.getByText(/Il diagramma è povero/)).toHaveCount(0);
    await foto(page, "dopo-aggiunta");

    // La dipendenza è nel catalogo, non solo nel disegno.
    const deps = await call<{ items: { source: string; target: string }[] }>(
      page.request,
      "GET",
      "/api/v1/architecture/relations?category=dependency",
    );
    expect(deps.items.length).toBeGreaterThanOrEqual(1);

    // Un database dal catalogo delle tecnologie.
    await add.getByRole("button", { name: "Aggiungi un database o una tecnologia" }).click();
    const tech = add.getByRole("form", { name: "Aggiungi un database o una tecnologia" });
    await scegli(tech.getByRole("combobox", { name: "Tecnologia" }), /PostgreSQL/);
    await tech.getByRole("button", { name: "Aggiungi all'applicazione" }).click();
    await expect(tech.getByText("Tecnologia aggiunta: il diagramma è stato ricalcolato.")).toBeVisible();
    await expect(fonti.locator("[data-fonte=databases]")).toHaveAttribute("data-count", "1");
    await expect(page.locator("g[data-id]").filter({ hasText: "PostgreSQL" })).toHaveCount(1);
  });

  test("componenti: i moduli stanno su più righe, mai più di tre per riga", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architettura/diagrammi");
    await scegli(page.getByRole("combobox", { name: "Applicazione o asset" }), /Piattaforma vendite/, {
      cerca: "Piattaforma",
    });
    await page.getByRole("radio", { name: /Componenti/ }).check();
    await page.getByRole("button", { name: "Genera il diagramma" }).click();
    await expect(page.getByRole("img", { name: /Diagramma C4 Componenti/ })).toBeVisible();
    const fonti = page.getByTestId("c4-fonti");
    await expect(fonti.locator("[data-fonte=modules]")).toHaveAttribute("data-count", "7");
    // Senza dipendenze il riquadro è comunque in evidenza solo se tutto è a zero: qui ci sono i moduli.
    const righe = await page.locator("g[data-id^='e:']").evaluateAll((els) => {
      const per = new Map<string, number>();
      for (const e of els) {
        const y = (e.getAttribute("data-pos") ?? "").split(",")[1];
        per.set(y, (per.get(y) ?? 0) + 1);
      }
      return [...per.values()];
    });
    expect(righe.length).toBeGreaterThanOrEqual(3);
    expect(Math.max(...righe)).toBeLessThanOrEqual(3);
    // «Adatta» inquadra tutto: ogni riquadro sta dentro l'area del disegno.
    await page.getByRole("button", { name: "Adatta" }).click();
    const area = (await page.getByRole("img", { name: /Diagramma C4/ }).boundingBox())!;
    for (const b of await page.locator("g[data-id^='e:'] rect").all()) {
      const r = (await b.boundingBox())!;
      expect(r.x).toBeGreaterThanOrEqual(area.x - 1);
      expect(r.x + r.width).toBeLessThanOrEqual(area.x + area.width + 1);
      expect(r.y).toBeGreaterThanOrEqual(area.y - 1);
      expect(r.y + r.height).toBeLessThanOrEqual(area.y + area.height + 1);
    }
    await foto(page, "componenti");
  });

  test("disegna a mano: nome e tipo, senza i tipi C4", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architettura/diagrammi");
    const mano = page.getByRole("form", { name: "Disegna a mano" });
    await mano.getByRole("combobox", { name: "Tipo" }).click();
    await expect(page.getByRole("option", { name: /C4/ })).toHaveCount(0);
    await expect(page.getByRole("option")).toHaveCount(4);
    await page.keyboard.press("Escape");
    await mano.getByLabel("Nome").fill("Flusso incassi");
    await mano.getByRole("button", { name: "Crea il diagramma" }).click();
    await expect(page).toHaveURL(/\/architettura\/diagrammi\/[0-9a-f-]{36}$/);
  });
});
