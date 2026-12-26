// La mappa di Architettura: asset logici con le loro applicazioni, che cosa dice di ognuna, chi risente di un fermo,
// la ricerca e i filtri. Un'organizzazione nuova con un catalogo piccolo e completo; le schermate vanno in
// test-results/schermate/landscape/.
import { test, expect, type Page } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";
import { seedCatalog } from "./catalogSeed";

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
    const made = await seedCatalog(playwright, baseURL!, "landscape", "Org mappa");
    TENANT = made.tenant;
    Object.assign(ids, made.ids);
    Object.assign(keys, made.keys);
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

  test("La criticità ha i nomi scelti dall'azienda anche in legenda e nei filtri", async ({ page }) => {
    await login(page, "admin", TENANT);
    const items = [{ value: "critical", label: "Vitale" }];
    await page.route("**/architecture/criticality-labels", (r) => r.fulfill({ json: { items } }));
    await page.goto("/architecture");
    const map = page.getByTestId("landscape");
    await expect(map.getByRole("listitem").filter({ hasText: "Vitale" })).toBeVisible();
    await expect(map.getByRole("listitem").filter({ hasText: "critica" })).toHaveCount(0);
    await page.goto("/architecture?tab=applications");
    await expect(page.getByRole("button", { name: /con criticità «Vitale»/ })).toBeVisible();
  });

  test("Un asset logico dice da che cosa è composto; un servizio esterno chi lo usa", async ({ page }) => {
    await login(page, "admin", TENANT);
    await page.goto(`/architecture/map?node=${keys.CANALI}`);
    await expect(panel(page)).toContainText("Lo compongono 3 applicazioni");
    await expect(panel(page)).toContainText("in comune con altri asset");
    // I servizi esterni arrivano con una lettura a parte: si cercano quando sono sulla mappa.
    await expect(page.getByRole("button", { name: "Servizio esterno Invio degli SMS" })).toBeVisible();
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
