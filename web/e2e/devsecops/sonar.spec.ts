// Connettore SonarQube (sola lettura) contro il finto Sonar di sviluppo (regia dev fake-sonar,
// dati inventati): dal token alla prova di connessione, la conferma della proposta di un
// progetto, la sincronizzazione e il riquadro «Qualità del codice» nella scheda
// dell'applicazione; la regola «Qualità del codice» del gate. Le stesse pagine a 375 px non
// scorrono in orizzontale e passano axe.
import { test, expect, type Page } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { createConnection } from "node:net";
import { createRequire } from "node:module";
import { resolve } from "node:path";
import { call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import { reteFerma } from "../fixtures";

const root = resolve(import.meta.dirname, "..", "..", "..");
// Una porta per ogni server di prova (E2E_PORT 8140-8149 → 8220-8229), o E2E_SONAR_PORT.
const port = Number(process.env.E2E_SONAR_PORT || 8220 + (Number(process.env.E2E_PORT || 8140) - 8140));
const server = `http://127.0.0.1:${port}`;
const TOKEN = "squ_finto_sviluppo";
const PATH = "/configurazione/integrazioni/sonar";
const TITLE = "SonarQube";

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

function listening(): Promise<boolean> {
  return new Promise((ok) => {
    const s = createConnection({ host: "127.0.0.1", port }, () => {
      s.destroy();
      ok(true);
    });
    s.on("error", () => ok(false));
  });
}

let fake: ChildProcess | null = null;
let integration = "";
let appKey = "";

test.describe.configure({ mode: "serial" });

test.beforeAll(async () => {
  if (await listening()) throw new Error(`la porta ${port} è occupata: usa E2E_SONAR_PORT`);
  const bin = resolve(root, process.env.E2E_BIN || "bin/regia");
  fake = spawn(bin, ["dev", "fake-sonar", "--addr", `127.0.0.1:${port}`, "--token", TOKEN], {
    cwd: root,
    stdio: "ignore",
  });
  const until = Date.now() + 15_000;
  while (!(await listening())) {
    if (fake.exitCode !== null || Date.now() > until) throw new Error("il finto Sonar non è partito");
    await new Promise((r) => setTimeout(r, 150));
  }
});

test.afterAll(async () => {
  if (fake && fake.exitCode === null) {
    fake.kill("SIGTERM");
    await new Promise((r) => fake!.once("exit", r));
  }
});

test("token, prova, progetto confermato, sincronizzazione e qualità del codice dell'applicazione", async ({ page }) => {
  await login(page, "admin");
  // Un'applicazione con il nome del progetto Sonar «Catalogo prodotti»: nasce la proposta.
  const app = await call(page.request, "POST", "/api/v1/architecture/applications", { name: "Catalogo prodotti" });
  appKey = app.key || app.id;

  await page.goto(PATH);
  await expect(page.getByRole("heading", { name: TITLE, exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Nuova integrazione" }).click();
  const name = uniq("Sonar finto");
  await page.getByLabel("Nome", { exact: true }).fill(name);
  await page.getByLabel("Indirizzo di Sonar").fill(server);
  await page.getByLabel(/^Token/).fill(TOKEN);
  await expect(page.getByLabel(/^Organizzazione Sonar/)).toHaveValue("");
  await page.getByRole("button", { name: "Crea l'integrazione" }).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  integration = new URL(page.url()).searchParams.get("sel") ?? "";
  expect(integration).not.toBe("");
  // Il token non torna mai.
  await expect(page.getByText(TOKEN)).toHaveCount(0);

  // La prova legge il token, l'elenco dei progetti e i primi quality gate.
  await page.getByRole("button", { name: "Prova la connessione" }).click();
  await expect(page.getByText(/Connessione riuscita/)).toBeVisible();
  const tested = page.getByRole("list", { name: "Progetti letti dalla prova" });
  await expect(
    tested.getByRole("listitem").filter({ hasText: "Ordini web" }).getByText("gate non superato"),
  ).toBeVisible();
  await expect(
    tested.getByRole("listitem").filter({ hasText: "Catalogo prodotti" }).getByText("gate superato"),
  ).toBeVisible();

  // Progetti: la proposta per nome, confermata.
  await page.getByRole("tab", { name: "Progetti", exact: true }).click();
  await page.getByRole("button", { name: "Leggi i progetti da Sonar" }).click();
  const proj = page.getByRole("listitem").filter({ hasText: "acme_catalogo-prodotti" });
  await expect(proj.getByText(/Proposta: Catalogo prodotti/)).toBeVisible();
  await proj.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(proj.getByText(/Associato a Catalogo prodotti/)).toBeVisible();

  // Sincronizzazione: legge il quality gate del progetto associato.
  await page.getByRole("tab", { name: "Sincronizzazioni" }).click();
  await page.getByRole("button", { name: "Sincronizza adesso" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "a mano" }).getByText("riuscita").first()).toBeVisible({
    timeout: 30_000,
  });

  // Scheda dell'applicazione: riquadro «Qualità del codice».
  await page.goto(`/e/${appKey}?scheda=produzione`);
  const box = page.getByRole("region", { name: "Qualità del codice" });
  await expect(box).toBeVisible();
  const row = box.getByTestId("qualita-progetto").filter({ hasText: "Catalogo prodotti" });
  await expect(row.getByText("gate superato")).toBeVisible();
  await expect(row.getByText("84,2%")).toBeVisible();
  await expect(row.getByRole("link", { name: "Apri in Sonar" })).toHaveAttribute(
    "href",
    `${server}/dashboard?id=acme_catalogo-prodotti`,
  );
});

test("a 375 px non scorre in orizzontale e passa axe", async ({ page }) => {
  test.skip(!integration, "serve l'integrazione del test precedente");
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  for (const search of [`tab=integrazioni&sel=${integration}`, "tab=progetti", "tab=sincronizzazioni"]) {
    await page.goto(`${PATH}?${search}&integrazione=${integration}`);
    await expect(page.getByRole("heading", { name: TITLE, exact: true })).toBeVisible();
    await reteFerma(page);
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);
  }
  await page.goto(`/e/${appKey}?scheda=produzione`);
  await expect(page.getByRole("region", { name: "Qualità del codice" })).toBeVisible();
  await expectNoHorizontalScroll(page);
  expect(await seriousA11y(page)).toEqual([]);
});

test("gate di rilascio: la regola «Qualità del codice» si aggiunge con i valori predefiniti", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/configurazione/gate");
  const bozza = page.getByRole("region", { name: "Bozza e pubblicazione" });
  await expect(bozza).toBeVisible();
  const add = page.getByRole("button", { name: "Qualità del codice", exact: true });
  if ((await add.count()) === 0) test.skip(true, "la regola c'è già nell'ambiente mostrato");
  await add.first().click();
  await expect(page.getByLabel("Analisi al massimo di giorni fa")).toHaveValue("0");
  await expect(page.getByLabel("Senza progetti Sonar letti il gate non passa")).not.toBeChecked();
  await expect(bozza).toContainText(/modific[ah]e? non salvat[ae]/);
  await bozza.getByRole("button", { name: "Scarta le modifiche" }).click();
  await expect(bozza).toContainText("Nessuna modifica");
});
