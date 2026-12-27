// Configurazione del gate e il gate nelle pagine dei rilasci:
//  - la pagina si apre sull'ambiente che blocca (non sul primo in ordine alfabetico), con le regole scritte a frasi;
//  - la regola ha un nome solo, «Change autorizzato», come nel pannello;
//  - le versioni delle regole si leggono a parole e «Torna a questa» le porta nella modifica;
//  - «Cosa cambia» dice quante applicazioni tocca; «Ultime modifiche» non mescola le decisioni della pipeline;
//  - un rilascio pianificato che il gate fermerebbe dice «Bloccato dal gate di produzione: perché».
import { test, expect } from "@playwright/test";
import { apiAs, call, login } from "../fixtures";

test.describe.configure({ mode: "serial" });

const PROD = "prod-e2e";
const ALTRO = "aaa-collaudo-e2e";
const regola = { kind: "change_approved", enabled: true, level: "block", params: { phases: [], require_change: true } };

test("la pagina del gate si apre sulla produzione, con la vista d'insieme, le versioni e «Torna a questa»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const salva = (env: string, mode: string, ore: number) =>
    call(admin.req, "PUT", `/api/v1/devsecops/gate/policies/${env}`, {
      mode,
      rules: [regola],
      override_enabled: true,
      override_hours: ore,
    });
  try {
    await salva(ALTRO, "warn", 24);
    await salva(PROD, "block", 24);
    await salva(PROD, "block", 12);

    await login(page, "admin");
    await page.goto("/settings/gate");
    // Si apre sulla produzione che blocca, non sul primo in ordine alfabetico.
    // (Se il tenant ha già una produzione con le regole che bloccano, è quella a aprirsi: in ogni caso non il collaudo che avvisa soltanto.)
    const aperta = page.getByRole("tab", { selected: true });
    await expect(aperta).toHaveCount(1);
    await expect(aperta).toContainText(/blocco/i);
    await expect(
      page.getByRole("tab", { name: new RegExp(`^${ALTRO.charAt(0).toUpperCase()}${ALTRO.slice(1)}`) }),
    ).toHaveAttribute("aria-selected", "false");
    await page.getByRole("tab", { name: /^Prod-e2e/ }).click();

    // Le regole a frasi, poi pipeline, scadenze e chi approva; un nome solo per la regola.
    const vista = page.getByTestId("gate-vista");
    await expect(vista).toContainText("Che cosa ferma un rilascio");
    const frasi = page.getByTestId("gate-frasi");
    await expect(frasi).toContainText("In Prod-e2e non si va se:");
    await expect(frasi).toContainText("manca il change; oppure il change non è autorizzato");
    await expect(frasi).toContainText("Change autorizzato");
    await expect(vista).toContainText("Controlli della pipeline, per classe di applicazione");
    await expect(vista).toContainText("Chi approva gli override");
    // «Cambia» apre quella regola nella modifica.
    const apri = page.getByTestId("gate-regola-apri-change_approved");
    await expect(apri).toHaveAttribute("aria-expanded", "false");
    await frasi.getByRole("button", { name: "Cambia la regola «Change autorizzato»" }).click();
    await expect(apri).toHaveAttribute("aria-expanded", "true");
    await expect(apri).toBeInViewport();
    await expect(page.getByText("Change approvato")).toHaveCount(0);

    // «Cosa cambia» dice anche quante applicazioni tocca.
    await page.getByRole("radio", { name: /^Avviso/ }).check();
    await expect(page.getByTestId("gate-impatto-app")).toContainText(/applicazion/);

    // Lo storico a parole, senza JSON.
    await page.getByTestId("bozza").getByRole("button", { name: "Scarta le modifiche" }).click();
    await page.getByText("Versioni delle regole").click();
    const storico = page.getByTestId("gate-storico");
    await expect(storico).toContainText("Versione 2");
    await expect(storico).toContainText("in vigore");
    await expect(storico).toContainText("Versione 1");
    await expect(storico).toContainText("al massimo 24 ore");
    await expect(storico).not.toContainText('"kind"');
    // «Torna a questa»: la versione 1 va nella modifica, da controllare e pubblicare.
    await page.getByTestId("gate-torna-v1").click();
    await expect(page.getByTestId("gate-caricata")).toContainText("versione 1");
    await expect(page.getByLabel("Ore di validità dell'override")).toHaveValue("24");
    await page.screenshot({ path: "test-results/gate-configurazione-vista.png", fullPage: true });
    await page.getByTestId("bozza").getByRole("button", { name: "Scarta le modifiche" }).click();

    // «Ultime modifiche qui»: solo le modifiche alla configurazione, non le decisioni della pipeline.
    // La pagina ne ha due: quella del gate e quella di «Chi approva gli override» (dentro «Dettagli, versioni e modifiche», chiuso: basta la prima).
    const recent = page.getByTestId("ultime-modifiche");
    // Quella del gate sta in fondo, in «gate-cronologia»; quella degli override è chiusa nei dettagli della regola.
    await expect(page.getByTestId("gate-cronologia").getByTestId("ultime-modifiche")).toBeVisible();
    for (const r of await recent.all()) await expect(r).not.toContainText("Cambiamento creato");
  } finally {
    await admin.req.fetch(`/api/v1/devsecops/gate/policies/${PROD}`, { method: "DELETE" });
    await admin.req.fetch(`/api/v1/devsecops/gate/policies/${ALTRO}`, { method: "DELETE" });
  }
});

