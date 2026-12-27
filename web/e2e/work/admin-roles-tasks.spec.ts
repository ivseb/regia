// Seconda verifica per compiti: si parte dalla schermata dove la persona arriva e si
// controlla che il passo successivo sia ovvio. Ruoli spiegati e ruoli per le macchine a parte,
// sostituti in terza persona, «Tutta l'area» di Chi approva, processi senza delega, ruoli dei test,
// piano dei test come cartelle, dipendenze fra applicazioni separate dal lavoro, Architettura che
// parte dalle applicazioni, continuità nella scheda dell'applicazione con il titolare della BIA,
// documento controllato in testa alla pagina, «Nuovo documento», «+ Crea» con «Segnala un rischio».
import { test, expect } from "@playwright/test";
import { apiAs, call, login, memberId, scegli, uniq, wholeCompany } from "../fixtures";

test("admin: i ruoli dicono a cosa servono e quelli per le macchine stanno a parte", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/people?sel=nuovo");
  const persone = page.getByTestId("ruoli-persone");
  await expect(persone.getByRole("checkbox", { name: "Tester" })).toBeVisible();
  await expect(
    persone.getByText("Esegue i test dei cicli passo per passo e apre i bug dai passi falliti."),
  ).toBeVisible();
  await expect(
    persone.getByText("Pianifica i rilasci, collega gli elementi e genera la certificazione del change."),
  ).toBeVisible();
  // I ruoli tecnici non stanno fra quelli delle persone: sono in un riquadro chiuso.
  await expect(persone.getByRole("checkbox", { name: "Pipeline", exact: true })).toHaveCount(0);
  const machines = page.getByTestId("ruoli-macchine");
  await expect(machines.getByRole("checkbox", { name: "Pipeline", exact: true })).toBeHidden();
  await machines.getByText("Ruoli per le macchine (token API)").click();
  await expect(machines.getByRole("checkbox", { name: "Raccolta evidenze" })).toBeVisible();
  await expect(page.getByText(/segretario e membri di un comitato non sono ruoli/)).toBeVisible();
});

test("admin: nella scheda di un'altra persona il sostituto decide «al posto di» lei", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const id = await memberId(req, "Marco Ricci");
  await req.dispose();
  await login(page, "admin");
  await page.goto(`/settings/people?sel=${id}`);
  const sezione = page.getByTestId("sostituti");
  await expect(sezione.getByTestId("sostituti-ambito")).toContainText(
    "Decide al posto di Marco Ricci i passi di approvazione che aspettano Marco Ricci",
  );
  await expect(sezione.getByTestId("sostituti-ambito")).not.toContainText("al posto tuo");
});

test("admin: «Tutta l'area» di Chi approva dice che copre tutti gli iter e suggerisce un solo oggetto", async ({
  page,
}) => {
  // Chi cura la configurazione sta accanto a «Chi può fare che cosa».
  await login(page, "admin");
  await page.goto("/settings/people?tab=roles");
  await page.getByRole("link", { name: "Chi cura la configurazione", exact: true }).click();
  await page.getByTestId("responsabili-area-approvals").click();
  const nota = page.getByTestId("responsabili-tutta-area");
  await expect(nota).toContainText("tutti gli iter di approvazione");
  await expect(nota).toContainText("richieste, progetti, budget, deroghe, gate");
  await expect(nota).toContainText("Oggi copre:");
  await expect(nota).toContainText("«Un solo oggetto»");
  // Scegliendo un solo oggetto la nota sparisce.
  await page.getByTestId("responsabili-aggiungi").getByRole("radio", { name: "Un solo oggetto" }).check();
  await expect(nota).toHaveCount(0);
});

test("responsabile di area senza delega: /processes spiega cosa serve e a chi chiederlo", async ({ page }) => {
  await login(page, "architetture");
  await page.goto("/processes");
  const nota = page.getByTestId("processi-senza-delega");
  await expect(nota).toContainText("Ti serve la delega dei Processi");
  await expect(nota).toContainText("Chiedila a Admin Demo");
  await expect(page.getByText("operazione non consentita")).toHaveCount(0);
});

