// Chiavi con prefisso per tipo (migrazione 0230, docs/come-funziona.md «Chiave»): un work package
// nasce WP-n e un impatto IMP-n, mentre progetto e richiesta tengono la chiave dello spazio; un
// indirizzo con la chiave di prima porta alla chiave nuova e la sostituisce nell'indirizzo, senza
// una voce in più nella cronologia. Le chiavi di prima: i work package della demo, fatti sembrare
// nati prima della numerazione per tipo da scripts/dev-demo-data.sh (regia dev chiavi-precedenti).
import { expect, test } from "@playwright/test";
import { apiAs, call, login, uniq } from "./fixtures";

type Detail = { element: { key: string; title: string }; previous_keys?: string[] };

test("un work package nasce WP-n e un impatto IMP-n; progetto e richiesta tengono la chiave dello spazio", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const project = await call<{ key: string }>(req, "POST", "/api/v1/projects", { title: uniq("Chiavi per tipo"), template: "agile", no_phases: true });
  expect(project.key).toMatch(/^PRJ-\d+$/);
  const wpTitle = uniq("Pacchetto con la sua chiave");
  const wp = await call<{ id: string; key: string }>(req, "POST", `/api/v1/projects/${project.key}/items`, {
    kind: "work_package", title: wpTitle, delivery_mode: "waterfall", start: "2031-03-01", end: "2031-04-30",
  });
  expect(wp.key).toMatch(/^WP-\d+$/);

  const app = await call<{ id: string }>(req, "POST", "/api/v1/architecture/applications", { name: uniq("Applicazione chiavi") });
  const br = await call<{ key: string }>(req, "POST", "/api/v1/demand/requests", { title: uniq("Richiesta con impatto") });
  expect(br.key).toMatch(/^DEM-\d+$/);
  const imp = await call<{ key: string }>(req, "POST", `/api/v1/demand/requests/${br.key}/impacts`, { application_id: app.id, estimate_effort_days: 3 });
  expect(imp.key).toMatch(/^IMP-\d+$/);
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/e/${wp.key}`);
  await expect(page.getByRole("heading", { name: wpTitle, level: 1 })).toBeVisible();
  await expect(page.locator("header").getByText(wp.key, { exact: true }).first()).toBeVisible();
  // Un elemento nato con il prefisso non ha chiavi di prima.
  await expect(page.getByTestId("chiavi-precedenti")).toHaveCount(0);
  await page.goto(`/e/${imp.key}`);
  await expect(page.locator("header").getByText(imp.key, { exact: true }).first()).toBeVisible();
});

test("un indirizzo con la chiave di prima porta alla chiave nuova e la sostituisce", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const wps = await call<{ items: { key: string }[] }>(req, "GET", `/api/v1/elements?q=${encodeURIComponent("tipo: work_package")}`);
  // Le altre prove creano progetti in parallelo: una chiave di prima (PRJ-n) può essere diventata la chiave
  // di un progetto vero, che ha la precedenza. Si sceglie un work package la cui chiave di prima porta ancora a lui.
  let found: Detail | undefined;
  let old = "";
  for (const it of wps.items) {
    const d = await call<Detail>(req, "GET", `/api/v1/elements/${it.key}`);
    for (const k of d.previous_keys ?? []) {
      // L'API risponde anche con la chiave di prima.
      if ((await call<Detail>(req, "GET", `/api/v1/elements/${k}`)).element.key === d.element.key) {
        found = d;
        old = k;
        break;
      }
    }
    if (found) break;
  }
  expect(found, "un work package della demo con la chiave di prima").toBeTruthy();
  const now = found!.element.key;
  expect(now).toMatch(/^WP-\d+$/);
  expect(old).toMatch(/^PRJ-\d+$/);
  await req.dispose();

  await login(page, "admin");
  await page.goto("/da-fare");
  await page.goto(`/e/${old}?scheda=attivita`);
  await expect(page).toHaveURL(new RegExp(`/e/${now}\\?scheda=attivita$`));
  await expect(page.getByRole("heading", { name: found!.element.title, level: 1 })).toBeVisible();
  await expect(page.getByTestId("chiavi-precedenti")).toContainText(`prima ${old}`);
  // Sostituito, non aggiunto: indietro si torna alla pagina di prima.
  await page.goBack();
  await expect(page).toHaveURL(/\/da-fare/);
});
