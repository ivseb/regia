// Configurazione → Politica della pipeline → Aderenza, senza politica: la guida dice a cosa serve la pagina, la tabella dà il colpo
// d'occhio (una riga per servizio, una colonna per famiglia di controlli) e i nomi dei job, a
// decine, stanno in elenchi richiudibili con le varianti riunite. I dati sono simulati sulla
// forma di un portafoglio vero (job di GitHub Actions con matrici).
import { test, expect, type Page } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";

const FAMS = ["build", "test", "quality", "vuln", "sbom", "deploy", "updates"];
const at = new Date(Date.now() - 3 * 3600_000).toISOString();
const check = (name: string, family: string, outcome = "passed", group = name.replace(/\s*\([^()]*\)\s*$/, "")) => ({
  name,
  family,
  group,
  mode: "warn",
  outcome,
  at,
  runs: 3,
});
const fam = (o: Record<string, [string, number, boolean?]>) =>
  FAMS.map((key) => ({ key, outcome: o[key]?.[0] ?? "", checks: o[key]?.[1] ?? 0, artifact: o[key]?.[2] }));
const art = (version: string, detail: string) => ({ at, version, detail });

const regia = {
  id: "s1",
  name: "regia",
  repository: "acme/regia",
  application_key: null,
  application: null,
  runs: 80,
  last_run: { at, commit: "abc", verdict: "failed", url: "https://ci.example.test/run/1" },
  checks: [
    check("build", "build"),
    check("frontend", "other"),
    check("e2e (1/4)", "test"),
    check("e2e (2/4)", "test", "failed"),
    check("e2e (3/4)", "test"),
    check("immagine docker", "build"),
    check("vulnerabilita / sbom e vulnerabilità", "vuln"),
    // Nomi veri e lunghi, da un portafoglio reale: a 375 px non devono allargare la pagina.
    check("release config (goreleaser check and snapshot, docker build)", "deploy"),
    check("ui (check, test, prod and demo builds, no demo code in prod)", "test"),
    check("nuget (traffictwin.sdk, traffictwin.sdk.aspnetcore)", "deploy"),
    check("maven central (io.github.ivseb.traffictwin)", "deploy"),
    check("slsa provenance / upload-assets", "deploy"),
  ],
  vuln: art("0.1.1", "grype"),
  sbom: art("0.1.1", "cyclonedx"),
  release: art("0.1.1", "prod"),
  families: fam({
    build: ["passed", 2],
    test: ["failed", 3],
    vuln: ["passed", 1],
    sbom: ["passed", 0, true],
    deploy: ["passed", 0, true],
  }),
};
const proxy = {
  id: "s2",
  name: "smart-proxy",
  repository: "acme/smart-proxy",
  application_key: null,
  application: null,
  runs: 5,
  last_run: { at, commit: "def", verdict: "passed" },
  checks: [
    check("build", "build"),
    check("go", "other"),
    check("end-to-end (kind)", "test", "skipped"),
    check("dependabot", "updates"),
    check("helm chart", "build"),
  ],
  vuln: null,
  sbom: null,
  release: art("2.8.17", "prod"),
  families: fam({ build: ["passed", 2], test: ["skipped", 1], deploy: ["passed", 0, true], updates: ["passed", 1] }),
};
const muto = {
  id: "s3",
  name: "casa-infra",
  repository: null,
  application_key: null,
  application: null,
  runs: 0,
  last_run: null,
  checks: [],
  vuln: art("git-ff7ce93", "grype"),
  sbom: null,
  release: null,
  families: fam({ vuln: ["passed", 0, true] }),
};
const control = (name: string, family: string, services = 1, known = false) => ({
  key: name,
  name,
  services,
  block: 0,
  known,
  family,
  group: name.replace(/\s*\([^()]*\)\s*$/, ""),
});
const observed = {
  services: [regia, proxy, muto],
  controls: [
    control("Test automatici", "test", 1, true),
    control("release config (goreleaser check and snapshot, docker build)", "deploy"),
    control("ui (check, test, prod and demo builds, no demo code in prod)", "test"),
    control("nuget (traffictwin.sdk, traffictwin.sdk.aspnetcore)", "deploy"),
    control("build", "build", 2),
    control("e2e (1/4)", "test"),
    control("e2e (2/4)", "test"),
    control("e2e (3/4)", "test"),
    control("sdk-node (node 20)", "other"),
    control("sdk-node (node 22)", "other"),
    control("dependabot", "updates"),
    control("frontend", "other"),
  ],
  families: FAMS,
  silent: 1,
  silent_names: ["guess-the-word-wasm"],
  catalog: "default",
  can_configure: true,
  truncated: false,
  draft: { controls: [], classes: [], fallback: { key: "others", name: "Tutte le altre", modes: {} } },
};
const zero = { adherent: 0, partial: 0, out_of_policy: 0, not_on_pipeline: 0 };