test("senza ruolo Tester: piano e cicli dicono quale ruolo serve e chi lo concede; il piano sono le cartelle", async ({
  page,
}) => {
  await login(page, "dev2");
  await page.goto("/test");
  await expect(page.getByTestId("piano-cartelle")).toContainText("il piano sono le cartelle");
  const piano = page.getByTestId("test-ruolo-serve");
  await expect(piano).toContainText("«Responsabile dei test»");
  await expect(piano).toContainText("«Tester»");
  await expect(piano).toContainText("I ruoli li concede Admin Demo.");
  await page.goto("/test/cycles");
  const cicli = page.getByTestId("test-ruolo-serve");
  await expect(cicli).toContainText("per eseguire i test serve il ruolo «Tester»");
  await expect(cicli).toContainText("Admin Demo");
});

test("architetto: Architettura parte dalla mappa; le dipendenze del lavoro stanno a parte e dicono cosa sono", async ({
  page,
}) => {
  await login(page, "arch");
  await page.goto("/architecture");
  await expect(page.getByRole("tab", { name: "Mappa" })).toHaveAttribute("aria-selected", "true");
  await page.getByRole("tab", { name: "Applicazioni" }).click();
  await expect(page.getByRole("button", { name: "Nuova applicazione" })).toBeVisible();
  // La scheda degli asset si apre ancora dall'indirizzo.
  await page.goto("/architecture?tab=asset");
  await expect(page.getByRole("tab", { name: "Asset logici" })).toHaveAttribute("aria-selected", "true");

  await page.goto("/architecture/dependencies");
  const app = page.getByTestId("dipendenze-architettura");
  const lavoro = page.getByTestId("dipendenze-lavoro");
  await expect(app.getByRole("link", { name: /Backend API clienti/ }).first()).toBeVisible();
  await expect(app.getByText("WP-2")).toHaveCount(0);
  await expect(lavoro).toContainText("non sono applicazioni");
  await expect(lavoro.getByTestId("dipendenza-tipo").filter({ hasText: "WP-2" }).first()).toContainText(
    /di PRJ-1 · WP-2/,
  );
  await expect(lavoro.getByTestId("dipendenza-tipo").filter({ hasText: "IMP-2" }).first()).toContainText(
    /di DEM-3 · IMP-2/,
  );
});

test("continuità: la scheda dell'applicazione mostra le capability con la BIA, e «Avvia la BIA» la crea con il titolare", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call(req, "POST", "/api/v1/architecture/applications", { name: uniq("App continuità") });
  const capName = uniq("Incassi online");
  const cap = await call(req, "POST", "/api/v1/architecture/capabilities", { name: capName });
  await call(req, "POST", "/api/v1/architecture/relations", { type: "supports", source: app.id, target: cap.id });
  // L'applicazione dei dati demo che serve «Bonifici e giroconti» (codice PAY): la chiave non si dà per scontata.
  const pay = (await call(req, "GET", "/api/v1/architecture/applications")).items.find(
    (a: { code: string }) => a.code === "PAY",
  );
  await req.dispose();

  await login(page, "admin");
  // Un'applicazione dei dati demo: la capability con la BIA approvata e il link per aprirla.
  await page.goto(`/e/${pay.key}?tab=security`);
  const servite = page.getByRole("tabpanel", { name: "Sicurezza e continuità" }).getByTestId("continuita-capability");
  await expect(servite).toContainText("Capability servite e la loro BIA");
  const bonifici = servite.getByRole("listitem").filter({ hasText: "Bonifici e giroconti" });
  await expect(bonifici).toContainText("Approvata");
  await expect(bonifici.getByRole("link", { name: "Apri" })).toBeVisible();

  // Un'applicazione nuova: la capability senza BIA si avvia da qui.
  await page.goto(`/e/${app.key}?tab=security`);
  const riga = page
    .getByRole("tabpanel", { name: "Sicurezza e continuità" })
    .getByTestId("continuita-capability")
    .getByRole("listitem")
    .filter({ hasText: capName });
  await expect(riga).toContainText("Nessuna BIA");
  await riga.getByRole("button", { name: /^Avvia la BIA di / }).click();
  await expect(page).toHaveURL(/\/e\/BIA-\d+$/);
  await expect(page.getByTestId("bia-titolare")).toHaveText("Admin Demo");
});

