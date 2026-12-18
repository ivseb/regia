// Verifica di usabilità, C16, C17, C33, C37, C39:
// - «Non mi serve più» nella richiesta del portale: ritira subito (con conferma) in Inviata, dalla presa in carico
//   chiede di chiuderla e chi la segue la trova in «Da fare»;
// - «Proponi al comitato» sulla richiesta: il segretario la trova in «Da fare» e la aggiunge alla seduta, con la
//   domanda e la descrizione breve.
import { test, expect } from "@playwright/test";
import {
  advance,
  apiAs,
  call,
  expectNoHorizontalScroll,
  login,
  mostraTutteDaFare,
  newRequest,
  scegli,
  uniq,
} from "../fixtures";

test("richiedente: in Inviata ritira con conferma, e può riprenderla con conferma", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(ric.req, uniq("Badge ospiti"));
  await ric.req.dispose();
  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  await page.getByTestId("ritiro-apri").click();
  const form = page.getByRole("form", { name: "Ritirare la richiesta" });
  await expect(form).toContainText("la devi inviare di nuovo a mano");
  await form.getByLabel(/Perché la ritiri/).fill("Il bisogno è passato.");
  await form.getByRole("button", { name: "Ritira la richiesta" }).click();
  await expect(page.getByText("Ritirata", { exact: false }).first()).toBeVisible();
  // «Riprendi» chiede conferma e dice che torna in Bozza.
  await page.getByRole("button", { name: "Riprendi" }).click();
  const conferma = page.getByTestId("riprendi-conferma");
  await expect(conferma).toContainText("torna in Bozza");
  await conferma.getByRole("button", { name: "Sì, riprendila" }).click();
  await expect(page.getByRole("button", { name: "Modifica la richiesta" })).toBeVisible();
});

test("richiedente: dalla presa in carico chiede di chiuderla, il demand manager la chiude da «Da fare»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(ric.req, uniq("Cruscotto ordini"));
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage");

  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  await page.getByTestId("ritiro-apri").click();
  const form = page.getByRole("form", { name: "Chiedere di chiudere la richiesta" });
  await expect(form).toContainText("non puoi ritirarla da solo");
  const invia = form.getByRole("button", { name: "Chiedi di chiuderla" });
  await expect(invia).toBeDisabled();
  await form.getByLabel("Perché non ti serve più?").fill("Lo ha già fatto un altro reparto.");
  await invia.click();
  await expect(page.getByTestId("ritiro-chiesto")).toContainText(/Hai chiesto di chiuderla (il |l')/);
  await expect(page.getByTestId("ritiro-chiesto")).toContainText("la decide");
  await page.context().clearCookies();

  await login(page, "dm");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const voce = page.getByTestId("dafare-close_asked").filter({ hasText: key }).locator("xpath=ancestor::li");
  await expect(voce).toContainText("Lo ha già fatto un altro reparto.");
  await voce.getByRole("button", { name: "Chiudi la richiesta" }).click();
  await voce.getByRole("form").getByRole("button", { name: "Chiudi la richiesta" }).click();
  await expect(page.getByTestId("dafare-close_asked").filter({ hasText: key })).toHaveCount(0);
  const adm = await apiAs(playwright, baseURL!, "admin");
  await expect.poll(async () => (await call(adm.req, "GET", `/api/v1/elements/${id}`)).element.state).toBe("Ritirata");
  await adm.req.dispose();
  await dm.req.dispose();
});

test("comitato: la richiesta si propone, il segretario la aggiunge alla seduta con domanda e descrizione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const meId = (await call(admin.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  const nome = uniq("Comitato prove");
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: nome,
    kind: "steering",
    chair_id: meId,
    secretary_id: meId,
    members: [{ member_id: meId }],
  });
  const meeting = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: uniq("Seduta prove"),
    scheduled_at: new Date(Date.now() + 10 * 86_400_000).toISOString(),
    location: "Sala B",
    propose: false,
  });
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(ric.req, uniq("Archivio verbali"));
  await ric.req.dispose();

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  // «Proponi al comitato…» è un'azione secondaria: sta nel menu «Altro».
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByTestId("proponi-comitato-apri").click();
  const form = page.getByRole("form", { name: "Proponi al comitato" });
  await scegli(form.getByRole("combobox", { name: "Comitato" }), new RegExp(nome));
  await expect(form).toContainText("La mette all'ordine del giorno il segretario");
  await form.getByLabel("Che cosa chiedi di decidere?").fill("Approvare il budget di 90.000 euro.");
  await form.getByRole("button", { name: "Invia la proposta" }).click();
  await expect(page.getByTestId("proposta-open")).toContainText("la mette all'ordine del giorno il segretario");
  await page.context().clearCookies();

  // Il segretario (qui l'amministratore) la trova in «Da fare» e la aggiunge.
  await login(page, "admin");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const voce = page.getByTestId("dafare-meeting_proposal").filter({ hasText: key }).locator("xpath=ancestor::li");
  await expect(voce).toContainText("Approvare il budget di 90.000 euro.");
  await voce.getByRole("button", { name: "Aggiungila alla prossima seduta" }).click();
  await expect(page.getByTestId("dafare-fatto")).toContainText(key);

  // Il punto in seduta porta la domanda e la descrizione breve.
  await page.goto(`/governance/sedute/${meeting.id}`);
  await expect(page.getByTestId("punto-domanda")).toContainText("Approvare il budget di 90.000 euro.");
  await expect(page.getByTestId("punto-sintesi")).toContainText("Richiesta creata dai test end-to-end.");
  await expectNoHorizontalScroll(page);
  await admin.req.dispose();
});

test("telefono: la richiesta nel portale con «Non mi serve più» entra in 375 px", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(ric.req, uniq("Richiesta telefono"));
  await ric.req.dispose();
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  // C1: chi è in più organizzazioni ha il selettore nella testata del portale, su una riga.
  const org = page.getByRole("banner").getByRole("combobox", { name: "Organizzazione" });
  await expect(org).toBeVisible();
  expect((await page.getByRole("banner").boundingBox())!.height).toBeLessThan(76);
  const apri = page.getByTestId("ritiro-apri");
  await expect(apri).toBeVisible();
  expect((await apri.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await apri.click();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/ritiro-375.png", fullPage: true });
});
