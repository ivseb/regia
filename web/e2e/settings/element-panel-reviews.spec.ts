// Pannello di un elemento, scheda «Valutazioni»: quali si aprono, per chi, quando ed entro quanto si cambiano in un
// punto solo e valgono insieme al percorso. Ogni prova lavora in un'organizzazione propria.
import { test, expect, type APIRequestContext, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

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

const tab = (page: Page, name: string) =>
  page.getByRole("group", { name: "Viste" }).getByRole("button", { name: new RegExp("^" + name) });
const bar = (page: Page) => page.getByTestId("barra-modifiche");
const row = (page: Page, name: string) => page.getByTestId("valutazione").filter({ hasText: name });

/** Due valutazioni pronte, una sul progetto e una su ogni applicazione, che il percorso non apre ancora. */
async function withReviews(playwright: Play, baseURL: string) {
  const { slug, req } = await ownOrg(playwright, baseURL);
  await call(req, "POST", "/api/v1/teams", { name: "Sicurezza" });
  await call(req, "PUT", "/api/v1/review-config/templates/q_sec/draft", {
    definition: {
      name: "Sicurezza",
      sections: [
        {
          key: "g",
          title: "Generale",
          questions: [{ key: "data", label: "Tratta dati?", type: "yes_no", required: true }],
        },
      ],
    },
  });
  await call(req, "POST", "/api/v1/review-config/templates/q_sec/publish", {});
  for (const [key, name, scope] of [
    ["sec_project", "Sicurezza del progetto", "project"],
    ["sec_app", "Sicurezza dell'applicazione", "work_package"],
  ])
    await call(req, "POST", "/api/v1/review-config/types", {
      key,
      name,
      team: "Sicurezza",
      scope,
      template_key: "q_sec",
      sla_days: 5,
      outcomes: [{ key: "ok", label: "Favorevole", polarity: "positive" }],
    });
  return { slug, req };
}

test("una valutazione si aggiunge, si limita a certi casi e riceve i suoi tempi senza scrivere regole", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await withReviews(playwright, baseURL!);
  await login(page, "admin", slug);
  await page.goto("/settings/elements/project?tab=reviews");
  const onProject = page.getByRole("region", { name: "Sul progetto", exact: true });
  await onProject.getByRole("button", { name: "+ Aggiungi una valutazione" }).click();
  await onProject.getByRole("combobox", { name: "Scegli quale" }).click();
  await page.getByRole("option", { name: "Sicurezza del progetto" }).click();
  const mine = row(page, "Sicurezza del progetto");
  const form = mine.getByTestId("modifica-valutazione");
  await expect(form).toContainText("Alla nascita si apre per tutti i progetti.");
  await expect(form).toContainText("Non ferma nessun passaggio.");

  // «Solo in certi casi» propone i dati del progetto con i loro valori, senza nomi tecnici.
  await form.getByRole("radio", { name: "Solo in certi casi" }).check();
  await expect(form).toContainText("Finché non scegli un dato e un valore, vale per tutti.");
  await form.getByRole("combobox", { name: "Dato" }).click();
  await page.getByRole("option", { name: "Tipo di intervento" }).click();
  await form.getByRole("checkbox", { name: "Nuovo" }).check();
  await form.getByRole("checkbox", { name: "Evolutivo maggiore" }).check();
  // Il dato si può dichiarare anche dopo la nascita: la valutazione si apre appena succede.
  await expect(form).toContainText(
    "Appena lo si dichiara si apre solo se: tipo di intervento è Nuovo, Evolutivo maggiore.",
  );
  await form.getByLabel("Giorni lavorativi per compilarla").fill("7");
  await form.getByRole("combobox", { name: "Serve per passare a" }).click();
  await page.getByRole("option", { name: "«In esecuzione»" }).click();
  await expect(form).toContainText("Finché non è chiusa non si passa a «In esecuzione».");
  await form.getByRole("button", { name: "Si avvisa chi deve farlo" }).click();
  await form.getByRole("checkbox", { name: "Il responsabile del team" }).check();
  await expect(form.getByLabel("Giorni di ritardo prima di avvisare gli altri")).toHaveValue("3");

  await expect(bar(page)).toContainText("Le valutazioni già aperte tengono il termine che hanno.");
  await bar(page).getByText("Che cosa cambia").click();
  await expect(bar(page)).toContainText("Nuova valutazione «Sicurezza del progetto»");
  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("Le nuove regole sono in vigore.");

  const now = (await call(req, "GET", "/api/v1/processes/project_standard")).current;
  const opened = now.rules.filter((r: { actions: { ref?: string }[] }) =>
    r.actions.some((a) => a.ref === "sec_project"),
  );
  expect(opened.map((r: { on: string }) => r.on).sort()).toEqual(["change:tipo_intervento", "create"]);
  const type = (await call(req, "GET", "/api/v1/review-config")).types.find(
    (x: { key: string }) => x.key === "sec_project",
  );
  expect([type.compile_days, type.sla_days, type.escalation_days]).toEqual([7, 5, 3]);

  // Un progetto che rientra nel caso ha la valutazione, con il termine per compilarla; uno fuori dal caso no.
  const project = (title: string) =>
    call(req, "POST", "/api/v1/projects", { title, template: "agile", no_phases: true });
  const [yes, no] = [await project("Archivio nuovo"), await project("Correzione")];
  const declare = async (key: string, value: string) => {
    const el = (await call(req, "GET", `/api/v1/elements/${key}`)).element;
    await call(req, "PATCH", `/api/v1/elements/${el.id}`, { fields: { tipo_intervento: value }, version: el.version });
  };
  await declare(yes.key, "Nuovo");
  await declare(no.key, "Correttivo");
  await page.goto(`/projects/${yes.key}?tab=reviews`);
  await expect(page.getByText("Sicurezza del progetto").first()).toBeVisible();
  const open = async (key: string) =>
    ((await call(req, "GET", `/api/v1/elements/${key}/reviews`)).items ?? []).map(
      (x: { type_key: string }) => x.type_key,
    );
  await expect.poll(() => open(yes.key)).toContain("sec_project");
  expect(await open(no.key)).not.toContain("sec_project");
});

