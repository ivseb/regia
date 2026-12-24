// Primo avvio guidato. Un tenant nuovo (slug «avvio», solo dell'account avvio@)
// mostra stati vuoti con spiegazione e pulsante; «Inizia da qui» chiede come si vuole lavorare, fa vedere che cosa
// prepara prima di scriverlo e poi mostra un solo elenco; i testi normativi restano «da verificare»;
// un processo di partenza modificato si riporta all'originale con l'anteprima della differenza; telefono.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, networkStalled, showAllTodo } from "../fixtures";

// Tutti i test lavorano sullo stesso tenant, uno dopo l'altro.
test.describe.configure({ mode: "serial" });

const photo = (page: import("@playwright/test").Page, name: string) =>
  page.screenshot({ path: `test-results/${name}.png`, fullPage: true });
const pageHas = (page: import("@playwright/test").Page, text: string | RegExp) =>
  expect(page.getByText(text).first()).toBeVisible();

test("tenant vuoto: stati vuoti con una frase e il pulsante giusto, senza la query in mostra", async ({ page }) => {
  await login(page, "avvio", "avvio");

  await page.goto("/requests");
  const vuoto = page.getByTestId("lista-vuota");
  await expect(vuoto).toBeVisible();
  await expect(vuoto.getByText("Ancora nessuna richiesta")).toBeVisible();
  await expect(vuoto.getByRole("link", { name: "Crea la prima richiesta" })).toBeVisible();
  await expect(vuoto.getByRole("link", { name: "Oppure parti da un modello" })).toBeVisible();
  // Né la frase della query vuota né la barra della query.
  await expect(page.getByText("corrisponde alla query")).toHaveCount(0);
  await expect(page.getByRole("combobox", { name: /query/i })).toHaveCount(0);

  await page.goto("/risks?tab=risks");
  await pageHas(page, "Nessun rischio aperto");
  await expect(page.getByRole("button", { name: "Registra il primo rischio" })).toBeVisible();

  await page.goto("/compliance");
  await pageHas(page, "Nessuna normativa abilitata");
  await expect(page.getByRole("link", { name: "Parti da un modello" })).toBeVisible();

  await page.goto("/documents");
  await pageHas(page, "Nessuno spazio di documentazione");
  await expect(page.getByRole("button", { name: "Crea il primo spazio" })).toBeVisible();

  // Senza team non c'è nessun board: lo stato vuoto porta ai team.
  await page.goto("/delivery/board");
  await pageHas(page, "Nessuno spazio di delivery");
  await expect(page.getByRole("link", { name: "Vai ai team" })).toBeVisible();
});

