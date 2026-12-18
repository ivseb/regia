import { apiAs, call, memberId } from "../../e2e/fixtures";
import { BASE, epicBonifici, progettoBonifici, pw } from "../bonifici";
import { film, opening, type Film, type Studio } from "../studio";

const F: Film = {
  id: "05-lavoro-dei-team",
  chapter: 5,
  title: { en: "Team work: board, sprints and time", it: "Il lavoro dei team: board, sprint e ore" },
  intro: {
    en: "The mobile app team received the work package for instant payments. Now it plans the sprint and does the work.",
    it: "Il team dell'app mobile ha ricevuto il work package dei bonifici istantanei. Ora pianifica lo sprint e fa il lavoro.",
  },
  points: {
    en: [
      "The epic and its stories in the backlog",
      "Planning and starting a sprint",
      "Moving cards on the team's board",
      "Hours on the story and on the weekly timesheet",
    ],
    it: [
      "L'epic e le sue story nel backlog",
      "Pianificare e avviare uno sprint",
      "Spostare le card sulla board del team",
      "Le ore sulla story e sul foglio della settimana",
    ],
  },
  next: { en: "Next: releases and security.", it: "Poi: rilasci e sicurezza." },
};

const iso = (n: number) => {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
};

async function prepara(s: Studio) {
  const d = await progettoBonifici(s);
  const e = await epicBonifici(s, d);
  const plans = await call<{ plans: { version: string }[] }>(d.admin, "GET", "/api/v1/devsecops/scope");
  if (!plans.plans.some((p) => p.version === "3.2.0")) {
    await call(d.admin, "POST", "/api/v1/devsecops/release-plans", { version: "3.2.0", space: e.spazio });
  }
  const anna = await memberId(d.admin, "Anna Moretti");
  // Paolo ha già assegnato le prime due story ad Anna.
  for (const k of e.stories.slice(0, 2))
    await call(d.admin, "PUT", `/api/v1/work/elements/${k}/assignee`, { member_id: anna });
  // Il foglio della settimana di Anna deve poter essere inviato di nuovo a ogni ripresa.
  const dev = (await apiAs(pw, BASE, "dev")).req;
  const lunedi = iso(-((new Date().getDay() + 6) % 7));
  await dev.fetch("/api/v1/work/timesheet/withdraw", { method: "POST", data: { week: lunedi } });
  // Le ore dei giri precedenti sulle story dello spazio MOB2 si azzerano: il foglio mostri solo questo caso.
  const foglio = await call<{ rows: { key: string; days: number[] }[] }>(
    dev,
    "GET",
    `/api/v1/work/timesheet?week=${lunedi}`,
  );
  const cells: { element: string; date: string; duration: string }[] = [];
  for (const r of foglio.rows.filter((x) => x.key.startsWith(`${e.spazio}-`))) {
    r.days.forEach(
      (m, i) => m > 0 && cells.push({ element: r.key, date: iso(i - ((new Date().getDay() + 6) % 7)), duration: "0" }),
    );
  }
  if (cells.length)
    console.log(
      "AZZERA",
      cells.length,
      (await dev.fetch("/api/v1/work/timesheet/cells", { method: "PUT", data: { week: lunedi, cells } })).status(),
    );
  await dev.dispose();
  return {
    ...d,
    ...e,
    sprint: "Sprint 1",
    obiettivo: s.t("Confirm and send an instant transfer", "Confermare e inviare un bonifico istantaneo"),
  };
}

