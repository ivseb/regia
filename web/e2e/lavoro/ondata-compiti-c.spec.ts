// Verifica per compiti, tema «Portale e progetti»: chi parte dalla schermata dove arriva davvero trova il passo
// successivo. Bozza aperta e «Inizia una richiesta nuova» (la vecchia resta intatta); il PM dopo «Coinvolgi il
// team» vede chi deve accettare e il team lead lo trova sulla board; a story chiuse «Chiudi l'epic» e poi
// «Completa il work package»; il PMO chiede un aggiornamento e il PM riceve l'avviso e lo
// trova in «Da fare» finché non invia lo status report.
import { test, expect } from "@playwright/test";
import { apiAs, call, compilaUnita, login, mostraTutteDaFare, uniq } from "../fixtures";

type Draft = { id: string; entry: string; title: string; step: number };
type Item = { id: string; key: string; state: string; epics: { key: string }[] };
const day = (offset: number) => new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);

test("portale: con una bozza aperta «Inizia una richiesta nuova» parte dal primo passo e la bozza resta intatta", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Una persona che nessun altro test usa nel portale: le sue bozze restano sue.
  const who = await apiAs(playwright, baseURL!, "finanza");
  const portal = await call<{ entries: { key: string; type: string; label: string }[]; drafts: Draft[] }>(
    who.req,
    "GET",
    "/api/v1/portal",
  );
  const entry = portal.entries[0];
  const vecchia = uniq("Firma elettronica dei contratti");
  const old = await call<Draft>(who.req, "POST", "/api/v1/portal/drafts", {
    entry: entry.key,
    type: entry.type,
    title: vecchia,
    data: { description: "Bisogno già scritto." },
    step: 1,
  });
  const nuova = uniq("Archivio dei verbali");
  try {
    await login(page, "finanza");
    // «Nuova richiesta» apre /portale/nuova: prima chiede se riprendere la bozza o iniziarne una nuova.
    await page.goto("/portale/nuova");
    const scelta = page.getByTestId("riprendi-o-nuova");
    await expect(scelta).toBeVisible();
    await expect(scelta.getByRole("link", { name: `Riprendi «${vecchia}»` })).toBeVisible();
    await scelta.getByRole("button", { name: "Inizia una richiesta nuova" }).click();

    // Il modulo nuovo parte dal passo 1, vuoto.
    await expect(page.getByRole("heading", { name: "Cosa ti serve", level: 2 })).toBeVisible();
    const titolo = page.getByRole("textbox", { name: /In una riga, cosa ti serve/ });
    await expect(titolo).toHaveValue("");
    await titolo.fill(nuova);
    await page.getByRole("textbox", { name: /Raccontaci il bisogno/ }).fill("Un bisogno scritto dal test.");
    await page.getByRole("button", { name: "Avanti" }).click();
    await expect(page.getByRole("heading", { name: "Cosa ti serve", level: 2 })).toHaveCount(0);

    // Sono due bozze: la nuova e la vecchia, che non è cambiata.
    await expect
      .poll(
        async () =>
          (await call<{ drafts: Draft[] }>(who.req, "GET", "/api/v1/portal")).drafts.filter((d) => d.title === nuova)
            .length,
      )
      .toBe(1);
    const after = (await call<{ drafts: Draft[] }>(who.req, "GET", "/api/v1/portal")).drafts;
    const still = after.find((d) => d.id === old.id);
    expect(still?.title).toBe(vecchia);
    expect(still?.step).toBe(1);
    // Il modulo resta sulla bozza nuova anche dopo il salvataggio: la domanda non ricompare.
    await expect(page.getByTestId("riprendi-o-nuova")).toHaveCount(0);
    // Nessun passo chiede i campi obbligatori solo per le fasi interne (es. «Piano di rilascio»).
    const controlla = page.getByRole("heading", { name: "Controlla e invia", level: 2 });
    const passo = page.getByRole("heading", { level: 2 }).first();
    for (let i = 0; i < 6 && !(await controlla.isVisible()); i++) {
      await expect(page.getByText(/obbligatorio da /)).toHaveCount(0);
      const prima = await passo.textContent();
      await compilaUnita(page);
      await page.getByRole("button", { name: "Avanti" }).click();
      await expect(passo).not.toHaveText(prima ?? "");
    }
    await expect(controlla).toBeVisible();
    await expect(page.getByText("Piano di rilascio")).toHaveCount(0);
  } finally {
    const all = (await call<{ drafts: Draft[] }>(who.req, "GET", "/api/v1/portal")).drafts;
    for (const d of all.filter((x) => x.title === vecchia || x.title === nuova))
      await call(who.req, "DELETE", `/api/v1/portal/drafts/${d.id}`);
    await who.req.dispose();
  }
});