test("ogni regola è una frase che dice tutto ciò che controlla; le spente sono dette a parte", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const r = (kind: string, params: object, level = "block", enabled = true) => ({ kind, level, enabled, params });
  try {
    await call(admin.req, "PUT", `/api/v1/devsecops/gate/policies/${PROD}`, {
      mode: "block",
      rules: [
        r("vulnerabilities", {
          severity: "critical",
          only_fixable: false,
          max: 0,
          require_report: true,
          max_age_days: 7,
        }),
        r("checks", { names: ["secrets", "test"] }),
        r(
          "window",
          { days: [1, 2, 3, 4, 5], from: "07:00", to: "20:00", timezone: "Europe/Rome", blackouts: [] },
          "warn",
        ),
        r("requirements", {}, "block", false),
      ],
      override_enabled: true,
      override_hours: 24,
    });
    await login(page, "admin");
    await page.goto("/settings/gate");
    await page.getByRole("tab", { name: /^Prod-e2e/ }).click();
    const no = page.getByTestId("gate-frasi").getByRole("region", { name: "In Prod-e2e non si va se:" });
    await expect(no.getByRole("listitem")).toHaveCount(2);
    await expect(no).toContainText("gravità critica");
    await expect(no).toContainText("7 giorni");
    await expect(no).toContainText("Segreti nel codice, Test automatici");
    const avvisi = page.getByTestId("gate-frasi").getByRole("region", { name: /si va, ma con un avviso/ });
    await expect(avvisi.getByRole("listitem")).toHaveCount(1);
    await expect(avvisi).toContainText("lunedì–venerdì, 07:00–20:00");
    await expect(page.getByTestId("gate-frasi")).toContainText(/spent.*Requisiti di progetto/i);
  } finally {
    await admin.req.fetch(`/api/v1/devsecops/gate/policies/${PROD}`, { method: "DELETE" });
  }
});

test("un ambiente con applicazioni installate e senza regole si vede, e da lì si scrivono", async ({ page }) => {
  await page.route("**/api/v1/devsecops/gate/config", async (route) => {
    const res = await route.fetch();
    const cfg = await res.json();
    await route.fulfill({
      response: res,
      json: {
        ...cfg,
        policies: cfg.policies.filter((p: { environment: string }) => p.environment !== "*"),
        apps_by_env: { "production-e2e": ["a", "b"], prod: ["a"] },
      },
    });
  });
  await login(page, "admin");
  await page.goto("/settings/gate");
  const open = page.getByTestId("gate-scoperti");
  await expect(open.getByRole("listitem")).toHaveCount(1);
  await expect(open).toContainText("production-e2e");
  await expect(open).toContainText("produzione · 2 applicazioni installate");
  await open.getByRole("button", { name: "Scrivi le regole di «production-e2e»" }).click();
  await expect(page.getByRole("tab", { selected: true })).toContainText("Production-e2e");
  // La pagina può rileggere la configurazione mentre la prova finisce.
  await page.unrouteAll({ behavior: "ignoreErrors" });
});

test("a 375 px la pagina del gate non scorre in orizzontale", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  try {
    await call(admin.req, "PUT", `/api/v1/devsecops/gate/policies/${PROD}`, {
      mode: "block",
      rules: [regola],
      override_enabled: true,
      override_hours: 24,
    });
    await login(page, "admin");
    await page.setViewportSize({ width: 375, height: 800 });
    await page.goto("/settings/gate");
    await expect(page.getByTestId("gate-vista")).toBeVisible();
    const largo = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(largo).toBeLessThanOrEqual(1);
    await page.screenshot({ path: "test-results/gate-configurazione-375.png", fullPage: true });
  } finally {
    await admin.req.fetch(`/api/v1/devsecops/gate/policies/${PROD}`, { method: "DELETE" });
  }
});

test("un rilascio pianificato fermato dal gate dice «Bloccato dal gate di produzione: perché»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const rnd = Math.random()
    .toString(36)
    .replace(/[^a-z]/g, "")
    .slice(0, 5)
    .padEnd(5, "x");
  const code = `GR${rnd}`.toUpperCase();
  try {
    await call(admin.req, "PUT", `/api/v1/devsecops/gate/policies/${PROD}`, {
      mode: "block",
      rules: [regola],
      override_enabled: true,
      override_hours: 24,
    });
    await call(admin.req, "POST", "/api/v1/architecture/applications/import", {
      csv: `codice;nome;criticita\n${code};Portale gate ${rnd};alta\n`,
    });
    const piano = await call(admin.req, "POST", "/api/v1/devsecops/release-plans", {
      version: "9.9.0",
      application: code,
      environment: PROD,
    });
    await login(page, "admin");
    await page.goto(`/releases/${piano.plan?.id ?? piano.release.id}`);
    const box = page.getByTestId("gate-bloccato");
    await expect(box).toContainText("Bloccato dal gate di produzione: perché");
    await expect(box).toContainText("Change autorizzato");
    await expect(box.getByTestId("gate-apri-regola")).toBeVisible();
    await page.screenshot({ path: "test-results/gate-rilascio-bloccato.png", fullPage: true });
    // Con la regola in avviso il rilascio resta pianificato.
    await call(admin.req, "PUT", `/api/v1/devsecops/gate/policies/${PROD}`, {
      mode: "warn",
      rules: [regola],
      override_enabled: true,
      override_hours: 24,
    });
    await page.reload();
    await expect(page.getByTestId("gate-anteprima")).toContainText("Change autorizzato");
    await expect(page.getByTestId("gate-andato-avanti")).toHaveCount(0);
  } finally {
    await admin.req.fetch(`/api/v1/devsecops/gate/policies/${PROD}`, { method: "DELETE" });
  }
});
