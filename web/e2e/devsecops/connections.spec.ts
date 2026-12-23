// I collegamenti delle pipeline (pages/connections): la guida in quattro passi si accorge da sola di ciò che arriva,
// la chiave vale per una sola applicazione, e la salute dice che cosa manca.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

const FORMAT = "regia.devsecops/v1";

test("la guida collega un'applicazione, aspetta i dati e la chiave si toglie", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(90_000);
  const [mine, other] = [uniq("Sportello"), uniq("Magazzino")];
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const make = (name: string) =>
    call<{ id: string; key: string }>(req, "POST", "/api/v1/architecture/applications", {
      name,
      criticality: "high",
    });
  const app = await make(mine);
  const second = await make(other);
  await login(page, "admin");

  // --- L'elenco dice che non è mai stata collegata, e porta alla guida già sull'applicazione.
  await page.goto("/settings/links?state=never");
  await page.getByTestId("salute-collegamenti").getByRole("searchbox").fill(mine);
  const row = page.getByTestId(`collegamento-${app.key}`);
  await expect(row).toContainText("Non è mai arrivato niente");
  await row.getByRole("button", { name: "Collega" }).click();
  await expect(page.getByTestId("passo-3")).toBeVisible();
  await expect(page.getByTestId("passo-4")).toHaveCount(0);

  // --- La chiave compare una volta sola, mai dentro le righe.
  await page.getByRole("button", { name: "GitLab CI" }).click();
  const name = await page.getByLabel("Nome del servizio").inputValue();
  await page.getByRole("button", { name: "Crea la chiave" }).click();
  await expect(page.getByText("Copia la chiave adesso")).toBeVisible();
  const key = await page.getByText(/^myk_/).first().innerText();
  await page.getByLabel("Su che cosa gira").fill("OpenShift Milano");
  await scegli(page.getByRole("combobox", { name: "Chi la raggiunge" }), { value: "internal" });
  const lines = page.getByTestId("righe-rilascio");
  await expect(lines).toContainText("--platform OpenShift-Milano --exposure internal");
  await expect(page.getByTestId("righe-analisi")).toContainText(name);
  expect(await page.locator("pre").allInnerTexts()).not.toContainEqual(expect.stringContaining(key));

  // --- La pagina si accorge da sola di ogni invio.
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${key}` } });
  const at = () => new Date().toISOString();
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: FORMAT,
    service: { name },
    version: "1.0.0",
    scanner: "grype",
    scanned_at: at(),
    vulnerabilities: [],
  });
  await expect(page.getByTestId("arrivo-scans")).toHaveAttribute("data-state", "arrived", { timeout: 15_000 });
  await expect(page.getByTestId("arrivo-deploys")).toHaveAttribute("data-state", "waiting");
  const deploy = { format: FORMAT, service: { name }, version: "1.0.0", environment: "prod", status: "succeeded" };
  await call(ci, "POST", "/api/v1/devsecops/deployments", {
    ...deploy,
    at: at(),
    platform: "OpenShift-Milano",
    exposure: "internal",
  });
  await expect(page.getByText("Fatto: arriva tutto. L'applicazione è collegata.")).toBeVisible({ timeout: 15_000 });

  // --- La stessa chiave non scrive per un'altra applicazione e non legge.
  const wrong = await ci.post("/api/v1/devsecops/deployments", {
    data: { ...deploy, at: at(), service: { name: uniq("altro"), application: second.key } },
  });
  expect(wrong.status()).toBe(422);
  expect((await ci.get("/api/v1/devsecops/connections")).status()).toBe(403);

  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);

  // --- Ora è fra quelle che mandano tutto; tolta la chiave, non si scrive più.
  await page.getByText("Una chiave valida").click();
  await page.getByRole("button", { name: "Togli", exact: true }).click();
  await page.getByRole("button", { name: /Togli: chi la usa/ }).click();
  await expect(page.getByRole("button", { name: "Crea la chiave" })).toBeVisible();
  expect((await ci.post("/api/v1/devsecops/deployments", { data: { ...deploy, at: at() } })).status()).toBe(401);
  await page.getByRole("button", { name: "Torna all'elenco" }).click();
  await page.getByRole("button", { name: /mandano tutto|manda tutto/ }).click();
  await page.getByTestId("salute-collegamenti").getByRole("searchbox").fill(mine);
  await expect(page.getByTestId(`collegamento-${app.key}`)).toBeVisible();
  // --- Un collegamento con il codice al posto dell'identificativo mostra comunque il nome.
  await page.goto(`/settings/links?app=${app.key}`);
  await expect(page.getByTestId("passo-1").getByRole("combobox")).toContainText(mine);
  await ci.dispose();
});
