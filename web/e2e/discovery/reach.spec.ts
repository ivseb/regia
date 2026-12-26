import { expect, test, type Page } from "@playwright/test";
import { call, expectNoHorizontalScroll, login } from "../fixtures";
import { addPerson, axeSevere } from "../sdlc-regulated-helpers";
import { newNotebook, openAs, turnOnAi } from "./notebookHelpers";

// Il controllo di accessibilità inserisce uno script nella pagina.
test.use({ bypassCSP: true });

const desk = (page: Page) => page.getByTestId("discovery");
const shot = async (page: Page, name: string, width = 1400) => {
  await page.setViewportSize({ width, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath(name + ".png"), fullPage: true });
};
const question = "Il cliente vede quando la pratica aspetta una videoperizia";

/** La strada di prova: dal motore dei sinistri al sito, con un'applicazione di cui non si legge il codice. */
function road(ids: Record<string, string>, looked: number) {
  const proof = (file: string, line: number) => [
    {
      repo: "esempio/x",
      file,
      line,
      shows: "L’elenco degli stati",
      url: `https://github.com/esempio/x/blob/a/${file}#L${line}`,
    },
  ];
  const apps = [
    {
      name: "Core sinistri",
      level: 0,
      verdict: "change",
      note: "Qui nascono gli stati.",
      evidence: proof("Status.java", 4),
    },
    { name: "Gateway", level: 1, from: "Core sinistri", verdict: "change", note: "Rifiuta gli stati che non conosce." },
    {
      name: "Portale liquidatori",
      level: 2,
      from: "Gateway",
      verdict: "change",
      note: "Il nuovo stato non si può scegliere.",
    },
    { name: "Storia pratica", level: 1, from: "Core sinistri", verdict: "same", note: "Passa quello che riceve." },
    { name: "Sito clienti", level: 2, from: "Storia pratica", verdict: "ask", note: "", team: "Canali digitali" },
    { name: "Fornitore periti", level: 1, from: "Core sinistri", verdict: "unread" },
  ];
  return {
    apps: apps.map(({ from, verdict, ...a }, i) => ({
      ...a,
      id: ids[a.name],
      from: from && ids[from],
      code: a.name !== "Fornitore periti",
      ...(i < looked && { verdict, answer: a.note && "Oggi conosce dieci stati e scarta gli altri senza avvisare." }),
    })),
    links: looked
      ? [
          {
            app: ids["Core sinistri"],
            with: "Pagamenti",
            how: "Gli manda ogni cambio di stato.",
            target: ids["Pagamenti"],
          },
          { app: ids["Sito clienti"], with: "Notifiche push", how: "Avvisa il cliente." },
        ]
      : [],
    decide: looked ? ["Il cliente riceve un avviso?"] : [],
  };
}