async function apri(page: Page) {
  await page.route("**/api/v1/devsecops/adherence", (route) =>
    route.fulfill({
      json: {
        configured: false,
        version: 0,
        apps: zero,
        services: zero,
        unassigned_services: 0,
        gaps: [],
        assets: [],
        applications: [],
        truncated: false,
        observed,
      },
    }),
  );
  await login(page, "admin");
  await page.goto("/settings/devsecops/policy?tab=adherence");
  await expect(page.getByTestId("aderenza-guida")).toBeVisible();
}

test("senza politica: la guida, la tabella servizi per controlli e i dettagli chiusi", async ({ page }) => {
  await apri(page);
  const guida = page.getByTestId("aderenza-guida");
  await expect(guida).toContainText("A cosa serve questa pagina");
  await expect(guida.getByRole("listitem")).toHaveCount(3);
  await expect(guida.getByTestId("crea-politica-da-osservato")).toBeVisible();

  const tabella = page.getByTestId("aderenza-matrice");
  for (const col of [
    "Servizio",
    "Build",
    "Test",
    "Qualità del codice",
    "Vulnerabilità",
    "SBOM",
    "Rilascio e deploy",
    "Aggiornamenti",
    "Ultima esecuzione",
  ]) {
    await expect(tabella.getByRole("columnheader", { name: col, exact: true })).toBeVisible();
  }
  const righe = page.getByTestId("aderenza-matrice-riga");
  await expect(righe).toHaveCount(3);
  // regia: test fallito detto a parole, non col solo colore; smart-proxy: test saltato.
  await expect(righe.nth(0)).toContainText("fallito");
  await expect(righe.nth(1)).toContainText("saltato");
  await expect(righe.nth(2)).toContainText("nessuna in 90 giorni");

  // I nomi dei job non sono più un muro: stanno chiusi, e le varianti fanno una voce sola.
  await expect(page.getByText("sdk-node", { exact: false }).first()).toBeHidden();
  const nomi = page.getByTestId("controlli-osservati");
  await nomi.locator("summary").click();
  await expect(nomi).toContainText("3 varianti");
  await expect(nomi).toContainText("2 varianti");
  await expect(nomi.getByText("e2e (1/4)")).toHaveCount(0);
  await expect(nomi).toContainText("controllo della politica");

  const servizio = page.getByTestId("servizio-osservato").first();
  await expect(servizio.getByText("immagine docker")).toBeHidden();
  await servizio.locator("summary").click();
  await expect(servizio.getByText("immagine docker")).toBeVisible();
  await expect(servizio).toContainText("e2e (2/4)");
  await page.screenshot({ path: test.info().outputPath("aderenza-1440.png"), fullPage: true });
});

test("a 375 px una scheda per servizio, senza scorrere in orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await apri(page);
  await expect(page.getByTestId("aderenza-matrice")).toBeHidden();
  const schede = page.getByTestId("aderenza-matrice-schede").getByRole("listitem").filter({ hasText: "smart-proxy" });
  await expect(schede.first()).toContainText("Non riportati: Qualità del codice, Vulnerabilità, SBOM");
  await expectNoHorizontalScroll(page);
  await page.getByTestId("controlli-osservati").locator("summary").click();
  await page.getByTestId("servizio-osservato").first().locator("summary").click();
  await expect(page.getByTestId("aderenza-silenziosi")).toContainText("guess-the-word-wasm");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("aderenza-375.png"), fullPage: true });
});

test("a long list of applications has one search and one set of pages", async ({ page }) => {
  const applications = Array.from({ length: 25 }, (_, i) => ({
    id: `a${i}`,
    key: `ARC-${i}`,
    code: `APP${i}`,
    name: `Applicazione ${String(i).padStart(2, "0")}`,
    class: "Standard",
    supports_critical_function: false,
    status: "adherent",
    missing: [],
    services: [],
  }));
  const apps = { ...zero, adherent: 25, total: 25 };
  await page.route("**/api/v1/devsecops/adherence", (route) =>
    route.fulfill({
      json: {
        configured: true,
        version: 1,
        apps,
        services: { ...zero, total: 0 },
        unassigned_services: 0,
        gaps: [],
        assets: [],
        applications,
        truncated: false,
      },
    }),
  );
  await login(page, "admin");
  await page.goto("/settings/devsecops/policy?tab=adherence");
  await expect(page.getByText("Applicazione 00")).toBeVisible();
  await expect(page.getByTestId("page-controls")).toHaveCount(1);
  await page.getByTestId("page-controls").getByRole("button").last().click();
  await expect(page.getByText("Applicazione 24")).toBeVisible();
});