test("work package: dopo «Coinvolgi il team» il PM vede chi deve accettare, e il team lead lo trova in testa alla board", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const lead = await apiAs(playwright, baseURL!, "lead");
  const teamName = uniq("Team Web");
  await call(admin.req, "POST", "/api/v1/teams", { name: teamName, lead_id: lead.me.active_tenant!.member_id });
  const teams = await call<{ items: { id: string; name: string; space_key: string | null }[] }>(
    admin.req,
    "GET",
    "/api/v1/work/teams",
  );
  const team = teams.items.find((x) => x.name === teamName)!;
  await lead.req.dispose();
  // Il PM è chi crea il progetto.
  const pm = await apiAs(playwright, baseURL!, "dev");
  const p = await call<{ key: string }>(pm.req, "POST", "/api/v1/projects", {
    title: uniq("Sito istituzionale"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<Item>(pm.req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Area riservata",
    delivery_mode: "agile",
    team_id: team.id,
    start: day(14),
    end: day(40),
  });
  await pm.req.dispose();

  await login(page, "dev");
  await page.goto(`/e/${wp.key}`);
  // Prima dell'accettazione niente «Crea l'epic»: l'epic nasce quando il team accetta.
  await page.getByRole("button", { name: "Coinvolgi il team" }).click();
  const attesa = page.getByTestId("wp-in-attesa");
  await expect(attesa).toContainText(`In attesa che Paolo Riva (team ${teamName}) accetti`);
  await expect(attesa).toContainText("Quando lo accetta nasce l'epic sulla board del team.");
  // Il piano della parte dice quando nasce l'epic.
  await page.goto(`/e/${wp.key}?scheda=piano`);
  await expect(page.getByText("L'epic nasce sulla board del team quando il work package è accettato.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Crea l'epic sulla board del team" })).toHaveCount(0);

  // Il team lead apre la board del suo team: in testa c'è il work package da accettare.
  await page.context().clearCookies();
  await login(page, "lead");
  await page.goto(`/delivery/board?spazio=${team.space_key}`);
  const riga = page.getByTestId("in-arrivo-board");
  await expect(riga).toContainText("In arrivo: 1 work package da accettare");
  await riga.getByRole("link", { name: `Apri ${wp.key}` }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${wp.key}`));
  await admin.req.dispose();
});

test("a story chiuse l'epic suggerisce «Chiudi l'epic», poi il work package «Completa il work package»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req, me } = await apiAs(playwright, baseURL!, "admin");
  const teamName = uniq("Team sportello");
  await call(req, "POST", "/api/v1/teams", { name: teamName, lead_id: me.active_tenant!.member_id });
  const teams = await call<{ items: { id: string; name: string; space_key: string | null }[] }>(
    req,
    "GET",
    "/api/v1/work/teams",
  );
  const team = teams.items.find((x) => x.name === teamName)!;
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Sportello digitale"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<Item>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Prenotazioni",
    delivery_mode: "agile",
    team_id: team.id,
  });
  // Coinvolto e accettato: all'accettazione nasce l'epic sulla board del team.
  await call(req, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Proposto" });
  await call(req, "POST", `/api/v1/elements/${wp.id}/transitions`, { to: "Accettato" });
  const epicKey = (await call<Item>(req, "GET", `/api/v1/plan-items/${wp.key}`)).epics[0].key;
  const story = await call<{ id: string; key: string }>(req, "POST", `/api/v1/work/spaces/${team.space_key}/items`, {
    type: "story",
    title: "Calendario delle disponibilità",
    parent: epicKey,
  });
  await call(req, "PUT", `/api/v1/work/elements/${story.key}/assignee`, { member_id: me.active_tenant!.member_id });
  await call(req, "POST", `/api/v1/elements/${story.id}/transitions`, { to: "In corso" });
  // La prima story che parte avvia l'epic.
  await expect
    .poll(
      async () => (await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${epicKey}`)).element.state,
    )
    .toBe("In corso");
  await call(req, "POST", `/api/v1/elements/${story.id}/transitions`, { to: "Fatto" });

  await login(page, "admin");
  await page.goto(`/e/${epicKey}`);
  const ora = page.getByRole("region", { name: "Cosa faccio adesso" });
  await expect(ora).toContainText("Tutte le story sono chiuse (1 di 1)");
  await expect(ora).toContainText(`Poi completa il work package ${wp.key}.`);
  await ora.getByRole("button", { name: "Chiudi l'epic" }).click();
  await expect(ora).toContainText(`L'epic è chiusa: completa il work package ${wp.key}`);
  await ora.getByRole("link", { name: "Apri il work package" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${wp.key}`));

  const wpOra = page.getByRole("region", { name: "Cosa faccio adesso" });
  await expect(wpOra).toContainText("Il lavoro è finito");
  await wpOra.getByRole("button", { name: "Completa il work package" }).click();
  await expect
    .poll(
      async () =>
        (await call<{ element: { state_category: string } }>(req, "GET", `/api/v1/elements/${wp.key}`)).element
          .state_category,
    )
    .toBe("done");
  await expect(page.getByRole("region", { name: "Cosa faccio adesso" })).toHaveCount(0);
  await req.dispose();
});

test("stato del progetto: il PMO chiede un aggiornamento al PM e il PM riceve l'avviso", async ({
  page,
  playwright,
  baseURL,
}) => {
  const pm = await apiAs(playwright, baseURL!, "dev");
  const p = await call<{ key: string }>(pm.req, "POST", "/api/v1/projects", {
    title: uniq("Gestione documentale"),
    template: "agile",
    no_phases: true,
  });
  await pm.req.dispose();
  const nota = uniq("Serve per il comitato di giovedì");

  await login(page, "pmo");
  await page.goto(`/e/${p.key}?scheda=stato`);
  await expect(page.getByText("Nessuno status report inviato per questo progetto.")).toBeVisible();
  const box = page.getByTestId("chiedi-aggiornamento");
  await box.getByRole("button", { name: "Chiedi un aggiornamento a Anna Moretti" }).click();
  await box.getByLabel("Nota per il PM (facoltativa)").fill(nota);
  await box.getByRole("button", { name: "Manda l'avviso a Anna Moretti" }).click();
  await expect(box.getByRole("status")).toContainText("Avviso mandato a Anna Moretti.");

  // Il PM trova l'avviso tra le notifiche, con la nota; lui non vede «Chiedi un aggiornamento».
  await page.context().clearCookies();
  await login(page, "dev");
  await page.goto("/notifiche");
  const avviso = page.getByText(`ti chiede di aggiornare lo status report di ${p.key}`).first();
  await expect(avviso).toBeVisible();
  await expect(page.getByText(nota).first()).toBeVisible();
  // In «Da fare» la richiesta è una voce dei progetti, con la nota e il pulsante che porta alla scheda «Stato».
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const voce = page.locator("#da-fare-progetti li").filter({ hasText: nota });
  await expect(voce).toContainText("Ti hanno chiesto un aggiornamento dello status report");
  await expect(voce).toContainText("Chiesto da");
  await voce.getByRole("link", { name: "Scrivi lo status report" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${p.key}\\?scheda=stato`));
  await expect(page.getByRole("button", { name: "Nuovo status report" })).toBeVisible();
  await expect(page.getByTestId("chiedi-aggiornamento")).toHaveCount(0);

  // Inviato lo status report, la voce sparisce da «Da fare».
  const dev = await apiAs(playwright, baseURL!, "dev");
  const sr = await call<{ id: string; version: number; sections: Record<string, unknown> }>(
    dev.req,
    "POST",
    `/api/v1/projects/${p.key}/status-reports`,
    {},
  );
  await call(dev.req, "PATCH", `/api/v1/project-reports/${sr.id}`, {
    version: sr.version,
    sections: { ...sr.sections, summary: "Aggiornato per il comitato." },
    overall: "green",
  });
  await call(dev.req, "POST", `/api/v1/project-reports/${sr.id}/submit`);
  const todo = await call<{ projects: { kind: string; key?: string }[] }>(dev.req, "GET", "/api/v1/todo");
  await dev.req.dispose();
  expect(todo.projects.filter((x) => x.kind === "update_asked" && x.key === p.key)).toHaveLength(0);
});
