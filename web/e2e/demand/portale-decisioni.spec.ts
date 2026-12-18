// Verifica Voltaria: chi ha solo il ruolo «Richiedente» ed è sponsor decide dal portale (G8); il passo
// «Spazi» di «Inizia da qui» porta alla pagina dei team (G2); Board, Backlog e Test si aprono sul team della
// persona (F57, F78).
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync } from "node:fs";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, newRequest, uniq } from "../fixtures";

const SHOTS = process.env.E2E_SHOTS ?? "test-results/schermate/voltaria-c";

async function foto(page: Page, nome: string) {
  mkdirSync(SHOTS, { recursive: true });
  for (const [w, h, tag] of [
    [1400, 900, "1400"],
    [375, 800, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: `${SHOTS}/${nome}-${tag}.png`, fullPage: true });
  }
  await page.setViewportSize({ width: 1400, height: 900 });
}

type Overview = { fiscal_years: { id: string; status: string }[]; categories: { id: string; code: string }[] };

/** Un budget da 15.000 € inviato per l'approvazione: il primo passo tocca allo sponsor della richiesta. */
async function budgetInviato(admin: Awaited<ReturnType<typeof apiAs>>["req"], key: string) {
  const ov = await call<Overview>(admin, "GET", "/api/v1/finance/overview");
  let fy = ov.fiscal_years.find((f) => f.status === "open")?.id;
  if (!fy) {
    const year = 9000 + Math.floor(Math.random() * 900);
    fy = (
      await call<{ id: string }>(admin, "POST", "/api/v1/finance/fiscal-years", {
        name: `E2E ${year}`,
        start_date: `${year}-01-01`,
        end_date: `${year}-12-31`,
      })
    ).id;
  }
  const cons = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  const altra = (ov.categories.find((c) => c.code !== "CONS") ?? ov.categories[0]).id;
  const b = await call<{ id: string }>(admin, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy,
    note: "Budget del portale",
    lines: [
      { cost_category_id: cons, amount_cents: 1_000_000 },
      { cost_category_id: altra, amount_cents: 500_000 },
    ],
  });
  await call(admin, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  return b.id;
}

test("lo sponsor con il solo ruolo Richiedente decide un budget dal portale", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const sponsor = await memberId(admin.req, "Luca Neri"); // richiedente@demo.test: solo il ruolo Richiedente
  const { key } = await newRequest(admin.req, uniq("Rinnovo licenze"), { extra: { sponsor_id: sponsor } });
  await budgetInviato(admin.req, key);

  await login(page, "richiedente");
  const me = await call(page.request, "GET", "/api/v1/me");
  expect(me.active_tenant.permissions).not.toContain("finance.read");
  await page.goto("/portale");
  // La casa segnala subito la decisione che aspetta.
  const da = page.getByTestId("portale-da-decidere");
  await expect(da).toBeVisible();
  await expect(da.getByRole("heading", { name: "Da decidere" })).toBeVisible();
  await expect(da).toContainText(key);
  await expect(da).toContainText(/15\.000/);
  await foto(page, "portale-casa-da-decidere");

  // «Apri e decidi» porta alla richiesta, dove il riquadro dice cosa si approva e quanto.
  await da
    .getByRole("link", { name: /Apri e decidi/ })
    .first()
    .click();
  await expect(page).toHaveURL(new RegExp(`/portale/richieste/${key}$`));
  const box = page.getByTestId("portale-decisione");
  await expect(box.getByRole("heading", { name: "Tocca a te decidere" })).toBeVisible();
  await expect(box.getByTestId("decisione-cosa")).toContainText(/v1/);
  await expect(box.getByTestId("decisione-importo")).toContainText(/15\.000/);
  // Le righe del budget sono già aperte (senza il permesso della finanza).
  await expect(box.getByTestId("budget-in-decisione").getByRole("row")).toHaveCount(4); // intestazione, 2 righe, totale
  // Rinviare e respingere chiedono la nota.
  await expect(box.getByRole("button", { name: "Respingi" })).toBeDisabled();
  await expect(box.getByRole("button", { name: "Rinvia" })).toBeDisabled();
  await expect(box.getByRole("button", { name: "Approva con condizioni" })).toBeDisabled();
  await expect(box.getByRole("button", { name: "Approva", exact: true })).toBeEnabled();
  await foto(page, "portale-richiesta-decisione");

  await box.getByRole("button", { name: "Approva", exact: true }).click();
  await expect(page.getByTestId("decisione-registrata")).toContainText("Hai approvato");
  await expect(page.getByTestId("portale-decisione")).toHaveCount(0);
  const posta = await call<{ items: { element_key: string }[] }>(page.request, "GET", "/api/v1/approvals/inbox");
  expect(posta.items.some((i) => i.element_key === key)).toBe(false);
  // Tornato alla casa, non c'è più nulla da decidere per questa richiesta.
  await page.goto("/portale");
  await expect(page.getByTestId("portale-da-decidere")).toHaveCount(0);
  await admin.req.dispose();
});

