// Guida unica «Inizia da qui» dell'amministratore e mappa d'insieme dei processi. La guida mostra
// i passi con lo stato calcolato dai dati veri, le incoerenze e porta alle pagine giuste; la mappa mostra fasi, team,
// valutazioni e approvazioni dei processi pubblicati, in sola lettura per chi non configura; da telefono è
// un elenco verticale. Il tenant «avvio» è condiviso con ondata3-avvio: qui si legge soltanto.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login } from "../fixtures";

type Mappa = { processes: { key: string; type_name: string; phases: { name: string; items: { kind: string }[] }[] }[] };

test("guida unica «Inizia da qui»: i passi dell'ex percorso ci sono, il vecchio indirizzo rimanda lì", async ({
  page,
}) => {
  await login(page, "avvio", "avvio");
  // Il vecchio indirizzo del percorso guidato porta alla guida unica.
  await page.goto("/settings/path");
  await expect(page).toHaveURL(/\/settings\/setup/);
  await expect(page.getByRole("heading", { name: "Inizia da qui", level: 1 })).toBeVisible();
  const api = await call<{ steps: { key: string }[]; done: number; total: number }>(
    page.request,
    "GET",
    "/api/v1/setup",
  );
  expect(api.steps.map((t) => t.key)).toEqual([
    "start",
    "modules",
    "people",
    "team",
    "advice",
    "bodies",
    "budget",
    "regulations",
    "code",
    "trial",
  ]);
  await page.goto("/settings/setup?tab=list");
  for (const t of api.steps) await expect(page.getByTestId(`passo-${t.key}`)).toBeVisible();
  // Un solo conteggio: lo stesso della striscia. Niente schede: la pagina è una sola.
  await expect(page.getByTestId("avvio-progress")).toContainText(`${api.done} di ${api.total}`);
  await expect(page.getByRole("tab")).toHaveCount(0);

  // La mappa dei processi resta raggiungibile dalla guida.
  await page.getByTestId("avvio-vai-mappa").click();
  await expect(page).toHaveURL(/\/process-map/);

  await page.goto("/settings/setup?tab=list");
  // I reparti ci sono già: il passo porta dove si creano i team.
  await page
    .getByTestId("passo-team")
    .getByRole("link", { name: /Divisioni e team/ })
    .click();
  await expect(page).toHaveURL(/\/time\/team/);
});

test("guida unica su organizzazione attiva: le incoerenze stanno sotto il passo che le riguarda, con il collegamento per sistemarle", async ({
  page,
}) => {
  await login(page, "admin");
  const api = await call<{ stages: { key: string; issues: { code: string; count: number }[] }[] }>(
    page.request,
    "GET",
    "/api/v1/setup/path",
  );
  await page.goto("/settings/setup");
  for (const t of api.stages) {
    // I processi di partenza vanno bene così, e i compiti scoperti li dice già il passo «Persone».
    for (const is of t.issues.filter((x) => !["starter_process", "uncovered_roles"].includes(x.code)))
      await expect(page.getByTestId(`percorso-incoerenza-${is.code}`)).toBeVisible();
  }
  // Dalla configurazione si arriva alla guida, non a una seconda.
  await page.goto("/settings");
  await expect(page.getByTestId("ingresso-percorso")).toHaveCount(0);
  await expect(page.getByTestId("ingresso-mappa")).toBeVisible();
  await page.getByTestId("ingresso-avvio").click();
  await expect(page).toHaveURL(/\/settings\/setup/);
});

test("mappa dei processi: fasi in fila con valutazioni e approvazioni agganciate; l'amministratore apre la configurazione", async ({
  page,
}) => {
  await login(page, "admin");
  const mappa = await call<Mappa>(page.request, "GET", "/api/v1/process-map");
  expect(mappa.processes.length).toBeGreaterThan(0);
  await page.goto("/process-map");
  await expect(page.getByRole("heading", { name: "Mappa dei processi", level: 1 })).toBeVisible();
  for (const p of mappa.processes) {
    const sez = page.getByTestId(`mappa-processo-${p.key}`);
    await expect(sez).toBeVisible();
    await expect(sez.locator("[data-testid^='mappa-fase-']")).toHaveCount(p.phases.length);
  }
  const conItems = mappa.processes.find((p) => p.phases.some((f) => f.items.length > 0));
  expect(conItems, "almeno un processo con elementi agganciati").toBeTruthy();
  // Clic su un elemento: si apre la pagina di configurazione.
  const voce = page.getByTestId(`mappa-processo-${conItems!.key}`).locator("[data-testid^='mappa-voce-']").first();
  await voce.click();
  await expect(page).toHaveURL(/\/processes\/|\/settings\/assessments/);
});

test("mappa dei processi: chi non configura la legge senza collegamenti di modifica", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/process-map");
  await expect(page.getByRole("heading", { name: "Mappa dei processi", level: 1 })).toBeVisible();
  await expect(page.locator("[data-testid^='mappa-processo-']").first()).toBeVisible();
  await expect(page.locator("[data-testid^='mappa-voce-'][href]")).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Configura i processi" })).toHaveCount(0);
});

test("telefono a 375 px: guida e mappa senza scorrimento orizzontale, fasi in elenco verticale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  await page.goto("/settings/setup");
  await expect(page.getByTestId("passo-team")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.goto("/process-map");
  const fasi = page.locator("[data-testid^='mappa-fasi-']").first();
  await expect(fasi).toBeVisible();
  await expectNoHorizontalScroll(page);
  const tops = await fasi
    .locator("> li")
    .evaluateAll((els) => els.slice(0, 2).map((e) => e.getBoundingClientRect().top));
  expect(tops[1], "le fasi sono una sotto l'altra").toBeGreaterThan(tops[0]);
});