test("una valutazione che non serve più si toglie, dice com'era e si rimette com'era", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await withReviews(playwright, baseURL!);
  const now = (await call(req, "GET", "/api/v1/processes/project_standard")).current;
  now.rules = [
    { key: "r1", name: "Sicurezza", on: "create", actions: [{ kind: "open_review", ref: "sec_project" }] },
    { key: "r2", name: "App", on: "enter:In esecuzione", actions: [{ kind: "open_review", ref: "sec_app" }] },
  ];
  await call(req, "PUT", "/api/v1/processes/project_standard/draft", { definition: now, notes: "" });
  await call(req, "POST", "/api/v1/processes/project_standard/publish", { notes: "" });
  await login(page, "admin", slug);
  await page.goto("/settings/elements/project");
  await tab(page, "Valutazioni").click();
  const mine = row(page, "Sicurezza del progetto");
  await expect(row(page, "Sicurezza dell'applicazione")).toContainText("Entrando in «In esecuzione»");
  await expect(bar(page)).toHaveCount(0);

  await mine.getByRole("button", { name: "Modifica «Sicurezza del progetto»" }).click();
  await mine.getByRole("radio", { name: "Non serve più: non si apre" }).click();
  await expect(mine).toContainText("Non serve più");
  await expect(mine).toContainText("prima: Tutti i progetti");
  await expect(bar(page)).toContainText("«Sicurezza del progetto» non si apre più");
  await mine.getByRole("button", { name: "Rimetti com'era" }).click();
  await expect(bar(page)).toHaveCount(0);
  await mine.getByRole("button", { name: "Fatto con «Sicurezza del progetto»" }).click();

  // I tempi da soli non toccano il percorso.
  await mine.getByRole("button", { name: "Modifica «Sicurezza del progetto»" }).click();
  await mine.getByLabel("Giorni lavorativi per rispondere").fill("9");
  await expect(mine).toContainText("prima:");
  await expect(bar(page)).toContainText("«Sicurezza del progetto»: 9 giorni per rispondere");
  await bar(page).getByRole("button", { name: "Metti in vigore" }).click();
  await expect(bar(page)).toContainText("Le nuove regole sono in vigore.");
  await page.reload();
  await expect(mine).toContainText("9 giorni per rispondere");

  expect(await seriousIssues(page)).toEqual([]);
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(mine).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("ogni valutazione dice quale questionario usa e, se non è pubblicato, che non si apre", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await withReviews(playwright, baseURL!);
  // Un questionario scritto e mai pubblicato: la regola c'è, ma la valutazione non nasce.
  const definition = {
    name: "Rete e accessi",
    sections: [{ key: "g", title: "Generale", questions: [{ key: "vpn", label: "Serve una VPN?", type: "yes_no" }] }],
  };
  await call(req, "PUT", "/api/v1/review-config/templates/q_net/draft", { definition });
  await call(req, "POST", "/api/v1/review-config/types", {
    key: "net_project",
    name: "Rete del progetto",
    team: "Sicurezza",
    scope: "project",
    template_key: "q_net",
    sla_days: 5,
    outcomes: [{ key: "ok", label: "Favorevole", polarity: "positive" }],
  });
  const now = (await call(req, "GET", "/api/v1/processes/project_standard")).current;
  now.rules = ["sec_project", "net_project"].map((ref) => ({
    key: ref,
    name: ref,
    on: "create",
    actions: [{ kind: "open_review", ref }],
  }));
  await call(req, "PUT", "/api/v1/processes/project_standard/draft", { definition: now, notes: "" });
  await call(req, "POST", "/api/v1/processes/project_standard/publish", { notes: "" });
  await login(page, "admin", slug);
  await page.goto("/settings/elements/project?tab=reviews");
  const mine = row(page, "Sicurezza del progetto");
  const net = row(page, "Rete del progetto");
  await expect(mine).toContainText("Questionario: Sicurezza");
  await expect(net).toContainText("Il questionario non è pubblicato: la valutazione non si apre.");
  expect(await seriousIssues(page)).toEqual([]);

  // Si va a pubblicarlo e si torna: l'avviso sparisce e le modifiche lasciate a metà ci sono ancora.
  await mine.getByRole("button", { name: "Modifica «Sicurezza del progetto»" }).click();
  await mine.getByLabel("Giorni lavorativi per rispondere").fill("9");
  await expect(bar(page)).toBeVisible();
  await net.getByRole("link", { name: "Apri il questionario" }).click();
  await expect(page).toHaveURL(/tab=models&model=q_net/);
  await call(req, "POST", "/api/v1/review-config/templates/q_net/publish", {});
  await page.goto("/settings/elements/project?tab=reviews");
  await expect(net).toContainText("Questionario: Rete e accessi");
  await expect(net).not.toContainText("non è pubblicato");
  await expect(mine).toContainText("9 giorni per rispondere");
  await bar(page).getByRole("button", { name: "Torna com'era" }).click();

  // Un altro questionario o altri esiti si scelgono sul tipo di valutazione: il collegamento porta proprio lì,
  // anche quando la riga è più in basso dello schermo.
  await page.setViewportSize({ width: 1280, height: 420 });
  await mine.getByRole("button", { name: "Modifica «Sicurezza del progetto»" }).click();
  await mine.getByRole("link", { name: "Cambia il questionario o gli esiti" }).click();
  await expect(page.locator("#review-type-sec_project")).toBeInViewport();
  await req.dispose();
});