test("nel portale si consulta il progetto e si firma soltanto il passo assegnato", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const sponsor = await memberId(admin.req, "Luca Neri");
  const project = await call(admin.req, "POST", "/api/v1/projects", {
    title: uniq("Firma progetto"),
    template: "mixed",
  });
  await call(admin.req, "PUT", `/api/v1/elements/${project.key}/stakeholders/sponsor`, {
    member_id: sponsor,
    reason: "Firma di fase",
  });
  const phase = await call(admin.req, "POST", `/api/v1/projects/${project.key}/phases`, {
    name: "Consegna",
    gate_enabled: true,
  });
  await login(page, "richiedente");
  await page.goto(`/e/${project.key}?scheda=piano`);
  const card = page.getByTestId("portale-firme-progetto");
  await expect(card.getByTestId("portale-progetto-nessuna-firma")).toBeVisible();
  await expect(card.getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("link", { name: /in Regia/ })).toHaveCount(0);
  await foto(page, "portale-progetto-senza-firme");
  await card.getByRole("link").click();
  await expect(page).toHaveURL(/\/portale\/?$/);

  // Dopo l'assegnazione il portale offre il dettaglio completo per chi decide.
  await call(admin.req, "POST", `/api/v1/plan-phases/${phase.id}/gate`);
  await page.reload();
  const da = page.getByTestId("portale-da-decidere");
  await da.getByRole("listitem").filter({ hasText: project.key }).getByRole("link").click();
  const box = page.getByTestId("portale-decisione");
  await expect(box.getByTestId("decisione-cosa")).toContainText("Consegna");
  await expect(page.getByRole("link", { name: /in Regia/ })).toHaveCount(0);
  await foto(page, "portale-firma-fase");
  await page.setViewportSize({ width: 375, height: 812 });
  await box.getByRole("button", { name: "Approva", exact: true }).click();
  await expect(page.getByTestId("decisione-registrata")).toContainText("Hai approvato");
  await page.goto(`/e/${project.key}?scheda=piano`);
  await expect(page.getByRole("heading", { name: /Firma progetto/ })).toBeVisible();
  await expect(box).toHaveCount(0);
  await expect(page.getByRole("link", { name: /in Regia/ })).toHaveCount(0);
  await admin.req.dispose();
});

test("lo sponsor può rinviare con una nota, dal portale", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const sponsor = await memberId(admin.req, "Luca Neri");
  const { key } = await newRequest(admin.req, uniq("Nuovo archivio"), { extra: { sponsor_id: sponsor } });
  await budgetInviato(admin.req, key);
  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  const box = page.getByTestId("portale-decisione");
  await box.getByRole("textbox", { name: /Nota o condizioni/ }).fill("Torna con i numeri del secondo semestre");
  await box.getByRole("button", { name: "Rinvia" }).click();
  await expect(page.getByTestId("decisione-registrata")).toContainText("Hai rinviato");
  await admin.req.dispose();
});

test("«Inizia da qui»: i team senza referente portano alla pagina dei team, dove si sceglie", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const nome = uniq("AAA senza referente");
  const t = await call<{ id: string }>(admin.req, "POST", "/api/v1/teams", { name: nome });
  const p = await call<{ tappe: { key: string; issues: { code: string; count: number }[] }[] }>(
    admin.req,
    "GET",
    "/api/v1/avvio/percorso",
  );
  const issue = p.tappe.find((x) => x.key === "spazi")!.issues.find((x) => x.code === "spazio_team_senza_referente");
  expect(issue?.count ?? 0).toBeGreaterThan(0);

  await login(page, "admin");
  await page.goto("/configurazione/avvio");
  const riga = page.getByTestId("percorso-incoerenza-spazio_team_senza_referente");
  await expect(riga).toContainText(/senza referente/);
  await riga.locator("xpath=..").getByRole("link", { name: "Scegli il referente del team" }).click();
  await expect(page).toHaveURL(/\/tempo\/team/);
  const selettore = page.getByTestId(`team-referente-${t.id}`);
  await expect(selettore).toBeVisible();
  await selettore.scrollIntoViewIfNeeded();
  await foto(page, "team-referente");
  await admin.req.dispose();
});

test("Board, Backlog e Test si aprono sul team della persona, e ricordano l'ultima scelta", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  // Un team vuoto che in ordine alfabetico viene prima, e uno di cui è membro un solo sviluppatore.
  await call(admin.req, "POST", "/api/v1/teams", { name: uniq("AAA vuoto") });
  const suo = await call<{ id: string }>(admin.req, "POST", "/api/v1/teams", { name: uniq("ZZZ di Marco") });
  const marco = await memberId(admin.req, "Marco Ricci");
  await call(admin.req, "PUT", `/api/v1/work/teams/${suo.id}/members`, { member_id: marco, allocation_pct: 100 });
  const dev = await apiAs(playwright, baseURL!, "dev2");
  const spazi = await call<{ items: { key: string; team: string; mine: boolean }[] }>(
    dev.req,
    "GET",
    "/api/v1/work/spaces",
  );
  const primo = spazi.items.find((s) => s.mine)!;
  expect(primo, "dev2 deve avere un team").toBeTruthy();
  expect(spazi.items[0].key, "il primo dell'elenco non è il suo").not.toBe(primo.key);

  await login(page, "dev2");
  await page.goto("/delivery/board");
  const team = page.getByRole("combobox", { name: "Team" });
  await expect(team).toHaveAttribute("data-value", primo.key);
  await page.goto("/delivery/backlog");
  await expect(page.getByRole("combobox", { name: "Team" })).toHaveAttribute("data-value", primo.key);
  // «Test»: lo stesso criterio.
  await page.goto("/test");
  await expect(page.getByRole("combobox", { name: /Spazio|Team/ }).first()).toBeVisible();
  // Una scelta vera si ricorda, e vale per le altre pagine.
  const altro = spazi.items.find((s) => s.key !== primo.key)!;
  await page.goto(`/delivery/board?spazio=${altro.key}`);
  await expect(page.getByRole("combobox", { name: "Team" })).toHaveAttribute("data-value", altro.key);
  await page.goto("/delivery/backlog");
  await expect(page.getByRole("combobox", { name: "Team" })).toHaveAttribute("data-value", altro.key);
  await admin.req.dispose();
  await dev.req.dispose();
});
