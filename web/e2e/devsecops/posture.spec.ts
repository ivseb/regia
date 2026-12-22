// Sicurezza in sintesi (pages/posture): le righe di chi decide, la ricerca di un componente, il report con gli stessi
// filtri, e i livelli pronti delle regole (senza salvarli: le regole valgono per tutta l'organizzazione di prova).
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("sicurezza in sintesi: righe, dove si usa un componente, report e livelli", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const code = `PS${tag}`;
  const name = uniq("Preventivi web");
  // Più applicazioni di quante l'elenco ne mostri all'inizio: la nostra si trova cercandola.
  const others = Array.from({ length: 11 }, (_, i) => `${code}X${i};Archivio ${tag} ${i};alta`);
  const library = `lib-${tag.toLowerCase()}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: ["codice;nome;criticita", `${code};${name};alta`, ...others].join("\n") + "\n",
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: `preventivi-${tag.toLowerCase()}`, repository: `shop/${code}`, application: code };
  const at = new Date(Date.now() - 86_400_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at,
  });
  await call(ci, "POST", "/api/v1/devsecops/sboms", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    document: {
      bomFormat: "CycloneDX",
      specVersion: "1.5",
      components: [{ type: "library", name: library, version: "3.2.1", purl: `pkg:npm/${library}@3.2.1` }],
    },
  });
  await ci.dispose();
  await login(page, "admin");

  await test.step("la riga dei controlli mancanti si apre e dice che cosa manca", async () => {
    await page.goto("/devsecops/posture");
    const row = page.getByTestId("posture-coverage");
    await row.getByRole("button", { name: "Vedi quali" }).click();
    await expect(page).toHaveURL(/open=coverage/);
    await expect(row.getByRole("listitem")).toHaveCount(10);
    await row.getByRole("button", { name: "Mostra altre" }).click();
    await expect(row.getByRole("listitem").nth(10)).toBeVisible();
    await row.getByRole("searchbox", { name: "Cerca un'applicazione" }).fill(name);
    await expect(row.getByRole("listitem")).toHaveCount(1);
    const item = row.getByRole("listitem").filter({ hasText: name });
    await expect(item).toContainText("Nessuno ha mai cercato password nel codice.");
    await expect(item).toContainText("nessuno ne risponde");
  });

  await test.step("dove si usa un componente", async () => {
    await page.getByRole("button", { name: "Dove usiamo…" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel("Nome del componente").fill(library);
    await dialog.getByRole("button", { name: "Cerca" }).click();
    await expect(dialog.getByText("Lo usa 1 applicazione")).toBeVisible();
    await expect(dialog.getByRole("link", { name })).toBeVisible();
    await dialog.getByRole("button", { name: "Chiudi" }).click();
  });

  await test.step("il report ripete i filtri e si apre come foglio di calcolo", async () => {
    await page.getByRole("button", { name: "Crea report" }).click();
    const report = page.getByTestId("posture-report");
    await expect(report).toContainText("solo applicazioni importanti");
    await expect(report.getByRole("table").first()).toContainText("Applicazioni");
    const [file] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("button", { name: "Foglio di calcolo" }).click(),
    ]);
    expect(file.suggestedFilename()).toBe("sicurezza-in-sintesi.csv");
  });

  await test.step("un livello pronto riempie le regole e finché non si salva non vale", async () => {
    await page.goto("/settings/vulnerabilities");
    const levels = page.getByTestId("vuln-levels");
    const strict = levels.getByRole("button", { name: /^Prudente/ });
    await strict.click();
    await expect(strict).toHaveAttribute("aria-pressed", "true");
    await expect(levels.getByLabel("Problemi già usati in attacchi: correggere entro")).toHaveValue("2");
    await page.getByRole("button", { name: "Annulla le modifiche" }).click();
    await expect(strict).toHaveAttribute("aria-pressed", "false");
  });
});
