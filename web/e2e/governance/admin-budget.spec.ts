// Chi amministra l'organizzazione approva da sé il budget che ha chiesto, e trova il comando lì dove si trova:
// in Finanza appena inviato, sulla richiesta e in «Da fare». È d'ufficio: serve la motivazione e resta scritto.
// Per chi non amministra la separazione resta: vede chi decide e non ha comandi.
import { test, expect, type Page } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, showAllTodo, newRequest, uniq } from "../fixtures";

test.use({ viewport: { width: 1440, height: 900 } });
type Api = Parameters<typeof call>[0];

/** Una richiesta dell'amministratore già stimata: qui lui è chi chiede e, se `sponsor`, anche l'unico che approva. */
async function richiesta(req: Api, titolo: string, sponsor?: string | null) {
  const r = await newRequest(
    req,
    uniq(titolo),
    sponsor === undefined ? {} : { extra: { sponsor_id: sponsor ?? undefined } },
  );
  await advance(req, r.id, "Triage", "Valutazione");
  await call(req, "PATCH", `/api/v1/demand/requests/${r.id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  return r;
}

async function askBudget(page: Page, key: string) {
  await page.goto(`/finance?request=${key}`);
  await page.getByRole("button", { name: "Crea e invia in approvazione" }).click();
}

const stato = async (req: Api, key: string) =>
  (await call<{ items: { status: string }[] }>(req, "GET", `/api/v1/finance/budgets?element=${key}&all=1`)).items.map(
    (b) => b.status,
  );

test("l'amministratore chiede il budget e lo approva da Finanza, anche se chi decide è un altro", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { key } = await richiesta(req, "Budget chiesto dall'amministratore");
  await login(page, "admin");
  await askBudget(page, key);
  const chi = page.getByTestId("budget-chi-decide");
  await expect(chi).toContainText("decide Marta Ferri (Sponsor)");
  await expect(chi.getByTestId("passo-d-ufficio")).toBeVisible();

  // Chi gestisce la finanza vede chi decide, ma non i pulsanti per decidere.
  const altra = await page.context().browser()!.newContext({ baseURL: baseURL! });
  const p2 = await altra.newPage();
  await login(p2, "finanza");
  await p2.goto(`/finance?request=${key}`);
  await expect(p2.getByTestId("budget-chi-decide")).toContainText("decide Marta Ferri (Sponsor)");
  // Può ritirare la richiesta, non deciderla.
  const comandi = p2.getByTestId("budget-chi-decide").getByRole("button");
  await expect(comandi).toHaveText(["Ritira la richiesta di approvazione"]);
  await altra.close();

  // Sulla scheda della richiesta, in cima, la stessa cosa: chi si aspetta e il comando.
  await page.goto(`/e/${key}`);
  const avviso = page.getByTestId("approvazione-di-altri");
  await expect(avviso).toContainText("aspetta Sponsor · Marta Ferri");
  await avviso
    .getByRole("button", { name: "Decidi d'ufficio" })
    .or(avviso.getByRole("link", { name: "Decidi d'ufficio" }))
    .click();
  await expect(page.getByRole("button", { name: "Approva d'ufficio" }).first()).toBeVisible();

  // Da Finanza si decide, con il perché. Anche sul telefono.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.goto(`/finance?request=${key}`);
  await chi.getByRole("button", { name: "Approva d'ufficio" }).click();
  await expectNoHorizontalScroll(page);
  const motivo = uniq("Lo sponsor è assente fino a fine mese");
  await chi.getByLabel(/^Perché decidi d'ufficio/).fill(motivo);
  await chi.getByRole("button", { name: /^Conferma/ }).click();
  await expect(page.getByTestId("budget-chi-decide")).toHaveCount(0);
  await expect.poll(() => stato(req, key)).toContain("approved");
  expect(JSON.stringify(await call(req, "GET", `/api/v1/elements/${key}`))).toContain(motivo);
  await req.dispose();
});

test("l'amministratore è chi chiede e l'unico che approva: il budget è in «Da fare» e lo approva lì", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin");
  const { key } = await richiesta(req, "Budget di cui decide chi lo chiede", me.active_tenant!.member_id);
  await login(page, "admin");
  await askBudget(page, key);
  await expect(page.getByTestId("passo-d-ufficio")).toContainText("L'approvazione l'hai chiesta tu");

  await page.goto("/todo");
  await showAllTodo(page);
  const voce = page
    .locator("li, article")
    .filter({ hasText: key })
    .filter({ has: page.getByRole("button", { name: "Approva d'ufficio" }) })
    .last();
  await expect(voce).toContainText("L'hai chiesta tu: la decidi d'ufficio, con una motivazione");
  await voce.getByRole("button", { name: "Approva d'ufficio" }).click();
  await voce.getByLabel("Perché decidi d'ufficio (resta nella storia)").fill("Sono anche lo sponsor della richiesta");
  await voce.getByRole("button", { name: "Invia", exact: true }).click();
  await expect.poll(() => stato(req, key)).toContain("approved");
  await req.dispose();
});

test("manca lo sponsor: «Crea e invia» lo dice e porta ad assegnarlo", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { key } = await newRequest(req, uniq("Budget senza sponsor"), {
    send: false,
    extra: { sponsor_id: undefined },
  });
  await login(page, "admin");
  await page.goto(`/finance?request=${key}`);
  await page
    .getByTestId("nuovo-budget")
    .getByLabel(/^Importo/i)
    .fill("1000");
  await page.getByRole("button", { name: "Crea e invia in approvazione" }).click();
  await expect(page.getByRole("alert")).toContainText("manca «Sponsor»");
  // Con una rete lenta i ruoli arrivano dopo qualche secondo: la sezione si apre lo stesso su quello da assegnare.
  await page.route(`**/elements/${key}/roles`, async (route) => {
    await new Promise((done) => setTimeout(done, 4000));
    await route.continue();
  });
  await page.getByTestId("assegna-ruolo").click();
  await expect(page).toHaveURL(new RegExp(`/e/${key}`));
  await expect(page.getByTestId("persone-e-ruoli").locator('[data-role="sponsor"]')).toBeVisible();
  await req.dispose();
});
