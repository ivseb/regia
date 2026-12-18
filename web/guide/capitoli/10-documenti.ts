import { expect, type Locator } from "@playwright/test";
import { film, opening, type Film } from "../studio";
import { call, newRequest } from "../../e2e/fixtures";

const F: Film = {
  id: "10-documenti",
  chapter: 10,
  title: { en: "Documents and knowledge", it: "Documenti e conoscenza" },
  intro: {
    en: "The project manager writes the project page, and the team reads it and confirms.",
    it: "Il project manager scrive la pagina di progetto, e il team la legge e conferma.",
  },
  points: {
    en: [
      "Create a page and write it in blocks",
      "Cite requests and applications by their key",
      "Ask the team to confirm they have read it",
      "Find, read, comment and confirm",
    ],
    it: [
      "Creare una pagina e scriverla a blocchi",
      "Citare richieste e applicazioni con la chiave",
      "Chiedere al team di confermare la lettura",
      "Trovare, leggere, commentare e confermare",
    ],
  },
  next: {
    en: "Next: administration, people, roles and processes.",
    it: "Poi: amministrazione, persone, ruoli e processi.",
  },
};

film(F, async (s) => {
  const t = (en: string, it: string) => s.t(en, it);
  const page = s.page;
  page.setDefaultTimeout(12_000);
  const TITLE = t("Instant payments: project page", "Bonifici istantanei: scheda di progetto");
  const REQ = t("Instant payments in the mobile app", "Bonifici istantanei nell'app mobile");
  const SPACE = "PMO";

  // Dati: fuori ripresa. Lo spazio dei project manager, la richiesta da citare, nessuna pagina di un giro precedente.
  await s.login("pmo", "/documenti");
  const api = page.request;
  const sp = await api.post("/api/v1/kb/spaces", { data: { key: SPACE, name: "PMO" } });
  void sp; // già presente dai giri precedenti: va bene
  const space = await call<{ pages: { key: string; title: string }[] }>(api, "GET", `/api/v1/kb/spaces/${SPACE}`);
  for (const p of space.pages.filter((x) => x.title === TITLE)) await call(api, "DELETE", `/api/v1/kb/pages/${p.key}`);
  const refs = await call<{ items: { key: string; title: string }[] }>(
    api,
    "GET",
    `/api/v1/kb/refs?q=${encodeURIComponent(REQ)}`,
  );
  let reqKey = refs.items.find((i) => i.title === REQ)?.key;
  if (!reqKey) {
    await s.login("richiedente", "/");
    reqKey = (await newRequest(page.request, REQ)).key;
    await s.login("pmo", "/documenti");
  }
  const APP = "ARC-3"; // Modulo pagamenti, dei dati di esempio

  const choose = async (trigger: Locator, option: string | RegExp) => {
    await s.click(trigger);
    await s.click(page.getByRole("option", { name: option }).first());
  };

  await opening(s, F);

  await s.step(
    {
      en: "Davide Costa, project manager of the instant payments, opens the Documents area.",
      it: "Davide Costa, project manager dei bonifici istantanei, apre l'area Documenti.",
    },
    async () => {
      await page.waitForLoadState("networkidle").catch(() => {});
    },
  );
  await s.step(
    {
      en: "Documents live in spaces. The PMO space is where project pages go.",
      it: "I documenti stanno negli spazi. Lo spazio PMO è quello delle pagine di progetto.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: /^PMO/ }).first());
    },
  );
  await s.step({ en: "He starts a new document.", it: "Comincia un nuovo documento." }, async () => {
    await s.click(page.getByRole("button", { name: t("New document", "Nuovo documento"), exact: true }).first());
  });
  await s.step(
    {
      en: "The title says what it is. A blank page is enough: he writes it himself.",
      it: "Il titolo dice che cos'è. Basta una pagina vuota: il testo lo scrive lui.",
    },
    async () => {
      await s.type(page.getByLabel(t("Title", "Titolo"), { exact: true }).first(), TITLE);
    },
  );
  await s.step(
    {
      en: "Create a private draft. Only Davide can see it until he shares it.",
      it: "Crea una bozza privata. Finché resta qui, la vede solo Davide.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Create private draft", "Crea bozza privata"), exact: true }));
    },
  );

  const ed = page.getByRole("group", { name: t("Block editor", "Editor a blocchi") });
  const typeAs = async (text: string) => {
    await page.keyboard.type(text, { delay: 38 });
  };
  await s.step(
    {
      en: "He writes in blocks. Typing a slash opens the menu: first a section title.",
      it: "Scrive a blocchi. La barra «/» apre il menu: prima il titolo di una sezione.",
    },
    async () => {
      await s.click(ed.getByRole("textbox").first());
      await typeAs(t("/heading 2", "/titolo 2"));
      await s.pause(700);
      await s.press("Enter");
      await typeAs(t("Goal", "Obiettivo"));
      await s.press("Enter");
    },
  );
  await s.step(
    {
      en: "Then the text. Typing the key of a request or an application is enough to cite it.",
      it: "Poi il testo. Per citare una richiesta o un'applicazione basta scriverne la chiave.",
    },
    async () => {
      await typeAs(
        t(
          `Let customers send instant payments from the mobile app. Request ${reqKey}, built on ${APP}.`,
          `Far fare ai clienti i bonifici istantanei dall'app mobile. Richiesta ${reqKey}, sopra ${APP}.`,
        ),
      );
      await s.press("Enter");
    },
  );
  await s.step(
    { en: "A callout block makes the key date stand out.", it: "Un avviso mette in risalto la data che conta." },
    async () => {
      await typeAs(t("/callout: tip", "/avviso: sugg"));
      await s.pause(700);
      await s.press("Enter");
      await typeAs(
        t(
          "Release: App mobile 3.2.0, with the instant payments inside.",
          "Rilascio: App mobile 3.2.0, con i bonifici istantanei dentro.",
        ),
      );
    },
  );
  await s.step(
    {
      en: "Share in space creates version 1 for readers of PMO. Formal approval is a separate step.",
      it: "«Condividi nello spazio» crea la versione 1 per chi legge PMO. L’approvazione è un passo distinto.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Share in space", "Condividi nello spazio"), exact: true }));
      await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    },
  );
  await s.step(
    {
      en: "In the page the keys became links, with the title of the request and of the application.",
      it: "Nella pagina le chiavi sono diventate link, con il titolo della richiesta e dell'applicazione.",
    },
    async () => {
      await s.spot(page.getByText(reqKey!).first());
    },
  );

  await s.step(
    {
      en: "Find the shared page by searching for words in its text.",
      it: "Ritrova la pagina condivisa cercando parole del testo.",
    },
    async () => {
      await page.goto("/documenti");
      await s.type(
        page.getByRole("searchbox", { name: t("Search documents", "Cerca nei documenti") }),
        t("instant payments", "bonifici istantanei"),
      );
      await s.press("Enter");
      await s.click(page.getByRole("link", { name: TITLE, exact: true }).first());
    },
  );
  for (const format of ["PDF", "DOCX"]) {
    await s.step(
      {
        en: `Export as ${format}. Check the version before downloading the file.`,
        it: `Esporta in ${format}. Verifica la versione prima di scaricare il file.`,
      },
      async () => {
        await s.click(page.getByRole("button", { name: t("Export", "Esporta"), exact: true }));
        const name = t("Download ", "Scarica ") + format;
        await s.click(page.getByRole("menuitem", { name }));
        const dialog = page.getByRole("dialog", { name });
        await s.pause(900);
        await s.photo();
        const downloaded = page.waitForEvent("download");
        await s.click(dialog.getByRole("button", { name }));
        await (await downloaded).path();
      },
    );
  }

  // Documento controllato e campagna di lettura
  await s.step(
    {
      en: "The team must read it, so he makes it a controlled document, with a reviewer and an approver.",
      it: "Il team deve leggerla: la rende un documento controllato, con un revisore e un approvatore.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("Make it controlled", "Rendilo controllato"), exact: true }));
      const dlg = page.getByRole("dialog");
      for (const [role, person] of [
        [t("Reviewers", "Revisori"), "Andrea Fontana"],
        [t("Approvers", "Approvatori"), "Chiara Russo"],
      ]) {
        await s.click(dlg.getByRole("combobox", { name: role }));
        await s.type(page.getByRole("combobox", { name: /^(Cerca|Search)/ }), person);
        await s.click(page.getByRole("option", { name: person }).first());
        await s.press("Escape");
      }
      await s.click(dlg.getByRole("button", { name: t("Save", "Salva"), exact: true }));
    },
  );
  await s.step(
    {
      en: "Reading confirmation: a new campaign asks chosen people to confirm they have read the page.",
      it: "Conferma di lettura: una campagna chiede a persone scelte di confermare di aver letto la pagina.",
    },
    async () => {
      await s.click(page.getByRole("button", { name: t("New campaign", "Nuova campagna"), exact: true }));
    },
  );
  await s.step(
    {
      en: "He names it, picks the developer who will build it, and sets a deadline of one week.",
      it: "Le dà un nome, sceglie lo sviluppatore che la realizzerà e fissa una scadenza a una settimana.",
    },
    async () => {
      const dlg = page.getByRole("dialog");
      await s.type(
        dlg.getByRole("textbox").first(),
        t("Read: instant payments project page", "Lettura: scheda di progetto dei bonifici"),
      );
      await s.click(
        dlg
          .getByRole("link", { name: /^\+7/ })
          .or(dlg.getByRole("button", { name: /^\+7/ }))
          .first(),
      );
      await s.click(dlg.getByRole("checkbox", { name: "Anna Moretti" }));
    },
  );
  await s.step(
    { en: "Start the campaign: she will find it waiting for her.", it: "Avvia la campagna: la troverà ad aspettarla." },
    async () => {
      const dlg = page.getByRole("dialog");
      await s.click(dlg.getByRole("button", { name: t("Start the campaign", "Avvia la campagna"), exact: true }));
      await expect(page.getByRole("dialog")).toHaveCount(0);
    },
  );

  // Il team
  await s.login("dev", "/documenti");
  await s.step(
    {
      en: "Now as Anna Moretti, the developer: Documents shows what she has to read.",
      it: "Ora Anna Moretti, la sviluppatrice: Documenti le mostra che cosa deve leggere.",
    },
    async () => {
      await s.spot(page.getByRole("link", { name: new RegExp(TITLE) }).first());
    },
  );
  await s.step({ en: "She opens the page.", it: "Apre la pagina." }, async () => {
    await s.click(page.getByRole("link", { name: new RegExp(TITLE) }).first());
    // La pagina arriva prima dei permessi di commento. Attendi l’indicazione
    // che abilita la selezione, altrimenti il testo può ancora spostarsi.
    await expect(
      page.getByText(
        t("To comment on a sentence, select it in the text.", "Per commentare una frase, selezionala nel testo."),
        { exact: true },
      ),
    ).toBeVisible();
  });
  await s.step(
    {
      en: "She reads it. A sentence needs a question: she selects it to comment in the text.",
      it: "La legge. Una frase merita una domanda: la seleziona per commentarla nel testo.",
    },
    async () => {
      const par = page.getByText(t("Let customers send", "Far fare ai clienti")).first();
      await par.evaluate((el) => el.scrollIntoView({ block: "center", behavior: "instant" }));
      await s.hover(par);
      // La prima frase del paragrafo: se ne misura lo spazio sulla pagina e la si trascina col mouse.
      const r = await par.evaluate((el) => {
        const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        const n = w.nextNode()!;
        const end = (n.textContent ?? "").indexOf(". ") + 1;
        const range = document.createRange();
        range.setStart(n, 0);
        range.setEnd(n, end);
        const b = range.getClientRects()[0];
        return { x0: b.left + 1, x1: b.right - 1, y: b.top + b.height / 2 };
      });
      await page.mouse.move(r.x0, r.y);
      await page.mouse.down();
      await page.mouse.move(r.x1, r.y, { steps: 18 });
      await page.mouse.up();
      await s.pause(500);
      await s.click(
        page.getByRole("button", { name: t("Comment on the selection", "Commenta la selezione"), exact: true }),
      );
    },
  );
  await s.step(
    {
      en: "The comment stays attached to that sentence, for everyone who reads it.",
      it: "Il commento resta legato a quella frase, per chiunque la legga.",
    },
    async () => {
      await s.type(
        page.getByLabel(t("Comment on the sentence", "Commento sulla frase")),
        t(
          "Is the 3.2.0 date confirmed with the store review?",
          "La data della 3.2.0 è confermata con la revisione dello store?",
        ),
      );
      await s.click(
        page.getByRole("complementary").getByRole("button", { name: t("Comment", "Commenta"), exact: true }),
      );
    },
  );
  await s.step(
    {
      en: "At the end of the page she confirms: I have read and understood. Her name and the version stay on record.",
      it: "In fondo alla pagina conferma: ho letto e compreso. Restano registrati il suo nome e la versione.",
    },
    async () => {
      const ok = page.getByRole("button", {
        name: t("I have read and understood", "Ho letto e compreso"),
        exact: true,
      });
      await s.hover(ok);
      await s.spot(ok);
      await s.click(ok);
    },
  );

  await s.login("pmo", "/documenti");
  await s.step(
    {
      en: "Back to Davide: the campaign shows who has confirmed and who is still missing.",
      it: "Torna Davide: la campagna mostra chi ha confermato e chi manca ancora.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: /^PMO/ }).first());
      await s.click(page.getByRole("link", { name: new RegExp(TITLE) }).first());
      await s.spot(page.getByRole("region", { name: t("Reading confirmation", "Conferma di lettura") }));
    },
  );
  await s.step(
    {
      en: "Who can read or write a space, and the page templates, are this organisation's own: you set them in the space settings.",
      it: "Chi legge o scrive uno spazio e i modelli di pagina sono scelti dall'organizzazione: si impostano nelle impostazioni dello spazio.",
    },
    async () => {
      await s.click(page.getByRole("link", { name: /^PMO$/ }).first());
      await s.click(page.getByRole("link", { name: t("Settings", "Impostazioni"), exact: true }));
      await s.spot(page.getByRole("heading", { name: t("Roles on the space", "Ruoli sullo spazio") }));
    },
  );
});
