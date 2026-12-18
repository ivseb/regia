// Portale del richiedente, verifica di usabilità: chiarimento chiesto da chi segue la richiesta (C11, C12), una sola
// lista di bozze in home (C2), «Correggi» dopo l'invio (C15), date dei passi e cosa serve da te (B1, B7). Anche a 375 px.
import { test, expect } from "@playwright/test";
import { advance, apiAs, expectNoHorizontalScroll, login, mostraTuttoPortale, newRequest, uniq } from "../fixtures";

test("il demand manager chiede un chiarimento, il richiedente lo vede in cima e risponde dal portale", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Cruscotto ordini");
  const { id, key } = await newRequest(ric.req, title);
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage");
  await dm.req.dispose();

  // Lato demand manager: l'azione c'è sulla richiesta, in una fase che non è «Inviata».
  await login(page, "dm");
  await page.goto(`/e/${key}`);
  // «Chiedi un chiarimento» è nel menu «Altro»; il riquadro si apre con il campo della domanda.
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByRole("menuitem", { name: "Chiedi un chiarimento" }).click();
  const box = page.getByTestId("chiedi-chiarimento");
  await box.getByRole("textbox", { name: "Che cosa vuoi chiedere" }).fill("Quante persone useranno il cruscotto?");
  await box.getByRole("button", { name: "Invia la domanda" }).click();
  await expect(box.getByText("Senza risposta")).toBeVisible();

  // Lato richiedente: in home è in evidenza, nella pagina è in cima con il campo per rispondere.
  await page.context().clearCookies();
  await login(page, "richiedente");
  await page.goto("/portale");
  await mostraTuttoPortale(page);
  const tornate = page.getByTestId("portale-tornate");
  await expect(tornate).toContainText("Ti hanno fatto una domanda");
  await tornate.getByRole("link", { name: `Rispondi alla domanda su ${title}` }).click();
  const domande = page.getByTestId("portale-domande");
  await expect(domande).toContainText("Quante persone useranno il cruscotto?");
  await expect(domande).toContainText("La risposta arriva a");
  // Le domande vengono prima del resto: il riquadro sta sopra al percorso.
  const yBox = (await domande.boundingBox())!.y;
  const yPercorso = (await page.getByRole("region", { name: "A che punto è" }).boundingBox())!.y;
  expect(yBox).toBeLessThan(yPercorso);
  // Date dei passi e cosa serve da te (B1, B7).
  await expect(domande.getByText("Cosa serve da te")).toBeVisible();
  await expect(page.getByText(/Per ora non devi fare niente|Per ora niente/)).toHaveCount(0);
  await page.screenshot({ path: "test-results/portale-chiarimento-1440.png", fullPage: true });
  // A 375 px la domanda è nella prima schermata, senza scorrimento orizzontale.
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(domande).toBeVisible();
  expect((await domande.boundingBox())!.y).toBeLessThan(812);
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/portale-chiarimento-domanda-375.png" });
  await page.setViewportSize({ width: 1400, height: 900 });
  await domande.getByRole("textbox", { name: "La tua risposta" }).fill("Circa 40 persone.");
  await domande.getByRole("button", { name: "Rispondi" }).click();
  await expect(page.getByTestId("portale-domande")).toHaveCount(0);
  const storia = page.getByTestId("portale-domande-storia");
  await expect(storia).toContainText("Quante persone useranno il cruscotto?");
  await expect(storia).toContainText("Circa 40 persone.");

  // A 375 px la domanda sta nella prima schermata e non c'è scorrimento orizzontale.
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(`/portale/richieste/${key}`);
  await expect(page.getByTestId("portale-domande-storia")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: "test-results/portale-chiarimento-375.png", fullPage: true });

  // Chi ha chiesto vede la risposta nella sua pagina.
  await page.context().clearCookies();
  await page.setViewportSize({ width: 1400, height: 900 });
  await login(page, "dm");
  await page.goto(`/e/${key}`);
  await expect(page.getByTestId("chiedi-chiarimento").getByTestId("chiarimento-risposto")).toContainText(
    "Circa 40 persone.",
  );
});

test("home del portale: una sola lista di bozze, e la richiesta inviata si segnala da correggere", async ({
  page,
  playwright,
  baseURL,
}) => {
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const bozza = uniq("Badge ospiti");
  await newRequest(ric.req, bozza, { send: false });
  const inviata = uniq("Stampante piano terra");
  const { key } = await newRequest(ric.req, inviata);
  await ric.req.dispose();

  await login(page, "richiedente");
  await page.goto("/portale");
  await mostraTuttoPortale(page);
  // La richiesta ancora da inviare sta con le bozze, non tra le richieste; le carte non ripetono le bozze.
  await expect(page.getByRole("region", { name: "Bozze" }).getByText(bozza)).toBeVisible();
  await expect(page.getByRole("region", { name: "Le mie richieste" }).getByText(bozza)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Le mie richieste" }).getByText(inviata)).toBeVisible();
  await expect(page.getByRole("button", { name: "Ricomincia" })).toHaveCount(0);

  // Inviata: il blocco del richiedente tiene il modulo chiuso, ma non si resta senza strada: «Segnala una correzione».
  await page.goto(`/portale/richieste/${key}`);
  await page.getByTestId("correzione-apri").click();
  await page
    .getByRole("textbox", { name: "Che cosa va corretto" })
    .fill("Il piano giusto è il primo, non il piano terra.");
  await page.getByRole("button", { name: "Invia la segnalazione" }).click();
  await expect(page.getByTestId("correzione-segnalata")).toBeVisible();
  await expectNoHorizontalScroll(page);
});
