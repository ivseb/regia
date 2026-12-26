// Area Architettura: ordine unico delle schede (le altre pagine stanno in «Altre viste»), stati vuoti che spiegano
// (Dipendenze, Capability, Razionalizzazione, Mappa, scheda dell'applicazione), pagina delle impostazioni
// e permessi. I dati vengono da un'organizzazione nuova (vuota) e dal demo; le schermate vanno in
// test-results/schermate/arch-area/.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

const SHOTS = "test-results/schermate/arch-area";
const ORDINE = ["Mappa", "Applicazioni", "Asset logici", "Servizi esterni"];
/** Le pagine che stanno in «Altre viste»: aperte, compaiono anche nella barra. */
const ALTRE = ["Dipendenze", "Capability", "Diagrammi", "Razionalizzazione", "Team", "Impostazioni"];
const PAGINE = [
  "/architecture",
  "/architecture/dependencies",
  "/architecture/capability",
  "/architecture/map",
  "/architecture/diagrams",
  "/architecture/rationalization",
  "/architecture/settings",
];

let TENANT = "";
let APP_KEY = "";

async function photo(page: Page, nome: string) {
  for (const [w, h] of [
    [1400, 900],
    [375, 800],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await page.waitForTimeout(250);
    await page.screenshot({ path: `${SHOTS}/${nome}-${w}.png` });
    await expectNoHorizontalScroll(page);
  }
  await page.setViewportSize({ width: 1400, height: 900 });
}

test.describe("Area Architettura", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    TENANT = `archarea-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org area architettura " + TENANT, TENANT);
    await platform.dispose();
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true } });
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nFE;Frontend clienti;alta;no;personali;Web;\nCRM;Anagrafica CRM;media;no;personali;Dati;\nREP;Reportistica;bassa;no;aggregati;Dati;\n",
    });
    const apps = await call<{ items: { key: string; code: string }[] }>(
      req,
      "GET",
      "/api/v1/architecture/applications",
    );
    APP_KEY = apps.items.find((a) => a.code === "FE")!.key;
    await req.dispose();
  });

  test("le schede hanno lo stesso ordine in ogni pagina; le altre viste sono a un clic", async ({ page }) => {
    await login(page, "admin", TENANT);
    for (const p of PAGINE) {
      await page.goto(p);
      const bar = page.getByTestId("area-schede");
      await expect(bar.getByRole("tab").first()).toBeVisible();
      const nomi = (await bar.getByRole("tab").allTextContents()).map((x) => x.trim());
      expect(nomi.slice(0, ORDINE.length), p).toEqual(ORDINE);
      await expect(bar.getByRole("tab", { selected: true })).toHaveCount(1);
    }
    await page.getByTestId("area-altro").locator("summary").click();
    for (const vista of ALTRE)
      await expect(page.getByTestId("area-altro").getByText(vista, { exact: true })).toBeVisible();
    await page.keyboard.press("Escape");
    await page.goto("/architecture/dependencies");
    await expect(page.getByRole("tab", { name: "Dipendenze" })).toHaveAttribute("aria-selected", "true");
    // A 375 px scorre la sola barra, non la pagina.
    await page.setViewportSize({ width: 375, height: 800 });
    await expectNoHorizontalScroll(page);
    const scorre = await page.getByTestId("area-schede").evaluate((el) => el.scrollWidth > el.clientWidth);
    expect(scorre).toBeTruthy();
    await page.setViewportSize({ width: 1400, height: 900 });
    await photo(page, "schede");
  });

  test("Dipendenze vuota: spiega, dà l'esempio e apre il modulo; i tipi non sono più qui", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture/dependencies");
    const vuoto = page.getByTestId("stato-vuoto");
    await expect(vuoto).toContainText("Nessuna dipendenza dichiarata");
    await expect(vuoto).toContainText("Compilandola si sblocca");
    await expect(page.getByTestId("esempio-csv")).toContainText("origine;destinazione;tipo");
    await expect(vuoto.getByRole("button", { name: "Importa da CSV" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Tipi di relazione" })).toHaveCount(0);
    await expect(page.getByTestId("rimando-impostazioni")).toContainText(
      "tipi di relazione si gestiscono in Impostazioni dell'architettura",
    );
    await expect(page.locator("body")).not.toContainText("composed_of");
    await photo(page, "dipendenze-vuota");
    await vuoto.getByRole("button", { name: "Aggiungi la prima a mano" }).click();
    await expect(page.getByRole("heading", { name: "Nuova dipendenza" })).toBeVisible();
  });

  test("Capability vuota: spiega, esempio e apre il modulo", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture/capability");
    const vuoto = page.getByTestId("stato-vuoto");
    await expect(vuoto).toContainText("Nessuna capability definita");
    await expect(vuoto).toContainText("copertura");
    await expect(page.getByTestId("esempio-csv")).toContainText("codice;nome;padre");
    await photo(page, "capability-vuota");
    await vuoto.getByRole("button", { name: "Aggiungi la prima a mano" }).click();
    await expect(page.getByRole("button", { name: /^Crea|Aggiungi|Salva/ }).first()).toBeVisible();
    await expect(page.getByTestId("stato-vuoto")).toHaveCount(0);
  });

  test("Capability con applicazioni critiche: nome leggibile e comandi dentro al pannello", async ({ page }) => {
    await login(page, "admin", TENANT);
    const name = "Frazionamento e incasso premi";
    const app = {
      id: "a1",
      key: "ARC-5",
      code: "PAG-GW",
      name: "Gateway pagamenti",
      criticality: "critical",
      dora: true,
      time: "invest",
    };
    await page.route("**/api/v1/architecture/capabilities", (route) =>
      route.fulfill({
        json: {
          items: [
            {
              id: "c1",
              key: "CAP-8",
              code: "POL",
              level: 1,
              name,
              path: [name],
              assets: [],
              description: "",
              applications: [
                app,
                {
                  ...app,
                  id: "a2",
                  key: "ARC-3",
                  code: "POL-CORE",
                  name: "Gestione delle polizze con frazionamento del premio",
                },
              ],
            },
          ],
        },
      }),
    );
    await page.goto("/architecture/capability");
    await page.getByRole("button", { name: new RegExp(name) }).click();
    const panel = page.getByRole("complementary", { name: new RegExp(name) });
    const link = panel.getByRole("link", { name: app.name });
    await expect(link).toHaveAttribute("href", "/e/ARC-5");
    await expect(panel.getByRole("button", { name: /scollega/i })).toHaveCount(2);
    for (const width of [1474, 1024, 390, 350]) {
      await page.setViewportSize({ width, height: 900 });
      await expect(link).toBeVisible();
      const bounds = await link.evaluate((a) => {
        const range = document.createRange();
        range.selectNodeContents(a);
        const row = a.closest("li")!;
        return {
          width: a.clientWidth,
          lines: range.getClientRects().length,
          overflow: row.scrollWidth - row.clientWidth,
        };
      });
      expect(bounds.width).toBeGreaterThan(160);
      expect(bounds.lines).toBe(1);
      expect(bounds.overflow).toBeLessThanOrEqual(1);
      await expectNoHorizontalScroll(page);
    }
  });

  test("Razionalizzazione: dove si valuta, applicazioni cliccabili, tecnologie rimandate alle impostazioni", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture/rationalization");
    const non = page.getByTestId("non-valutate");
    await expect(non).toContainText("3 applicazioni da valutare");
    await expect(non).toContainText("dalla scheda di ogni applicazione");
    await expect(non.getByRole("link", { name: /Frontend clienti/ })).toHaveAttribute("href", /\/e\//);
    await expect(page.getByRole("heading", { name: "Tecnologie" })).toHaveCount(0);
    await expect(page.getByTestId("stato-vuoto")).toContainText("Nessuna tecnologia nel catalogo");
    await photo(page, "razionalizzazione");
    await page.getByRole("link", { name: "Aggiungi la prima tecnologia" }).click();
    await expect(page).toHaveURL(/\/architecture\/settings$/);
    await expect(page.getByRole("heading", { name: "Tecnologie" })).toBeVisible();
  });

  test("Impostazioni: tipi di relazione con le chiavi, tecnologie, soglie; il link c'è solo per chi può configurare", async ({
    page,
    browser,
    baseURL,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture/settings");
    await expect(page.getByRole("heading", { name: "Tipi di relazione" })).toBeVisible();
    await expect(page.getByRole("row").filter({ hasText: "chiama le API di" }).first()).toContainText("calls_api");
    await expect(page.getByRole("heading", { name: "Tecnologie" })).toBeVisible();
    await page.getByTestId("area-altro").locator("summary").click();
    await expect(page.getByTestId("area-settings")).toBeVisible();
    await page.keyboard.press("Escape");
    await photo(page, "impostazioni");
    // Chi non può modificare l'architettura non vede il link e, aprendo l'indirizzo, trova la spiegazione.
    const dev = await browser.newContext({ baseURL });
    const p2 = await dev.newPage();
    await login(p2, "dm");
    await p2.goto("/architecture");
    await expect(p2.getByTestId("area-schede")).toBeVisible();
    await p2.getByTestId("area-altro").locator("summary").click();
    await expect(p2.getByTestId("area-team")).toBeVisible();
    await expect(p2.getByTestId("area-settings")).toHaveCount(0);
    await p2.goto("/architecture/settings");
    await expect(p2.getByTestId("impostazioni-senza-permesso")).toBeVisible();
    await expect(p2.getByRole("heading", { name: "Tipi di relazione" })).toHaveCount(0);
    await dev.close();
  });

  test("Mappa senza collegamenti: la nota porta a Dipendenze; scheda dell'applicazione senza dipendenze", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture/map?view=network");
    const nota = page.getByTestId("mappa-un-tipo");
    await expect(nota).toContainText("nessun collegamento");
    await expect(nota.getByRole("link", { name: "Vai a Dipendenze" })).toHaveAttribute(
      "href",
      "/architecture/dependencies",
    );
    await expect(page.getByLabel("Etichette sempre")).toBeChecked();
    await photo(page, "mappa-vuota");
    await page.goto(`/e/${APP_KEY}?tab=details`);
    const riga = page.getByTestId("senza-dipendenze");
    await expect(riga).toContainText("Nessun collegamento, per quanto si sa.");
    await photo(page, "scheda-applicazione");
    await page.getByRole("button", { name: "Aggiungi un collegamento" }).click();
    await expect(page.getByRole("heading", { name: "Nuova dipendenza" })).toBeVisible();
  });

  test("Mappa del demo: nomi sempre scritti con pochi nodi, leggibili a 1400 px", async ({ page }) => {
    await login(page, "arch");
    await page.goto("/architecture/map?view=network");
    // Le altre prove aggiungono applicazioni allo stesso demo mentre questa gira: i nomi sono sempre
    // scritti fino a 40 nodi (LABELS_AUTO_MAX), oltre si accendono a mano.
    const graph = page.locator("svg[role=img]");
    await expect(graph).toHaveAttribute("aria-label", /\d+ elementi/);
    const nodes = Number((await graph.getAttribute("aria-label"))?.match(/(\d+) elementi/)?.[1]);
    const always = page.getByLabel("Etichette sempre");
    if (nodes <= 40) await expect(always).toBeChecked();
    else {
      await expect(always).not.toBeChecked();
      await always.check();
    }
    const t = graph.locator("text").first();
    await expect(t).toBeVisible();
    await photo(page, "mappa-demo");
  });
});
