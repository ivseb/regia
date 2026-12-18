// «Da fare» utile per ogni ruolo (verifica di usabilità P8, P9, P12, L14, C32): le finestre di seduta
// vuote e lontane stanno in una riga, un progetto annullato non chiede più niente, il riquadro dei ruoli
// parte chiuso e cita solo le sezioni presenti, il lavoro di oggi sta in cima.
import { test, expect } from "@playwright/test";
import {
  apiAs,
  apriGruppo,
  apriChiSei,
  call,
  expectNoHorizontalScroll,
  login,
  memberId,
  mostraTutteDaFare,
  uniq,
} from "../fixtures";

test("le finestre di seduta vuote e lontane non sono voci: una riga sola", async ({ page, playwright, baseURL }) => {
  const pmo = await apiAs(playwright, baseURL!, "pmo");
  const bodies = await call<{ items: { id: string; kind: string; name: string }[] }>(
    pmo.req,
    "GET",
    "/api/v1/governance/bodies",
  );
  const body = bodies.items.find((b) => b.kind === "investment_committee")!;
  const titolo = uniq("Finestra di febbraio");
  const tra = new Date(Date.now() + 20 * 86_400_000).toISOString();
  await call(pmo.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: titolo,
    scheduled_at: tra,
    propose: false,
  });
  await pmo.req.dispose();

  await login(page, "pmo");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const riga = page.getByTestId("finestre-quiete");
  await expect(riga).toContainText(/finestr[ae] di seduta pubblicat[ae], nessuna prenotazione\./);
  await expect(riga.getByRole("link", { name: "Apri «Organi e sedute»" })).toHaveAttribute("href", "/governance");
  await expect(page.getByRole("listitem", { name: titolo, exact: true })).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("finestre-1440.png"), fullPage: true });

  // Sul telefono ciò che non chiede niente sta in «Da sapere», chiuso.
  await page.setViewportSize({ width: 375, height: 812 });
  await apriGruppo(page, "Da sapere");
  await expect(riga).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("finestre-375.png"), fullPage: true });
});

test("un progetto annullato non chiede più di accettare i suoi work package", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const lead = await memberId(req, "Paolo Riva");
  const teamName = uniq("Team da annullare");
  await call(req, "POST", "/api/v1/teams", { name: teamName, lead_id: lead });
  const teams = await call<{ items: { id: string; name: string }[] }>(req, "GET", "/api/v1/work/teams");
  const team = teams.items.find((x) => x.name === teamName)!;
  const p = await call<{ id: string; key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Progetto annullato"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<{ id: string; key: string }>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: uniq("Pacchetto orfano"),
    delivery_mode: "agile",
    team_id: team.id,
    estimate_effort_days: 5,
  });
  await call(req, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Proposto" });

  await login(page, "lead");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const voce = page.getByRole("region", { name: /^Progetti/ }).getByRole("listitem", { name: wp.key, exact: true });
  await expect(voce).toBeVisible();

  await call(req, "POST", `/api/v1/elements/${p.id}/transitions`, { to: "Annullato", comment: "Non serve più" });
  await req.dispose();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("listitem", { name: wp.key, exact: true })).toHaveCount(0);
});

test("il riquadro dei ruoli parte chiuso e rimanda solo alle sezioni che ci sono", async ({ page }) => {
  await login(page, "sponsor");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const chiuso = page.getByTestId("chi-sei");
  await expect(chiuso).toHaveAttribute("aria-expanded", "false");
  const box = await apriChiSei(page);
  // Le decisioni arrivano da un'altra richiesta e altri spec ne creano o chiudono: si aspetta che riquadro e
  // sezione dicano la stessa cosa, invece di leggerli in due momenti diversi.
  const decisioni = page.getByRole("region", { name: /^Decisioni/ });
  await expect
    .poll(async () => {
      const testo = await box.innerText();
      return (await decisioni.count()) === 0
        ? !testo.includes("qui sotto")
        : testo.includes("Le trovi qui sotto, in «Decisioni».");
    })
    .toBe(true);
  await page.screenshot({ path: test.info().outputPath("ruoli-1440.png"), fullPage: true });
});

test("aprire i ruoli non comprime i collegamenti alle sezioni", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/da-fare");
  await apriChiSei(page);
  const links = page.getByTestId("dafare-salti");
  const first = links.getByRole("link").first();
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(first).toBeVisible();
    await expect.poll(() => links.evaluate((el) => el.clientHeight >= el.scrollHeight)).toBe(true);
    await first.click({ trial: true });
    await expectNoHorizontalScroll(page);
  }
});

test("il lavoro di oggi sta in cima, con il suo nome, e sul telefono non scorre di lato", async ({ page }) => {
  await login(page, "dev");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const oggi = page.getByRole("region", { name: "Il tuo lavoro di oggi" });
  if ((await oggi.count()) > 0) {
    // È la prima sezione dopo il riepilogo: nessun'altra sezione la precede.
    const prima = await page.locator("main section h2").first().textContent();
    expect(prima).toContain("Il tuo lavoro di oggi");
    await expect(page.getByText(/Hai (un elemento di lavoro aperto|\d+ elementi di lavoro aperti)\./)).toBeVisible();
  }
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("oggi-375.png"), fullPage: true });
});
