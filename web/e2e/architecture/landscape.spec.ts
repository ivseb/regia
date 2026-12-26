// La mappa di Architettura: asset logici con le loro applicazioni, che cosa dice di ognuna, chi risente di un fermo,
// la ricerca e i filtri. Un'organizzazione nuova con un catalogo piccolo e completo; le schermate vanno in
// test-results/schermate/landscape/.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

const SHOTS = "test-results/schermate/landscape";
let TENANT = "";
const ids: Record<string, string> = {};
const keys: Record<string, string> = {};

const card = (page: Page, name: string) => page.getByTestId("map-card").filter({ hasText: name }).first();
const panel = (page: Page) => page.getByTestId("map-panel");

async function photo(page: Page, name: string, phone = true) {
  await page.waitForTimeout(250);
  await page.screenshot({ path: `${SHOTS}/${name}-1400.png` });
  if (!phone) return;
  await page.setViewportSize({ width: 375, height: 800 });
  await page.waitForTimeout(600);
  await page.screenshot({ path: `${SHOTS}/${name}-375.png` });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });
}

test.describe("Mappa di Architettura", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    TENANT = `landscape-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org mappa " + TENANT, TENANT);
    await platform.dispose();
    const { req } = await apiAs(playwright, baseURL!, "admin", TENANT);
    await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, devsecops: true } });
    await call(req, "POST", "/api/v1/architecture/applications/import", {
      csv:
        "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
        "GS;Gestore sinistri;critica;si;personal;Sinistri;Sinistri\n" +
        "PER;Portale dei periti;media;no;personal;Sinistri;Sinistri\n" +
        "WEB;Portale web clienti;alta;no;personal;Canali;Canali digitali\n" +
        "APP;App per i clienti;alta;no;personal;Canali;Canali digitali\n" +
        "DOC;Archivio dei documenti;alta;no;personal;;Sinistri\n" +
        "DWH;Reportistica direzionale;bassa;no;none;Dati;\n",
    });
    const apps = await call<{ items: { id: string; key: string; code: string }[] }>(
      req,
      "GET",
      "/api/v1/architecture/applications",
    );
    for (const a of apps.items) [ids[a.code], keys[a.code]] = [a.id, a.key];
    const assets = await call<{ items: { id: string; key: string; name: string }[] }>(
      req,
      "GET",
      "/api/v1/architecture/assets",
    );
    const digital = assets.items.find((a) => a.name === "Canali digitali")!;
    keys.CANALI = digital.key;
    await call(req, "POST", `/api/v1/architecture/assets/${digital.id}/components`, {
      application_id: ids.DOC,
      relation: "composed_of",
    });
    await call(req, "PATCH", `/api/v1/architecture/applications/${ids.GS}`, {
      description: "Apre, segue e chiude le pratiche di sinistro. La usano i liquidatori e le agenzie.",
    });
    const java = await call<{ id: string }>(req, "POST", "/api/v1/architecture/technologies", {
      name: "Java",
      version: "8",
      end_of_support: "2025-11-30",
    });
    await call(req, "PUT", `/api/v1/architecture/applications/${ids.GS}/technologies`, { technology_ids: [java.id] });
    for (const [source, target] of [
      ["WEB", "GS"],
      ["APP", "WEB"],
      ["GS", "DOC"],
      ["DWH", "GS"],
    ])
      await call(req, "POST", "/api/v1/architecture/relations", {
        type: "calls_api",
        source: ids[source],
        target: ids[target],
      });
    const sms = await call<{ id: string }>(req, "POST", "/api/v1/external-services", {
      name: "Invio degli SMS",
      way: "call",
    });
    await call(req, "PUT", `/api/v1/external-services/${sms.id}/uses/${ids.WEB}`);
    await req.dispose();
  });

  test("Architettura si apre sulla mappa, con un riquadro per asset logico", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture");
    await expect(page.getByRole("tab", { name: "Mappa" })).toHaveAttribute("aria-selected", "true");
    const boxes = page.getByTestId("map-box");
    await expect(boxes).toHaveCount(5);
    // L'ordine nella pagina segue le colonne del disegno: qui conta che ci siano tutti.
    expect((await boxes.allTextContents()).sort()).toEqual([
      "Canali digitali",
      "In comune",
      "Senza asset logico",
      "Servizi esterni",
      "Sinistri",
    ]);
    await expect(page.getByTestId("map-card")).toHaveCount(7);
    await expect(card(page, "Archivio dei")).toContainText("Nessuno ne risponde");
    await photo(page, "mappa");
  });

  test("Di un'applicazione dice che cosa fa, con che tecnologie gira e chi ne risente se si ferma", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture");
    await card(page, "Gestore sinistri").click();
    await expect(panel(page)).toContainText("Apre, segue e chiude le pratiche di sinistro");
    await expect(panel(page)).toContainText("Java 8 supporto finito il");
    await expect(panel(page)).toContainText("Personali");
    await photo(page, "applicazione");
    await panel(page).getByRole("button", { name: "Se si ferma, chi ne risente?" }).click();
    const list = panel(page).getByRole("listitem");
    // Il numero davanti è la distanza: il portale la chiama, l'app passa dal portale.
    await expect(list.filter({ hasText: /^1Portale web clienti/ })).toBeVisible();
    await expect(list.filter({ hasText: /^2App per i clienti/ })).toBeVisible();
    await expect(panel(page).getByRole("link", { name: "Scarica CSV" })).toHaveAttribute("href", /format=csv/);
    await photo(page, "fermo");
    await panel(page).getByRole("link", { name: "Apri la scheda" }).click();
    await expect(page).toHaveURL(new RegExp(`/e/${keys.GS}`));
  });

  test("Un asset logico dice da che cosa è composto; un servizio esterno chi lo usa", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/architecture/map?node=${keys.CANALI}`);
    await expect(panel(page)).toContainText("Lo compongono 3 applicazioni");
    await expect(panel(page)).toContainText("in comune con altri asset");
    await page.getByLabel("Trova", { exact: true }).fill("sms");
    await page.keyboard.press("Enter");
    await expect(panel(page)).toContainText("Lo usa 1 applicazione");
    await panel(page).getByRole("button", { name: "Portale web clienti" }).click();
    await expect(panel(page)).toContainText("usa il servizio esterno Invio degli SMS");
    await page.getByLabel("Trova", { exact: true }).fill("non esiste");
    await page.keyboard.press("Enter");
    await expect(page.getByText("Non trovo niente che si chiami «non esiste».")).toBeVisible();
  });

  test("I filtri restringono la mappa e si tolgono; i riquadri si spostano e tornano in ordine", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture");
    await expect(page.getByTestId("map-card")).toHaveCount(7);
    const filters = page.getByTestId("map-filters");
    await filters.locator("summary").click();
    await filters.getByLabel(/funzioni critiche/).check();
    await expect(page.getByTestId("map-card")).toHaveCount(1);
    await photo(page, "filtri", false);
    await filters.getByRole("button", { name: "Togli i filtri" }).click();
    await expect(page.getByTestId("map-card")).toHaveCount(7);
    await page.keyboard.press("Escape");

    const box = page.getByTestId("map-box").filter({ hasText: "Sinistri" });
    const before = await box.getAttribute("data-pos");
    const title = (await box.locator("text").boundingBox())!;
    await page.mouse.move(title.x + 10, title.y + 8);
    await page.mouse.down();
    await page.mouse.move(title.x + 90, title.y + 60, { steps: 5 });
    await page.mouse.up();
    await expect(box).not.toHaveAttribute("data-pos", before!);
    await page.reload();
    await expect(box).toBeVisible();
    await expect(box).not.toHaveAttribute("data-pos", before!);
    await page.getByTestId("map-more").locator("summary").click();
    await page.getByRole("button", { name: "Rimetti in ordine i riquadri" }).click();
    await expect(box).toHaveAttribute("data-pos", before!);
  });

  test("Con la tastiera si sceglie una scheda; la rete completa resta a un clic", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto("/architecture");
    await card(page, "Portale dei periti").focus();
    await page.keyboard.press("Enter");
    await expect(panel(page)).toContainText("Nessuno ha ancora scritto che cosa fa");
    await page.getByTestId("map-more").locator("summary").click();
    await page.getByRole("link", { name: "Rete completa" }).click();
    await expect(page.getByLabel("Etichette sempre")).toBeVisible();
    await page.getByRole("link", { name: "Torna alla mappa per asset logico" }).click();
    await expect(page.getByTestId("landscape")).toBeVisible();
  });
});