test("Discovery · dove tocca un lavoro: la strada, il codice, i collegamenti che mancano @readability", async ({
  page,
  browser,
}) => {
  test.setTimeout(120000);
  page.setDefaultTimeout(15000);
  const { id, path, slug, send } = await newNotebook(page);
  await turnOnAi(page, slug);
  await login(page, "admin", slug);
  await call(page.request, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true, architecture: true } });
  const ids: Record<string, string> = {};
  for (const name of [...road({}, 0).apps.map((a) => a.name), "Pagamenti"])
    ids[name] = (await call(page.request, "POST", "/api/v1/architecture/applications", { name })).id;
  const curatorId = await addPerson(page.request, "arch@demo.test", "Elio Fabbri", ["editor", "architect"]);
  await login(page, "dm", slug);
  await send("invite", { rev: 3, member: curatorId, access: "edit", reason: "Cura Architettura" });
  const text = "Tre applicazioni da cambiare.";
  const source = await send("source", { rev: 4, kind: "note", title: question, text, private: false, consent: true });

  const lookup = {
    id: source.id,
    kind: "reach",
    start: [ids["Core sinistri"]],
    question,
    topic_id: "",
    repository: "",
    production: false,
    state: "running",
    looking: "Gateway",
    targets: [{ name: "esempio/x", commit: "abcdef1234567890" }],
    outcome: "",
    result: { answer: "", evidence: [], unsure: [], reach: road(ids, 1) },
    source_id: "",
    cost: 0,
    name: "Anna Neri",
    asked: "2027-01-12T10:00:00Z",
    finished: null,
  };
  const answer = "Il dato nasce nel core e deve arrivare al sito: tre applicazioni vanno cambiate.";
  const done = {
    ...lookup,
    state: "done",
    outcome: "reach",
    source_id: source.id,
    result: { ...lookup.result, answer, reach: road(ids, 6) },
  };
  let lookups: object[] = [];
  let sent: string[] = [];
  const serve = async (p: Page) =>
    p.route("**/api/v1/discovery/" + id, async (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON();
        if (body.action === "context") return route.fulfill({ json: road(ids, 0) });
        if (body.action === "publish") {
          sent = body.reach;
          return route.fulfill({ json: { id, requests: [] } });
        }
        if (body.action === "reach_link") {
          expect(body.link).toEqual({
            app: ids["Core sinistri"],
            target: ids["Pagamenti"],
            type: "calls_api",
            reverse: true,
          });
          done.result.reach.links[0] = { ...done.result.reach.links[0], added: true } as never;
          return route.fulfill({ json: { id: source.id } });
        }
        if (body.action !== "lookup") return route.continue();
        expect(body).toMatchObject({
          consent: true,
          lookup: { kind: "reach", question, start: [ids["Core sinistri"]] },
        });
        lookups = [lookup];
        return route.fulfill({ json: { id: lookup.id } });
      }
      const response = await route.fetch();
      const view = await response.json();
      if (lookups.includes(done)) for (const s of view.sources) if (s.id === source.id) s.kind = "code";
      return route.fulfill({ response, json: { ...view, repositories: ["esempio/x"], lookups } });
    });
  await serve(page);

  await page.goto(path);
  const home = desk(page).getByTestId("discovery-reach-home");
  await home.getByRole("button", { name: /Guarda dove tocca/ }).click();
  const form = home.getByTestId("discovery-reach-form");
  await expect(form.getByRole("button", { name: /Guarda nel codice/ })).toBeDisabled();
  await form.getByLabel(/^Che cosa cambia/).fill(question);
  await form.getByLabel(/^Da quali applicazioni parte/).click();
  await page.keyboard.type("Core");
  await page.getByRole("option", { name: /Core sinistri/ }).click();
  await page.keyboard.press("Escape");
  await expect(form).toContainText("Sulla strada ci sono 6 applicazioni. Il codice si può leggere di 5.");
  await shot(page, "50-strada-prima");
  expect(await axeSevere(page)).toEqual([]);
  await form.getByRole("button", { name: /Guarda nel codice/ }).click();
  await expect(home).toContainText("1 di 6 guardate. Sto leggendo: Gateway");
  await shot(page, "51-strada-in-corso");

  lookups = [done];
  await page.reload();
  await expect(home).toContainText("3 da cambiare");
  await home.getByRole("button", { name: new RegExp(question) }).click();
  const found = desk(page).getByTestId("discovery-reach");
  await expect(found).toContainText(
    "6 applicazioni sulla strada: 3 da cambiare, 1 da chiedere, 1 senza codice da leggere.",
  );
  await expect(found.getByTestId("reach-app").filter({ hasText: "Sito clienti" })).toContainText(
    "Va chiesto a Canali digitali.",
  );
  await found.getByText("Che cosa succede oggi").first().click();
  await expect(found.getByRole("link", { name: "Status.java:4" })).toHaveAttribute("href", /#L4$/);
  await shot(page, "52-strada");
  await page.emulateMedia({ colorScheme: "dark" });
  await shot(page, "52-scuro");
  await page.emulateMedia({ colorScheme: "light" });
  await shot(page, "52-telefono", 375);
  await page.setViewportSize({ width: 1400, height: 900 });
  expect(await axeSevere(page)).toEqual([]);
  // Chi non cura Architettura vede il collegamento che manca ma non può scriverlo.
  await expect(found.getByTestId("reach-link").first()).toContainText("Lo può aggiungere chi cura Architettura.");
  await expect(found.getByTestId("reach-link").nth(1)).toContainText("non c’è un’applicazione con questo nome");

  // La richiesta porta con sé le applicazioni da cambiare, se chi la manda è d'accordo.
  const content = { title: "Videoperizia", body: "Uno stato nuovo della pratica", confirmed: true };
  const draft = await send("note", { rev: 5, kind: "candidate", content });
  await page.goto(path + "&view=requests&item=" + draft.id);
  await desk(page).getByRole("button", { name: "Manda in Demand" }).click();
  await expect(desk(page).getByLabel(/^Proponi fra gli impatti le 3 applicazioni/)).toBeChecked();
  await shot(page, "54-richiesta");
  await desk(page)
    .getByLabel(/^Ho riletto/)
    .check();
  await desk(page)
    .getByRole("button", { name: /^Manda/ })
    .last()
    .click();
  await expect.poll(() => sent).toEqual([source.id]);

  const curator = await openAs(browser, "arch", slug, "/");
  await serve(curator);
  await curator.goto(path + "&view=sources&item=" + source.id);
  const link = desk(curator).getByTestId("reach-link").first();
  await link.getByRole("button", { name: /^Aggiungi ad Architettura/ }).click();
  await link.getByLabel("Che collegamento è").click();
  await curator.getByRole("option", { name: "Pagamenti chiama le API di Core sinistri" }).click();
  await link.getByRole("button", { name: "Aggiungi ad Architettura", exact: true }).click();
  await expect(link).toContainText("Aggiunto ad Architettura");
  await expect(desk(curator)).toContainText("rifai la ricerca per seguire anche quella strada");
  await shot(curator, "53-collegamento");
  await curator.context().close();
});