test("documenti: «Nuovo documento» con lo spazio, poi «Rendilo controllato» chiede revisori e approvatori", async ({
  page,
}) => {
  await login(page, "dev");
  await page.goto("/documents");
  await page.getByRole("button", { name: "Nuovo documento" }).click();
  const dialog = page.getByRole("dialog");
  await scegli(dialog.getByRole("combobox", { name: "Spazio" }), /\(DOC\)/);
  const titolo = uniq("Procedura di prova");
  await dialog.getByLabel("Titolo").fill(titolo);
  await dialog.getByRole("button", { name: /^Crea/ }).click();
  await expect(page).toHaveURL(/\/documents\/drafts\//);
  await page.getByRole("button", { name: "Condividi nello spazio" }).click();
  await expect(page).toHaveURL(/\/documents\/DOC-\d+/);
  const key = /\/documents\/(DOC-\d+)/.exec(page.url())![1];

  await page.goto(`/documents/${key}`);
  const bozza = page.getByTestId("non-controllato");
  await expect(bozza).toContainText("Pagina condivisa");
  await bozza.getByRole("button", { name: "Rendilo controllato" }).click();
  const finestra = page.getByRole("dialog", { name: "Documento controllato" });
  await expect(finestra.getByTestId("controllo-servono")).toBeVisible();
  await expect(finestra.getByRole("button", { name: "Salva" })).toBeDisabled();
  // le persone si scelgono da un elenco con ricerca (come altrove nell'app), non da una lista lunga di caselle.
  for (const [ruolo, persona] of [
    ["Revisori", "Anna Moretti"],
    ["Approvatori", "Marco Gallo"],
  ] as const) {
    await finestra.getByRole("combobox", { name: ruolo }).click();
    await page.getByRole("combobox", { name: /^Cerca/ }).fill(persona);
    await page.getByRole("option", { name: persona }).first().click();
    await page.keyboard.press("Escape");
  }
  await expect(finestra.getByTestId("controllo-servono")).toHaveCount(0);
  await finestra.getByRole("button", { name: "Salva" }).click();
  await expect(page.getByRole("region", { name: "Documento controllato" })).toBeVisible();
  await expect(page.getByTestId("non-controllato")).toHaveCount(0);
});

test("«+ Crea»: un editor segnala un rischio dal modulo giusto; chi gestisce il catalogo crea un'applicazione", async ({
  page,
}) => {
  await login(page, "dev");
  await page.goto("/requests");
  await expect(page.getByRole("heading", { name: "Richieste", level: 1 })).toBeVisible();
  await page
    .getByRole("button", { name: /^\+ Crea/ })
    .first()
    .click();
  const crea = page.getByRole("dialog", { name: "Crea" });
  await scegli(crea.getByRole("combobox", { name: "Che cosa" }), "Segnala un rischio");
  await expect(crea.getByTestId("crea-segnala")).toContainText("si compila nel modulo dei Rischi");
  await crea.getByRole("button", { name: "Apri il modulo della segnalazione" }).click();
  await expect(page).toHaveURL(/\/risks\?.*report=true/);
  await expect(page.getByText("Titolare, rischio residuo e trattamento li decide il risk manager.")).toBeVisible();

  await login(page, "arch");
  await page.goto("/architecture");
  await page
    .getByRole("button", { name: /^\+ Crea/ })
    .first()
    .click();
  // Da Architettura il tipo proposto è l'applicazione.
  await expect(crea.getByRole("combobox", { name: "Che cosa" })).toContainText("Applicazione");
  const nome = uniq("Sportello rapido");
  await crea.getByLabel("Titolo").fill(nome);
  await wholeCompany(crea);
  await crea.getByRole("button", { name: "Crea", exact: true }).click();
  await expect(page).toHaveURL(/\/e\/ARC-\d+$/);
  await expect(page.getByRole("heading", { name: nome, level: 1 })).toBeVisible();
});
