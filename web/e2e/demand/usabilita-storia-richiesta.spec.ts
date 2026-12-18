// Verifica di usabilità (L15, L16, C34-C36, L42): la pagina della story per chi ci lavora, quella della richiesta
// per il demand manager, le schede che scorrono e la tabella delle applicazioni colpite a schermo stretto.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, memberId, newRequest, uniq, apriSezione } from "../fixtures";

test("story: un solo «Ho finito», «Chiudi» in «Altro», «Registra ore» in alto e criteri in vista", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const team = uniq("Team storia");
  await call(req, "POST", "/api/v1/teams", { name: team });
  const spaces = await call(req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s: { team: string }) => s.team === team).key as string;
  const story = await call(req, "POST", `/api/v1/work/spaces/${space}/items`, {
    type: "story",
    title: "Ricerca per codice fiscale",
    fields: { punti: 3, criteri_accettazione: "- La ricerca trova il codice in meno di un secondo" },
  });
  await call(req, "PUT", `/api/v1/work/elements/${story.key}/assignee`, {
    member_id: await memberId(req, "Anna Moretti"),
  });
  await advance(req, story.id, "In corso");
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/e/${story.key}`);
  // «Registra ore» sta in alto, prima della descrizione; i criteri sono al centro.
  await expect(page.getByTestId("registra-ore").getByRole("button", { name: "Registra ore" })).toBeVisible();
  await expect(page.getByTestId("criteri-in-vista")).toContainText("meno di un secondo");
  // Un solo pulsante principale; «Chiudi» non è tra i pulsanti in vista ma in «Altro».
  const finito = page.getByRole("button", { name: /^Ho finito: manda in revisione/ });
  await expect(finito).toBeVisible();
  await expect(page.getByRole("button", { name: "Chiudi", exact: true })).toBeHidden();
  await page.getByLabel("Altro: altre azioni sul lavoro").click();
  await expect(page.getByRole("menuitem", { name: "Chiudi", exact: true })).toBeVisible();
  await page.keyboard.press("Escape");

  // Dopo l'invio un messaggio dice dove è andata e chi rivede.
  await finito.click();
  await expect(page.getByTestId("passaggio-fatto")).toContainText(/Passata a «In revisione»/);
  await expect(page.getByTestId("passaggio-fatto")).toContainText(/La rivede/);

  // Le ore si registrano dal pulsante in alto.
  await page.getByTestId("registra-ore").getByRole("button", { name: "Registra ore" }).click();
  await page
    .getByTestId("registra-ore")
    .getByLabel(/^Tempo/)
    .fill("1h 30m");
  await page
    .getByTestId("registra-ore")
    .getByRole("button", { name: /^(Registra|Salva)/ })
    .last()
    .click();
  await expect(page.getByTestId("registra-ore")).toContainText("Ore registrate");
});

test("richiesta: descrizione in cima, graduatoria dopo la valutazione, stima dei costi con «Salvato»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("Archivio delle delibere"));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage");
  await dm.req.dispose();

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  // La descrizione viene prima dei numeri e delle azioni della sintesi.
  const descr = page.locator("#descrizione-scheda");
  const numeri = page.getByText("I numeri per decidere");
  await expect(descr).toBeVisible();
  const yd = (await descr.boundingBox())!.y;
  const yn = (await numeri.boundingBox())!.y;
  expect(yd).toBeLessThan(yn);
  // Mai valutata: niente «8 di 8, sotto la linea di taglio». Senza decisione in attesa i numeri sono chiusi.
  await apriSezione(page, "I numeri per decidere");
  await expect(page.getByText("in graduatoria dopo la valutazione")).toBeVisible();
  await expect(page.getByText("sotto la linea di taglio")).toHaveCount(0);

  // «Dati, stima e budget»: il modulo prende il posto dell'elenco e ha il titolo «Stima dei costi».
  await page.goto(`/e/${key}?scheda=dettagli`);
  const sezione = page.locator('[data-rimedio="estimate"]');
  await sezione.getByRole("button", { name: "Modifica", exact: true }).click();
  const form = page.getByRole("form", { name: "Modifica i dati" });
  await expect(form.getByTestId("stima-dei-costi").getByText("Stima dei costi")).toBeVisible();
  await expect(sezione.locator("dl")).toHaveCount(0);
  await form.getByLabel("Minimo k€").fill("12");
  await form.getByLabel("Massimo k€").fill("18");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(sezione.getByTestId("dati-salvati")).toContainText("Salvato");
  await expect(sezione.locator("dl")).toBeVisible();
});

test("scheda: a telefono la barra scorre fino alla scheda attiva", async ({ page, playwright, baseURL }) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(rq.req, uniq("Scheda attiva"));
  await rq.req.dispose();
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=allegati`);
  const barra = page.getByRole("tablist", { name: "Schede" }).first();
  const attiva = barra.getByRole("tab", { selected: true });
  await expect(attiva).toBeVisible();
  const b = (await barra.boundingBox())!;
  const a = (await attiva.boundingBox())!;
  expect(a.x).toBeGreaterThanOrEqual(b.x - 1);
  expect(a.x + a.width).toBeLessThanOrEqual(b.x + b.width + 1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});
