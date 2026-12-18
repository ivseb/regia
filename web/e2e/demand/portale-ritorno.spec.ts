// Portale (verifica di usabilità B4 e G17): la richiesta rimandata al richiedente mostra «Perché è tornata da
// te» e si modifica con il modulo già compilato, poi si reinvia; la voce del catalogo fa scegliere lo sponsor
// al richiedente, che lo cerca per nome nel modulo.
import { test, expect } from "@playwright/test";
import { apiAs, call, compilaUnita, login, newRequest, uniq } from "../fixtures";

test("richiesta rimandata: perché è tornata, modifica con il modulo e nuovo invio", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Archivio dei contratti");
  const { id, key } = await newRequest(ric.req, title);
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  const motivo = "Manca il volume annuo dei contratti: aggiungilo nella descrizione.";
  await call(dm.req, "POST", `/api/v1/elements/${id}/transitions`, { to: "Bozza", comment: motivo });
  await dm.req.dispose();

  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  const why = page.getByRole("region", { name: "Perché è tornata da te" });
  await expect(why).toContainText(motivo);
  await expect(why).toContainText("passando da «Inviata»");
  await expect(page.getByText("puoi modificarla e inviarla quando è pronta")).toBeVisible();

  // Il modulo si riapre già compilato.
  await page.getByRole("button", { name: "Modifica la richiesta" }).click();
  await expect(page.getByRole("heading", { name: "Modifica la richiesta", level: 1 })).toBeVisible();
  const titolo = page.getByRole("textbox", { name: /In una riga, cosa ti serve/ });
  await expect(titolo).toHaveValue(title);
  const bisogno = page.getByRole("textbox", { name: /Raccontaci il bisogno/ });
  await expect(bisogno).toHaveValue("Richiesta creata dai test end-to-end.");
  await bisogno.fill("Richiesta creata dai test end-to-end. Volume annuo: 4.000 contratti.");
  const salva = page.getByRole("button", { name: "Salva le modifiche" });
  const next = page.getByRole("button", { name: "Avanti" });
  for (let i = 0; i < 6 && !(await salva.isVisible()); i++) await next.click();
  await expect(page.getByRole("heading", { name: "Controlla e invia", level: 2 })).toBeVisible();
  await expect(page.getByText("Volume annuo: 4.000 contratti.")).toBeVisible();
  await salva.click();
  // Descrizione o unità mancanti: prima dell'invio il portale chiede conferma.
  await page
    .getByRole("button", { name: "Invia lo stesso" })
    .click({ timeout: 2000 })
    .catch(() => undefined);

  await expect(page.getByRole("status").filter({ hasText: "Modifiche salvate" })).toBeVisible();
  await expect(page.getByText("Volume annuo: 4.000 contratti.")).toBeVisible();
  // Reinvio: senza risposta non si reinvia, la domanda ha il suo campo (C13); poi il riquadro sparisce.
  const risposta = page.getByTestId("portale-risposta-rimando");
  await expect(risposta.getByRole("button", { name: "Rispondi e reinvia" })).toBeDisabled();
  await risposta.getByRole("textbox").fill("Ho aggiunto il volume annuo nella descrizione.");
  await risposta.getByRole("button", { name: "Rispondi e reinvia" }).click();
  // Descrizione o unità mancanti: prima dell'invio il portale chiede conferma.
  await page
    .getByRole("button", { name: "Invia lo stesso" })
    .click({ timeout: 2000 })
    .catch(() => undefined);
  await expect(page.getByRole("region", { name: "Perché è tornata da te" })).toHaveCount(0);
  // La domanda e la risposta restano sulla richiesta (C13).
  const storia = page.getByTestId("portale-domande-storia");
  await expect(storia).toContainText(motivo);
  await expect(storia).toContainText("Ho aggiunto il volume annuo nella descrizione.");
  await expect(page.getByRole("button", { name: "Modifica la richiesta" })).toHaveCount(0);
  // Dopo l'invio «Modifiche salvate. Quando è pronta, inviala.» non resta.
  await expect(page.getByText("Modifiche salvate")).toHaveCount(0);
  const adm = await apiAs(playwright, baseURL!, "admin");
  await expect.poll(async () => (await call(adm.req, "GET", `/api/v1/elements/${id}`)).element.state).toBe("Inviata");
  await adm.req.dispose();
});

