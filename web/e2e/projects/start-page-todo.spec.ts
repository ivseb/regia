// Verifica per compiti, «Partenza e Da fare»: chi ha una vista per la sua attività parte dalla pagina iniziale
// (interface/home-charts.spec.ts), gli altri da «Da fare», il proprio lavoro. «Per Regia sei» dice il ruolo vero con il suo primo passo,
// e il lavoro che aspetta la persona è in «Da fare» con il pulsante che porta dove si fa: il rischio
// appena segnalato per il risk manager, le sedute per segretario e presidente, l'epic nato dal work
// package per il team lead.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, openWhoYouAre, call, login, memberId, showAllTodo, newRequest, PASSWORD, uniq } from "../fixtures";

const NAV = "Navigazione principale";

/** Accesso dal modulo, come una persona: si parte da «/». */
async function enters(page: Page, who: string) {
  await page.goto("/");
  await page.getByLabel("Email").fill(`${who}@demo.test`);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Accedi", exact: true }).click();
}

test("il risk manager entra, parte da «Da fare» e trova il rischio appena segnalato da valutare", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Una sviluppatrice segnala un rischio: titolare e trattamento li decide il risk manager.
  const dev = await apiAs(playwright, baseURL!, "dev");
  const title = uniq("Certificato del portale in scadenza");
  const risk = await call<{ key: string }>(dev.req, "POST", "/api/v1/risks", {
    title,
    description: "Il certificato scade tra due settimane.",
    category: "Sicurezza",
  });
  await dev.req.dispose();

  await enters(page, "rischi");
  await expect(page).toHaveURL(/\/todo$/);
  const chi = await openWhoYouAre(page);
  await expect(chi.locator('[data-profile="risk"]')).toContainText("Risk manager.");
  await expect(chi.locator('[data-profile="assurance"]')).toHaveCount(0);
  await expect(
    chi.locator('[data-profile="risk"]').getByRole("link", { name: "Apri il registro dei rischi" }),
  ).toHaveAttribute("href", "/risks");

  const sec = page.getByRole("region", { name: /^Rischi da valutare o da trattare/ });
  // La sezione mostra le prime voci: con altri rischi già aperti quello nuovo può stare oltre.
  await expect(sec).toBeVisible();
  const all = sec.getByRole("button", { name: /^Mostra tutte/ });
  if (await all.isVisible()) await all.click();
  const card = sec.getByRole("listitem", { name: risk.key, exact: true });
  await expect(card.getByText("Rischio da valutare")).toBeVisible();
  await expect(card.getByText(/Segnalato da Anna Moretti/)).toBeVisible();
  await card.getByRole("link", { name: "Valuta il rischio" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${risk.key}$`));
});

test("il demand manager parte dalla sua vista, chi non ne ha una da «Da fare»", async ({ page }) => {
  await enters(page, "dm");
  await expect(page).toHaveURL(/\/home$/);
  await expect(page.getByRole("heading", { level: 2, name: /in breve$/i })).toBeVisible();
  await page.context().clearCookies();
  await enters(page, "dev");
  await expect(page).toHaveURL(/\/todo$/);
  // Il timer di «Oggi» non si confonde con il passaggio di fase.
  const oggi = page.getByRole("region", { name: "Il tuo lavoro di oggi" });
  if ((await oggi.getByRole("button", { name: /^Avvia il timer su/ }).count()) > 0)
    await expect(oggi.getByRole("button", { name: /^Avvia il timer su/ }).first()).toHaveText("Avvia il timer");
});

test("ogni ruolo specialistico ha il suo primo passo, e «Rischi e conformità» apre la sua scheda", async ({ page }) => {
  const casi: [string, string, string, string][] = [
    ["conformita", "compliance", "Apri la conformità", "/compliance"],
    ["dpo", "dpo", "Apri la privacy", "/privacy"],
    ["arch", "architect", "Apri l'architettura", "/architecture"],
  ];
  for (const [who, profile, link, href] of casi) {
    await page.context().clearCookies();
    await login(page, who);
    await page.goto("/todo");
    await showAllTodo(page);
    await openWhoYouAre(page);
    const row = page.getByTestId("chi-sei").locator(`[data-profile="${profile}"]`);
    await expect(row.getByRole("link", { name: link })).toHaveAttribute("href", href);
    // Non è più «Sicurezza e conformità» per tutti.
    await expect(page.getByTestId("chi-sei")).not.toContainText("Sicurezza e conformità");
  }
  // Il compliance officer e il DPO aprono «Rischi e conformità» sulla loro scheda, non sui rischi.
  for (const [who, href] of [
    ["conformita", "/compliance"],
    ["dpo", "/privacy"],
  ]) {
    await page.context().clearCookies();
    await login(page, who);
    await page.goto("/todo");
    await showAllTodo(page);
    await expect(
      page.getByRole("navigation", { name: NAV }).getByRole("link", { name: "Rischi e conformità", exact: true }),
    ).toHaveAttribute("href", href);
  }
});

test("sedute: il segretario scrive il verbale, il presidente lo approva, e il menu ha «Organi e sedute»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const pmo = await apiAs(playwright, baseURL!, "pmo");
  const bodies = await call<{ items: { id: string; kind: string; name: string }[] }>(
    pmo.req,
    "GET",
    "/api/v1/governance/bodies",
  );
  const body = bodies.items.find((b) => b.kind === "investment_committee")!;
  const svolta = uniq("Seduta straordinaria");
  const ieri = new Date(Date.now() - 86_400_000).toISOString();
  const m = await call<{ id: string }>(pmo.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: svolta,
    scheduled_at: ieri,
    propose: false,
  });
  await call(pmo.req, "POST", `/api/v1/governance/meetings/${m.id}/status`, { status: "convened" });
  await call(pmo.req, "POST", `/api/v1/governance/meetings/${m.id}/status`, { status: "held" });
  const futura = uniq("Seduta di pianificazione");
  const tra = new Date(Date.now() + 2 * 86_400_000).toISOString(); // entro 3 giorni: le finestre lontane e vuote restano fuori da «Da fare»
  const f = await call<{ id: string }>(pmo.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: futura,
    scheduled_at: tra,
    propose: false,
  });
  await pmo.req.dispose();

  // Il segretario (Davide Costa): il ruolo, la voce di menu, l'ordine del giorno e il verbale da scrivere.
  await login(page, "pmo");
  await page.goto("/todo");
  await showAllTodo(page);
  await openWhoYouAre(page);
  await expect(page.getByTestId("chi-sei").locator('[data-profile="committee"]')).toContainText(
    `Segretario di «${body.name}»`,
  );
  const nav = page.getByRole("navigation", { name: NAV });
  await expect(nav.getByRole("link", { name: "Organi e sedute", exact: true })).toHaveAttribute("href", "/governance");
  const sedute = page.getByRole("region", { name: /^Sedute/ });
  await expect(
    sedute
      .getByRole("listitem", { name: futura, exact: true })
      .getByRole("link", { name: "Prepara l'ordine del giorno" }),
  ).toHaveAttribute("href", `/governance/meetings/${f.id}`);
  const card = sedute.getByRole("listitem", { name: svolta, exact: true });
  await expect(card.getByText("Verbale da scrivere")).toBeVisible();
  await card.getByRole("link", { name: "Scrivi il verbale" }).click();
  await expect(page).toHaveURL(new RegExp(`/governance/meetings/${m.id}$`));
  await expect(nav.getByRole("link", { name: "Organi e sedute", exact: true })).toHaveAttribute("aria-current", "page");

  // Il presidente (l'amministratore) ha il verbale da approvare.
  await page.context().clearCookies();
  await login(page, "admin");
  await page.goto("/todo");
  await showAllTodo(page);
  const voce = page.getByRole("region", { name: /^Sedute/ }).getByRole("listitem", { name: svolta, exact: true });
  await expect(voce.getByRole("link", { name: "Approva il verbale" })).toHaveAttribute(
    "href",
    `/governance/meetings/${m.id}`,
  );
});

test("il team lead accetta il work package: la conferma porta all'epic nato, che si vede nel backlog", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const lead = await memberId(req, "Paolo Riva");
  const teamName = uniq("Team prenotazioni");
  await call(req, "POST", "/api/v1/teams", { name: teamName, lead_id: lead });
  const teams = await call<{ items: { id: string; name: string; space_key: string | null }[] }>(
    req,
    "GET",
    "/api/v1/work/teams",
  );
  const team = teams.items.find((x) => x.name === teamName)!;
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Prenotazioni"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<{ id: string; key: string }>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: uniq("Agenda online"),
    delivery_mode: "agile",
    team_id: team.id,
    estimate_effort_days: 5,
  });
  await call(req, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Proposto" });
  await req.dispose();

  await login(page, "lead");
  await page.goto("/todo");
  await showAllTodo(page);
  const card = page.getByRole("region", { name: /^Progetti/ }).getByRole("listitem", { name: wp.key, exact: true });
  await card.getByRole("button", { name: "Accetta il work package", exact: true }).click();
  const fatto = page.getByTestId("dafare-fatto");
  await expect(fatto).toContainText(new RegExp(`È nato l'epic [A-Z][A-Z0-9]*-\\d+ sulla board ${teamName}\\.`));
  const epicKey = /epic ([A-Z][A-Z0-9]*-\d+)/.exec((await fatto.textContent()) ?? "")![1];
  await fatto.getByRole("link", { name: "Aggiungi le story" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${epicKey}$`));
  await expect(page.getByLabel("Aggiungi story")).toBeVisible();

  // Nel backlog del team l'epic senza story si vede, con il passo successivo.
  await page.goto(`/delivery/backlog?space=${team.space_key}`);
  const emptyOnes = page.getByTestId("epic-senza-story");
  await expect(emptyOnes.getByRole("link", { name: epicKey, exact: true })).toBeVisible();
  await expect(emptyOnes.getByRole("link", { name: `Aggiungi le story a ${epicKey}` })).toBeVisible();
});

test("la conferma di «Prendi in carico» porta alla richiesta", async ({ page, playwright, baseURL }) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(rq.req, uniq("Rubrica dei fornitori"));
  await rq.req.dispose();
  await login(page, "dm");
  await page.goto("/todo");
  await showAllTodo(page);
  const card = page.getByRole("listitem", { name: key, exact: true });
  await card.getByRole("button", { name: "Prendi in carico", exact: true }).click();
  await page
    .getByTestId("dafare-fatto")
    .getByRole("link", { name: `Apri ${key}` })
    .click();
  await expect(page).toHaveURL(new RegExp(`/e/${key}$`));
});
