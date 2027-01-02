// Pannello di un elemento (Configurazione → Come funzionano gli elementi): percorso, dati e legami si
// cambiano nello stesso punto e valgono insieme. Ogni prova lavora in un'organizzazione propria.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";
import { addPerson } from "../sdlc-regulated-helpers";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

type Play = Parameters<typeof apiAs>[0];

async function ownOrg(playwright: Play, baseURL: string): Promise<{ slug: string; req: APIRequestContext }> {
  const root = await apiAs(playwright, baseURL, "admin");
  const slug = `pan-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(root.req, "Org pannello " + slug, slug);
  await root.req.dispose();
  const { req } = await apiAs(playwright, baseURL, "admin", slug);
  return { slug, req };
}

async function seriousIssues(page: Page): Promise<string[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document.querySelector("main") ?? document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; nodes: { target: string[] }[] }) => `${v.id}: ${v.nodes[0].target}`);
  });
}

const bar = (page: Page) => page.getByTestId("barra-modifiche");
const phase = (page: Page, name: string) => page.getByTestId("fase").filter({ hasText: name });
const arrow = (page: Page, from: string, to: string) =>
  page.getByRole("button", { name: new RegExp(`^Da ${from} a ${to}:`) });
const tab = (page: Page, name: string) =>
  page.getByRole("group", { name: "Viste" }).getByRole("button", { name: new RegExp("^" + name) });

test("percorso e dati: una fase nuova, un dato obbligatorio lì e la rinomina valgono insieme", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  await call(req, "POST", "/api/v1/teams", { name: "Web" });
  const made = await call(req, "POST", "/api/v1/work/spaces/WEB/items", { type: "epic", title: "Epic di prima" });
  const old = (await call(req, "GET", `/api/v1/elements/${made.key}`)).element;
  await login(page, "admin", slug);
  await page.goto("/settings/elements");
  await page.getByTestId("elemento-epic").click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Come funziona l'epic");
  // Guardare non è cambiare: senza modifiche la barra non c'è.
  await expect(bar(page)).toHaveCount(0);
  await expect(page.getByTestId("fase").first()).toBeVisible();
  const names = await page.getByTestId("fase").allInnerTexts();
  const first = names[0].split("\n")[0];

  await page
    .getByRole("button", { name: /^Aggiungi una fase tra/ })
    .first()
    .click();
  const rules = page.getByRole("region", { name: "Regole della fase" });
  await page.getByLabel("Nome della fase").fill("In attesa");
  await rules.getByRole("button", { name: "Fatto", exact: true }).click();
  await expect(phase(page, "In attesa")).toHaveAttribute("aria-pressed", "true");
  await expect(phase(page, first)).toBeVisible();

  // Il dato si crea dalla freccia che porta alla fase ed è già obbligatorio da lì.
  await arrow(page, first, "In attesa").click();
  await expect(page.getByRole("heading", { name: `Da «${first}» a «In attesa»` })).toBeVisible();
  await page.getByRole("button", { name: "+ Aggiungi una cosa che serve" }).click();
  await page.getByRole("button", { name: "+ Crea un dato nuovo" }).click();
  await page.getByLabel("Nome del dato").fill("Motivo dell'attesa");
  await expect(
    page.getByTestId("dato").filter({ hasText: "Motivo dell'attesa" }).or(page.getByText("In attesa»")),
  ).not.toHaveCount(0);

  await tab(page, "Percorso").click();
  await phase(page, first).click();
  await page.getByRole("button", { name: "Rinomina" }).click();
  await page.getByLabel("Nome della fase").fill("Da iniziare");
  await rules.getByRole("button", { name: "Fatto", exact: true }).click();
  await expect(bar(page)).toContainText("modifiche non ancora in vigore");

  // Finché non si mette in vigore non cambia niente; la bozza resta anche ricaricando.
  const before = await call(req, "GET", `/api/v1/elements/${old.id}`);
  expect(before.element.state).toBe(first);
  await page.reload();
  await expect(phase(page, "Da iniziare")).toBeVisible();

  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("Le nuove regole sono in vigore.");
  const after = await call(req, "GET", `/api/v1/elements/${old.id}`);
  expect(after.element.state).toBe("Da iniziare");
  const fields = await call(req, "GET", "/api/v1/types/epic/fields");
  const added = fields.items.find((f: { name: string }) => f.name === "Motivo dell'attesa");
  expect(added.required_from).toBe("In attesa");
  await req.dispose();
});

test("una freccia dice che cosa serve per passare, chi ci pensa e che cosa succede se manca", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  await login(page, "admin", slug);
  await page.goto("/settings/elements/project");
  const main = (await page.getByTestId("freccia").first().getAttribute("aria-label"))!;
  expect(main).toMatch(/: (serv|libero|da solo|non si passa)/);
  const wanted = page.getByTestId("freccia").filter({ hasText: /serv/ }).first();
  const label = (await wanted.getAttribute("aria-label"))!;
  const [, from, to, n] = /^Da (.+) a (.+): \D*(\d+) cos/.exec(label)!;
  await wanted.click();
  await expect(page.getByRole("heading", { name: `Da «${from}» a «${to}»` })).toBeVisible();
  const rows = page.getByTestId("serve");
  await expect(rows).toHaveCount(Number(n));
  expect(await seriousIssues(page)).toEqual([]);

  // Ciò che non serve più si toglie dal conto, ma si può ancora rimettere.
  const first = rows.first().getByRole("combobox");
  await first.click();
  await page.getByRole("option", { name: "Non serve più" }).click();
  await expect(rows).toHaveCount(Number(n));
  await expect(bar(page)).toBeVisible();
  const left = Number(n) - 1;
  await expect(arrow(page, from, to)).toContainText(
    left === 0 ? "libero" : left === 1 ? "serve 1 cosa" : `servono ${left} cose`,
  );
  await first.click();
  await page.getByRole("option", { name: "Avvisa e lascia passare" }).click();
  await expect(arrow(page, from, to)).toContainText(`${n} cos`);

  // Il limite di permanenza sta nella fase, con chi avvisare già proposto.
  await phase(page, to).click();
  await page.getByLabel(`Giorni lavorativi al massimo in «${to}»`).fill("20");
  await expect(phase(page, to)).toContainText("al massimo 20 giorni");
  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("in vigore.");

  const all = await call(req, "GET", "/api/v1/processes");
  const key = all.items.find((x: { type: string }) => x.type === "project").key;
  const saved = (await call(req, "GET", `/api/v1/processes/${key}`)).current;
  const state = saved.phases.find((x: { name: string }) => x.name === to);
  expect(state.max_days).toBe(20);
  expect(state.late_roles.length).toBeGreaterThan(0);
  const step = saved.transitions.find(
    (x: { from: string[]; to: string; system?: boolean }) => !x.system && x.to === to && x.from.includes(from),
  );
  expect(saved.gates.filter((g: { key: string; warn?: boolean }) => step.gates.includes(g.key) && g.warn)).not.toEqual(
    [],
  );
  await req.dispose();
});

test("una fase tolta sposta ciò che si trova lì e «Torna com'era» annulla tutto", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  await login(page, "admin", slug);
  await page.goto("/settings/elements/business_request?phase=Triage");
  await expect(page.getByTestId("fase").first()).toBeVisible();
  const count = await page.getByTestId("fase").count();
  await page.getByRole("button", { name: "Togli", exact: true }).first().click();
  const ask = page.getByRole("group", { name: "Togli la fase" });
  await expect(ask).toContainText("Dove spostiamo ciò che si trova qui");
  await ask.getByRole("button", { name: "Togli la fase" }).click();
  await expect(page.getByTestId("fase")).toHaveCount(count - 1);
  await expect(bar(page)).toBeVisible();
  await bar(page).getByRole("button", { name: "Torna com'era" }).click();
  await expect(page.getByTestId("fase")).toHaveCount(count);
  await expect(bar(page)).toHaveCount(0);
  await req.dispose();
});

test("legami: si accendono da qui, e un modulo spento toglie i suoi elementi e i suoi legami", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  await login(page, "admin", slug);
  await page.goto("/settings/elements/project?tab=links");
  const wait = page.getByRole("checkbox", { name: /^Il progetto entra in .* solo quando il work package/ });
  await expect(wait).not.toBeChecked();
  await wait.check();
  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("in vigore.");
  const links = await call(req, "GET", "/api/v1/element-links");
  const saved = links.items.find((l: { kind: string; from: string }) => l.kind === "wait" && l.from === "project");
  expect(saved.enabled).toBe(true);
  expect(await seriousIssues(page)).toEqual([]);

  await call(req, "PUT", "/api/v1/tenant/modules", { modules: { projects: false } });
  await page.goto("/settings/elements");
  await expect(page.getByTestId("elemento-business_request")).toBeVisible();
  await expect(page.getByTestId("elemento-project")).toHaveCount(0);
  await page.goto("/settings/elements/business_request?tab=links");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Come funziona la richiesta");
  await expect(page.getByText("Con: Progetto")).toHaveCount(0);
  await req.dispose();
});

test("al telefono il pannello sta nello schermo", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  for (const path of [
    "/settings/elements",
    "/settings/elements/business_request?phase=Approvazione",
    "/settings/elements/business_request?tab=data",
    "/settings/elements/business_request?tab=links",
  ]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expectNoHorizontalScroll(page);
    expect(await seriousIssues(page), path).toEqual([]);
  }
});

test("chi configura solo i processi legge i dati senza cambiarli, chi non configura legge a chi serve la pagina", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  for (const [who, role] of [
    ["dev", "process_admin"],
    ["lead", "viewer"],
  ])
    await addPerson(req, `${who}@demo.test`, who, [role]);

  await login(page, "dev", slug);
  await page.goto("/settings/elements/epic");
  await phase(page, "In corso").click();
  await expect(page.getByRole("button", { name: "Rinomina" })).toBeVisible();
  await tab(page, "Dati").click();
  await expect(page.getByRole("heading", { name: "Di base" })).toBeVisible();
  await expect(page.getByRole("button", { name: "+ Aggiungi un dato" })).toHaveCount(0);

  // Una fase che il programma cerca per nome si legge, ma non si rinomina.
  await page.goto("/settings/elements/change");
  await expect(phase(page, "Registrato")).toBeVisible();
  await expect(page.getByText("Questa fase la usa il programma")).toBeVisible();
  await expect(page.getByRole("button", { name: "Rinomina" })).toHaveCount(0);

  await login(page, "lead", slug);
  await page.goto("/settings/elements/epic");
  await expect(page.getByText("Questa pagina serve a chi configura i processi.")).toBeVisible();
  await expect(page.getByText("operazione non consentita")).toHaveCount(0);
  await req.dispose();
});

test("un dato bloccato si corregge con motivazione: si sceglie dal pannello e si fa dalla scheda", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await ownOrg(playwright, baseURL!);
  const lead = await addPerson(req, "lead@demo.test", "Rita Manager", ["editor"]);
  await addPerson(req, "dev@demo.test", "Dario Lettore", ["editor"]);
  await call(req, "POST", "/api/v1/org-units", { name: "Vendite", kind: "department" });
  await call(req, "POST", "/api/v1/org-units", { name: "Sinistri", kind: "department" });
  const units = await call(req, "GET", "/api/v1/org-units");
  const vendite = units.items.find((u: { name: string }) => u.name === "Vendite");
  const made = await call(req, "POST", "/api/v1/demand/requests", {
    title: "Portale agenti",
    description: "Serve agli agenti.",
    driver: "efficiency",
    requesting_unit_id: vendite.id,
  });

  await call(req, "PUT", `/api/v1/elements/${made.key}/stakeholders/demand_manager`, {
    reason: "prova",
    member_id: lead,
  });

  // Dal pannello: l'unità si blocca subito e, se è sbagliata, si corregge con motivazione.
  await login(page, "admin", slug);
  await page.goto("/settings/elements/business_request?tab=data&open=unit:lock");
  const row = page.getByTestId("dato").filter({ hasText: "Unità richiedente" });
  await expect(row).toBeVisible();
  if (!(await row.getByRole("group", { name: /da quale fase non si cambia/ }).count()))
    await row
      .getByRole("button", { name: /Bloccato da|Mai/ })
      .last()
      .click();
  await row.getByRole("radio", { name: "«Triage»", exact: true }).check();
  await row.getByRole("button", { name: "Se c'è un errore si torna indietro" }).click();
  const choice = row.getByTestId("se-sbagliato");
  await choice.getByRole("radio", { name: /^Si corregge con motivazione/ }).check();
  await expect(choice.getByRole("checkbox", { name: "Demand manager" })).toBeChecked();
  await expect(choice.getByRole("checkbox", { name: "PMO" })).toBeChecked();
  expect(await seriousIssues(page)).toEqual([]);
  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("in vigore.");
  await call(req, "POST", `/api/v1/elements/${made.id}/transitions`, { to: "Inviata" });
  await call(req, "POST", `/api/v1/elements/${made.id}/transitions`, { to: "Triage" });

  // Chi non ha il ruolo legge chi può farlo.
  await login(page, "dev", slug);
  await page.goto(`/e/${made.key}?tab=details`);
  await expect(page.getByTestId("dato-unit")).toContainText("Vendite");
  await expect(page.getByRole("button", { name: "Correggi «Unità richiedente»" })).toHaveCount(0);

  await login(page, "lead", slug);
  await page.goto(`/e/${made.key}?tab=details`);
  await page.getByRole("button", { name: "Correggi «Unità richiedente»" }).click();
  await page.getByLabel("Unità richiedente").click();
  await page.getByRole("option", { name: /Sinistri/ }).click();
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  const dialog = page.getByTestId("correzione-dialogo");
  await expect(dialog).toContainText("Vendite");
  await expect(dialog).toContainText("i budget nuovi di questa richiesta attingono da «Sinistri»");
  await expect(dialog.getByRole("button", { name: "Conferma la correzione" })).toBeDisabled();
  await dialog.getByLabel("Perché lo correggi").fill("Unità scelta per errore");
  await dialog.getByRole("button", { name: "Conferma la correzione" }).click();
  await expect(page.getByTestId("dato-unit")).toContainText("Sinistri");
  await page.goto(`/e/${made.key}?tab=activity`);
  await page.getByRole("radio", { name: "Storia" }).check();
  await expect(
    page.getByText("ha corretto «Unità richiedente», già bloccato: da «Vendite» a «Sinistri»").first(),
  ).toBeAttached();
  const now = await call(req, "GET", `/api/v1/elements/${made.id}`);
  expect(now.element.state).toBe("Triage");
  await req.dispose();
});