test("sponsor: la voce lo fa scegliere al richiedente, che lo cerca per nome", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const label = uniq("Richiesta con sponsor");
  const entry = await call<{ key: string }>(admin.req, "POST", "/api/v1/portal/catalog", {
    label,
    type: "business_request",
    category: "Prove",
  });

  // L'amministratore sceglie «Lo indica il richiedente nel modulo» e pubblica.
  await login(page, "admin");
  await page.goto("/configurazione/portale");
  await page.getByRole("button", { name: `Modifica ${label}`, exact: true }).click();
  await expect(page.getByRole("heading", { name: label, level: 2 })).toBeVisible();
  const sezione = page.getByRole("region", { name: "Sponsor" });
  await expect(sezione.getByRole("radio", { name: /Lo indica il demand manager/ })).toBeChecked();
  await sezione.getByRole("radio", { name: /Lo indica il richiedente nel modulo/ }).check();
  await page.getByRole("button", { name: "Pubblica" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "Pubblicato: chi apre il portale vede già il modulo nuovo" }),
  ).toBeVisible();

  // Il richiedente cerca lo sponsor per nome nel primo passo e lo ritrova nel riepilogo.
  await page.context().clearCookies();
  await login(page, "richiedente");
  await page.goto(`/portale/nuova?tipo=${entry.key}`);
  await expect(page.getByRole("heading", { name: label, level: 1 })).toBeVisible();
  const title = uniq("Firma digitale dei verbali");
  await page.getByRole("textbox", { name: /In una riga, cosa ti serve/ }).fill(title);
  await page.getByRole("searchbox", { name: "Sponsor" }).fill("Marta");
  await page.getByRole("list", { name: "Persone trovate" }).getByRole("button", { name: "Marta Ferri" }).click();
  await expect(page.getByRole("group", { name: "Sponsor" })).toContainText("Marta Ferri");
  await page.getByRole("textbox", { name: /Raccontaci il bisogno/ }).fill("Un bisogno scritto dal test.");
  const next = page.getByRole("button", { name: "Avanti" });
  const controlla = page.getByRole("heading", { name: "Controlla e invia", level: 2 });
  for (let i = 0; i < 6 && !(await controlla.isVisible()); i++) {
    await compilaUnita(page);
    await next.click();
  }
  await expect(page.getByRole("definition").filter({ hasText: "Marta Ferri" })).toBeVisible();
  await page.getByRole("button", { name: /^Invia/ }).click();
  // Descrizione o unità mancanti: prima dell'invio il portale chiede conferma.
  await page
    .getByRole("button", { name: "Invia lo stesso" })
    .click({ timeout: 2000 })
    .catch(() => undefined);
  await expect(page).toHaveURL(/\/portale\/richieste\/[A-Z]+-\d+/);
  const key = /[A-Z]+-\d+$/.exec(new URL(page.url()).pathname)![0];
  const chi = page.getByRole("complementary", { name: "Riepilogo" });
  await expect(chi.getByText("Marta Ferri")).toBeVisible();
  await expect(page.getByTestId("sponsor-note")).toHaveCount(0);

  const d = await call(admin.req, "GET", `/api/v1/elements/${key}`);
  const sponsors = (d.stakeholders as { role: string; member_name?: string; name?: string }[]).filter(
    (s) => s.role === "sponsor",
  );
  expect(sponsors).toHaveLength(1);
  // La voce di prova si spegne: non resta nel catalogo degli altri test.
  await call(admin.req, "PUT", `/api/v1/portal/catalog/${entry.key}`, { active: false });
  await admin.req.dispose();
});