film(F, async (s) => {
  const d = await prepara(s);
  await s.login("lead", `/delivery/backlog?spazio=${d.spazio}`);
  const page = s.page;
  // Gli sprint chiusi dei giri precedenti restano in fondo alla pagina: si tolgono dalla vista prima del cartello.
  await page
    .getByText(/^(Recently closed sprints|Sprint chiusi di recente)$/i)
    .evaluateAll((els) =>
      els.forEach((e) => (((e.parentElement as HTMLElement) ?? (e as HTMLElement)).style.display = "none")),
    )
    .catch(() => {});
  await opening(s, F);
  const riga = (titolo: string) =>
    page.getByText(titolo, { exact: true }).first().locator("xpath=ancestor::*[.//*[@role='combobox']][1]");
  const [t1, t2, t3] = d.titoli;

  await s.step(
    {
      en: "Paolo Riva leads the mobile app team. The epic «Instant payments» arrived with its stories in the backlog.",
      it: "Paolo Riva guida il team dell'app mobile. L'epic «Bonifici istantanei» è arrivata con le sue story nel backlog.",
    },
    async () => {
      await s.spot(riga(t1));
    },
  );
  await s.step(
    {
      en: "Target release links work to a plan. The sprint alone does not determine what ships.",
      it: "«Rilascio previsto» collega il lavoro a un piano. Lo sprint da solo non determina cosa uscirà.",
    },
    async () => {
      const target = page.getByRole("button", { name: /Target release|Rilascio previsto/ }).first();
      await s.click(target);
      await s.spot(target.locator("xpath=ancestor::section[1]"));
      await s.photo();
      await s.click(target);
    },
  );
  await s.step(
    {
      en: "Two weeks to deliver the first slice. He creates a sprint and gives it a goal everyone can read.",
      it: "Due settimane per consegnare la prima parte. Crea uno sprint e gli dà un obiettivo che tutti possano leggere.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: s.t("New sprint", "Nuovo sprint") }));
      const dlg = page.getByRole("dialog");
      await s.type(dlg.getByLabel(s.t("Name", "Nome")), d.sprint);
      await s.type(dlg.getByLabel(s.t("Goal", "Obiettivo")), d.obiettivo);
    },
  );
  await s.step(
    {
      en: "The sprint runs from today for two weeks. Only then can the team commit to a number of stories.",
      it: "Lo sprint parte oggi e dura due settimane. Solo così il team può impegnarsi su un numero di story.",
    },
    async () => {
      const dlg = page.getByRole("dialog");
      await dlg.getByLabel(s.t("Start", "Inizio"), { exact: true }).fill(iso(0));
      await dlg.getByLabel(s.t("End", "Fine"), { exact: true }).fill(iso(13));
      await s.click(dlg.getByRole("button", { name: s.t("Create sprint", "Crea lo sprint"), exact: true }));
    },
  );
  await s.step(
    {
      en: "The confirmation screen is what customers see first: it goes into the sprint.",
      it: "La schermata di conferma è ciò che il cliente vede per prima: entra nello sprint.",
    },
    async () => {
      await s.click(riga(t1).getByRole("combobox"));
      await s.click(page.getByRole("option", { name: new RegExp(`${d.sprint}$`) }));
    },
  );
  await s.step(
    {
      en: "The daily limit and the outcome notification follow: eleven points, a load the team can carry.",
      it: "Seguono il limite giornaliero e la notifica di esito: undici punti, un carico che il team regge.",
    },
    async () => {
      for (const t of [t2, t3]) {
        await s.click(riga(t).getByRole("combobox"));
        await s.click(page.getByRole("option", { name: new RegExp(`${d.sprint}$`) }));
      }
    },
  );
  await s.step(
    {
      en: "He starts the sprint: from now on the stories show up on the team's board.",
      it: "Avvia lo sprint: da questo momento le story compaiono sulla board del team.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: s.t("Start sprint", "Avvia lo sprint") }));
    },
  );

  await s.step(
    {
      en: "Anna Moretti is a developer on the team. On the board the sprint's stories wait in the first column.",
      it: "Anna Moretti è sviluppatrice del team. Sulla board le story dello sprint aspettano nella prima colonna.",
    },
    async () => {
      await s.login("dev", `/delivery/board?spazio=${d.spazio}`);
      await s.spot(page.getByRole("group", { name: /^Da fare: \d+/ }));
    },
  );
  await s.step(
    {
      en: "She starts with the confirmation screen: dragging the card to In corso tells everyone it is under way.",
      it: "Comincia dalla schermata di conferma: trascinando la card in In corso dice a tutti che è in lavorazione.",
    },
    async () => {
      const card = page.getByRole("article", { name: new RegExp(`^${d.stories[0]} `) });
      const dest = page.getByRole("group", { name: /^In corso: \d+/ });
      await s.hover(card);
      const a = (await card.boundingBox())!;
      const b = (await dest.boundingBox())!;
      await page.mouse.move(a.x + 60, a.y + 40);
      await page.mouse.down();
      for (let i = 1; i <= 16; i++)
        await page.mouse.move(
          a.x + 60 + ((b.x + 100 - a.x - 60) * i) / 16,
          a.y + 40 + ((b.y + 100 - a.y - 40) * i) / 16,
        );
      await page.waitForTimeout(300);
      await page.mouse.up();
      await s.pause(1500);
    },
  );
  await s.step(
    {
      en: "She opens the story: assignee, sprint and points are all there, and so is the time spent.",
      it: "Apre la story: assegnatario, sprint e punti sono lì, e anche il tempo speso.",
    },
    async () => {
      await s.click(
        page.getByRole("article", { name: new RegExp(`^${d.stories[0]} `) }).getByRole("link", { name: d.stories[0] }),
      );
      await s.scroll(300);
    },
  );
  await s.step(
    {
      en: "After a morning on it she logs three hours, right on the story.",
      it: "Dopo una mattina di lavoro segna tre ore, direttamente sulla story.",
    },
    async () => {
      await s.click(page.getByTestId("registra-ore").getByRole("button", { name: s.t("Log hours", "Registra ore") }));
      await s.type(page.getByPlaceholder("1h 30m"), "3h");
      await s.click(page.getByRole("button", { name: s.t("Log time", "Registra"), exact: true }));
    },
  );
  await s.step(
    {
      en: "«My work» gathers everything assigned to her, so she knows what comes next.",
      it: "«Il mio lavoro» raccoglie tutto ciò che le è assegnato, così sa cosa viene dopo.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: s.t("My work", "Il mio lavoro"), exact: true }));
      await s.pause(2500);
    },
  );
  await s.step(
    {
      en: "At the end of the week the hours go to the timesheet: the three hours on the story are already there.",
      it: "A fine settimana le ore vanno nel foglio: le tre ore sulla story ci sono già.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: "Timesheet", exact: true }));
      await page.getByRole("button", { name: s.t("Submit to", "Invia a") }).waitFor();
      await s.pause(800);
      await s.scroll(250);
    },
  );
  await s.step(
    {
      en: "She adds the daily limit story from her assigned items and types the two hours she spent on it.",
      it: "Aggiunge la story del limite giornaliero dagli elementi assegnati e scrive le due ore che ci ha dedicato.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: new RegExp(`${d.stories[1]}`) }).first());
      await s.type(page.getByRole("textbox", { name: new RegExp(`^${d.stories[1]}, `) }).first(), "2h");
      await s.press("Enter");
    },
  );
  await s.step(
    {
      en: "She submits the week to the people who approve it. Until they decide, the hours are locked.",
      it: "Invia la settimana a chi la approva. Finché non decidono, le ore sono bloccate.",
    },
    async () => {
      await s.scroll(-250);
      await s.click(page.getByRole("button", { name: s.t("Submit to", "Invia a") }));
      await s.pause(1200);
    },
  );
  await s.step(
    {
      en: "Columns, limits and rules are this team's own: the board's Settings change them, no developer needed.",
      it: "Colonne, limiti e regole sono quelli di questo team: le Impostazioni della board li cambiano, senza sviluppatori.",
    },
    async () => {
      await s.login("lead", `/delivery/board?spazio=${d.spazio}`);
      await s.click(page.getByRole("button", { name: s.t("Settings", "Impostazioni"), exact: true }));
      await s.pause(3500);
    },
  );
});