test("Inizia da qui: la prima volta chiede come si vuole lavorare, con l'anteprima che non scrive niente", async ({
  page,
}) => {
  await login(page, "avvio", "avvio");
  // Il riquadro sta solo in «Da fare» e in Configurazione, su una riga; nelle altre pagine il lavoro viene prima.
  await page.goto("/requests");
  await expect(page.getByTestId("avvio-striscia")).toHaveCount(0);
  await page.goto("/todo");
  await showAllTodo(page);
  const strip = page.getByTestId("avvio-striscia");
  await expect(strip).toContainText(/di 9 passi fatti/);
  await strip.getByRole("link", { name: "Apri" }).click();

  await expect(page).toHaveURL(/\/settings\/setup/);
  await expect(page.getByRole("heading", { name: "Come volete lavorare in Primo Avvio S.r.l.?" })).toBeVisible();
  await photo(page, "avvio-domanda");
  await page.getByTestId("avvio-scelta-team").check();
  await expect(page.getByTestId("avvio-finanza")).toHaveCount(0);
  await page.getByTestId("avvio-scelta-regulated").check();
  await page.getByTestId("avvio-finanza").check();
  await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();
  const anteprima = page.getByTestId("modello-anteprima");
  await expect(anteprima).toBeVisible({ timeout: 20_000 });
  // Prima il racconto: che cosa succede a una richiesta e chi la approva, con le soglie a parole.
  const richiesta = anteprima.getByTestId("racconto-request");
  await expect(richiesta).toContainText("Verifica del budget");
  await expect(richiesta).toContainText(/Oltre .+: Sponsor, poi PMO, poi Comitato investimenti/);
  await expect(anteprima.getByTestId("racconto-project")).toContainText("se Tratta dati personali è sì");
  await expect(anteprima.getByTestId("racconto-rules")).toContainText(/DORA.+: \d+ requisiti/);
  await expect(anteprima.getByTestId("racconto-todo")).toContainText("5 comitati, dove per ora ci sei solo tu");
  // L'elenco completo è chiuso, e dentro sono chiusi gli argomenti: si aprono quelli che interessano.
  await expect(anteprima.getByTestId("nota-da-verificare")).toBeHidden();
  await anteprima.locator("summary").filter({ hasText: "Vedi l'elenco completo" }).click();
  await expect(anteprima.getByTestId("nota-da-verificare")).toContainText("non fanno fede");
  await anteprima.locator("summary").filter({ hasText: "Norme e controlli" }).click();
  const elenco = anteprima.getByTestId("elenco-completo");
  const dora = elenco.getByRole("listitem").filter({ hasText: "DORA" });
  await expect(dora).toContainText("Da verificare");
  await expect(dora).toContainText("Nuovo");
  await expect(elenco.getByRole("listitem").filter({ hasText: "NIS2" })).toContainText("Da verificare");
  await photo(page, "avvio-anteprima");
  await expect(call(page.request, "GET", "/api/v1/setup")).resolves.toMatchObject({ model: "", fresh: true });

  // Si può cambiare risposta, e solo dopo la conferma si scrive.
  await page.getByRole("button", { name: "Cambia risposta" }).click();
  await expect(page.getByTestId("avvio-finanza")).toBeChecked();
  await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();
  await page.getByTestId("avvio-applica").click();
  await expect(page.getByTestId("modello-applicato")).toContainText("Fatto", { timeout: 30_000 });
  await page.getByRole("link", { name: "Vai ai prossimi passi" }).click();
  await expect(page.getByTestId("passo-start")).toHaveAttribute("data-done", "true");
  await expect(page.getByTestId("passo-start-stato")).toContainText("Richieste, progetti e rilasci con controlli");
});

test("un solo elenco: il prossimo passo in evidenza, il motivo e il pulsante; ciò che non serve si mette da parte", async ({
  page,
}) => {
  await login(page, "avvio", "avvio");
  await page.goto("/settings/setup");
  await expect(page.locator("[data-testid^='passo-'][data-done]")).toHaveCount(9);
  for (const k of ["start", "modules"])
    await expect(page.getByTestId(`passo-${k}`)).toHaveAttribute("data-done", "true");
  // Il sistema calcola lo stato: niente da spuntare, e non si chiude finché resta qualcosa.
  await expect(page.getByRole("checkbox")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Richiudi «Inizia da qui»" })).toHaveCount(0);
  await photo(page, "avvio-elenco");

  // Adesso: le persone. È un passo che non si salta.
  const adesso = page.getByTestId("avvio-adesso");
  await expect(adesso).toContainText("Aggiungi le persone");
  await expect(adesso.getByRole("button", { name: "Per ora va bene così" })).toHaveCount(0);
  await adesso.getByRole("link").click();
  await expect(page).toHaveURL(/\/settings\/people/);
  await page.goBack();

  // Un collega basta a far avanzare; i comitati con una persona sola e le norme non verificate restano aperti, e lo dicono.
  await expect(page.getByTestId("passo-bodies-stato")).toContainText("meno di due persone");
  await expect(page.getByTestId("passo-regulations-stato")).toContainText("nessuno ha ancora verificato");
  await page.getByTestId("passo-code").getByRole("link").click();
  await expect(page).toHaveURL(/\/devsecops\/vulnerabilities\/prepare/);

  // La prova finale si fa nella pagina, e dice che cosa manca con il collegamento per sistemarlo.
  await page.goto("/settings/setup");
  await page
    .getByTestId("passo-trial")
    .getByRole("button", { name: /Fai la prova/ })
    .click();
  const prova = page.getByTestId("avvio-prova");
  await prova.getByRole("button", { name: "Prova l'iter" }).click();
  await expect(prova.getByRole("status")).toContainText("Manca ancora qualcosa");
  await expect(prova.getByRole("link", { name: "Risolvi" }).first()).toBeVisible();
  await expect(page.getByTestId("passo-trial")).toHaveAttribute("data-done", "false");
  await photo(page, "avvio-prova");
});

test("che cosa ha portato: i testi normativi si segnano verificati da qui", async ({ page }) => {
  await login(page, "avvio", "avvio");
  await page.goto("/settings/setup");
  await page
    .getByTestId("passo-start")
    .getByRole("link", { name: /Che cosa ha portato/ })
    .click();
  await expect(page).toHaveURL(/tab=applied/);
  const cat = page.getByTestId("catalogo-dora");
  await expect(cat).toHaveAttribute("data-unverified", "true");
  await cat.getByRole("button", { name: /Segna come verificato/ }).click();
  await expect(page.getByTestId("catalogo-dora")).toHaveAttribute("data-unverified", "false");
  await expect(page.getByTestId("catalogo-nis2")).toHaveAttribute("data-unverified", "true");
  await photo(page, "avvio-portato");
});

test("prima richiesta: il passo si completa e lo stato vuoto sparisce", async ({ page, playwright, baseURL }) => {
  const { req, me } = await apiAs(playwright, baseURL!, "avvio", "avvio");
  await call(req, "POST", "/api/v1/demand/requests", {
    title: "Prima richiesta del primo avvio",
    description: "Creata dal test end-to-end.",
    sponsor_id: me.active_tenant!.member_id,
    fields: { urgenza: "Media" },
  });
  await login(page, "avvio", "avvio");
  await page.goto("/settings/setup");
  await expect(page.getByTestId("passo-trial")).toHaveAttribute("data-done", "true");
  await page.goto("/requests");
  await expect(page.getByTestId("lista-vuota")).toHaveCount(0);
  await expect(page.getByText("Prima richiesta del primo avvio").first()).toBeVisible();
});

test("ripristina il pacchetto di partenza: un processo modificato torna all'originale, con anteprima e conferma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "avvio", "avvio");
  const key = "demand_standard";
  await login(page, "avvio", "avvio");
  await page.goto("/settings/setup?tab=applied");
  await expect(page.getByTestId(`processo-${key}`)).toHaveAttribute("data-state", "original");
  await expect(page.getByTestId(`processo-${key}`).getByRole("button", { name: /Ripristina/ })).toHaveCount(0);

  // Qualcuno modifica la prima fase e pubblica.
  const proc = await call<{ current: { phases: { description?: string }[] } }>(req, "GET", `/api/v1/processes/${key}`);
  proc.current.phases[0].description = "Fase cambiata dal test";
  await call(req, "PUT", `/api/v1/processes/${key}/draft`, { definition: proc.current, notes: "Modifica del test" });
  await call(req, "POST", `/api/v1/processes/${key}/publish`, { notes: "Modifica del test" });

  await page.reload();
  const riga = page.getByTestId(`processo-${key}`);
  await expect(riga).toHaveAttribute("data-state", "modified");
  await riga.getByRole("button", { name: /Ripristina il pacchetto di partenza/ }).click();
  const panel = riga.getByTestId("ripristino-pannello");
  await expect(panel).toBeVisible();
  await expect(panel.getByTestId("ripristino-differenza").first()).toContainText("Fase cambiata dal test");
  // Non ha ancora fatto niente.
  const ancora = await call<{ processes: { key: string; state: string }[] }>(req, "GET", "/api/v1/setup/applied");
  expect(ancora.processes.find((p) => p.key === key)!.state).toBe("modified");

  await panel.getByRole("button", { name: "Annulla" }).click();
  await expect(riga.getByTestId("ripristino-pannello")).toHaveCount(0);
  await riga.getByRole("button", { name: /Ripristina il pacchetto di partenza/ }).click();
  await riga.getByRole("button", { name: "Conferma il ripristino" }).click();
  await expect(riga).toHaveAttribute("data-state", "original");
  await expect(riga).toContainText(/ripristinato (il |l')/);
});

test("telefono a 375 px: niente scorrimento orizzontale e bersagli da 44 px", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "avvio", "avvio");
  for (const tab of ["start", "list", "applied"]) {
    await page.goto(`/settings/setup?tab=${tab}`);
    await expect(page.getByRole("heading", { name: "Inizia da qui" })).toBeVisible();
    await networkStalled(page, 2500);
    await expectNoHorizontalScroll(page);
    await photo(page, `avvio-telefono-${tab}`);
  }
  await page.goto("/settings/setup?tab=list");
  const passo = page.getByTestId("passo-modules").getByRole("link");
  await expect(passo.first()).toBeVisible();
  for (const l of await passo.all()) expect((await l.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
});
