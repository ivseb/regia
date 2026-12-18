// Valutazione con questionario: il demand manager compila e invia, il team Compliance la
// trova nell'inbox, la prende in esame e registra l'esito.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";

test("valutazione: compila il questionario, poi il team decide", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Esternalizzazione del servizio paghe");
  const { id } = await newRequest(req, title);
  await req.dispose();
  const { req: dm } = await apiAs(playwright, baseURL!, "dm");
  const opened = await call(dm, "POST", `/api/v1/elements/${id}/reviews`, { type: "parere_compliance" });
  const rk = opened.review.key as string;
  await dm.dispose();

  // Compilazione.
  await login(page, "dm");
  await page.goto(`/valutazioni/${rk}`);
  await expect(page.getByRole("heading", { name: "Parere compliance e DORA", level: 1 })).toBeVisible();
  const send = page.getByRole("button", { name: "Invia al team" });
  await expect(send).toBeDisabled();
  await expect(page.getByText("mancano risposte obbligatorie nel questionario")).toBeVisible();
  await page
    .getByRole("radiogroup", { name: /Coinvolge un fornitore ICT nuovo/ })
    .getByRole("radio", { name: "Sì" })
    .click();
  const supplier = page.getByRole("textbox", { name: /fornitore/i });
  if (await supplier.count()) await supplier.first().fill("Centro elaborazione paghe esterno");
  await expect(send).toBeEnabled();
  await send.click();
  await expect(page.getByText(/Fase: Inviata al team/).first()).toBeVisible();

  // Il team Compliance la trova tra le sue e decide.
  await page.context().clearCookies();
  await login(page, "compliance");
  await page.goto("/valutazioni");
  const link = page.getByRole("link", { name: new RegExp(rk) }).first();
  await expect(link).toBeVisible();
  await link.click();
  await expect(page).toHaveURL(new RegExp(`/valutazioni/${rk}`));
  await page.getByRole("button", { name: "Prendi in carico" }).click();
  await expect(page.getByText(/Fase: In esame/).first()).toBeVisible();

  // Le prescrizioni proposte dalle risposte vanno accettate o scartate prima dell'esito.
  // Il nuovo fornitore ICT propone l'iscrizione nel registro DORA.
  const record = page.getByRole("button", { name: "Registra l'esito" });
  await expect(page.getByText("Prima accetta o scarta le 1 prescrizioni proposte.")).toBeVisible();
  const proposal = page.getByRole("listitem").filter({ hasText: "registro delle informazioni (art. 28 DORA)" });
  await proposal.getByRole("button", { name: "Accetta" }).click();
  await expect(proposal.getByText(/accettata da Andrea Fontana/)).toBeVisible();
  // Con una prescrizione accettata l'esito "Favorevole" semplice non è ammesso.
  const outcomes = page.getByRole("radiogroup", { name: "Esito" });
  await outcomes.getByRole("radio", { name: "Favorevole", exact: true }).click();
  await expect(page.getByText("Ci sono prescrizioni accettate: scegli un esito con prescrizioni.")).toBeVisible();
  await expect(record).toBeDisabled();
  await outcomes.getByRole("radio", { name: "Favorevole con prescrizioni" }).click();
  await page.getByLabel("Motivazione").fill("Fornitore conforme: contratto con le clausole DORA.");
  await record.click();
  await expect(record).toHaveCount(0);
  await expect(page.getByText(/Andrea Fontana ·/)).toBeVisible();
  await expect(page.getByText("Favorevole con prescrizioni").first()).toBeVisible();
});

// L'esito diventa un dato dell'elemento: il tipo dice quale campo scrivere (configurazione, anche a 375 px),
// il punteggio propone un esito e sceglierne un altro chiede la motivazione.
test("valutazione a punteggio: cosa scrive sull'elemento e forzatura motivata", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const cfg = await call(admin, "GET", "/api/v1/review-config");
  const team = cfg.types.find((x: { key: string }) => x.key === "parere_compliance").team as string;
  const fields = await call(admin, "GET", "/api/v1/types/business_request/fields");
  const urgenza = fields.items.find((f: { key: string }) => f.key === "urgenza");
  const options = urgenza.options.map((o: { name: string }) => o.name) as string[];
  const id = uniq("dim")
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "_")
    .slice(0, 40);
  const tpl = `quest_${id}`;
  await call(admin, "PUT", `/api/v1/review-config/templates/${tpl}/draft`, {
    definition: {
      name: `Dimensione ${id}`,
      sections: [
        {
          key: "g",
          title: "Generale",
          questions: [{ key: "utenti", label: "Quanti utenti?", type: "scale", min: 1, max: 5, required: true }],
        },
      ],
      scoring: {
        thresholds: [
          { min: 0, outcome: "piccolo" },
          { min: 75, outcome: "grande" },
        ],
      },
    },
  });
  await call(admin, "POST", `/api/v1/review-config/templates/${tpl}/publish`, {});
  const outcomes = [
    { key: "piccolo", label: "Piccolo", polarity: "positive" },
    { key: "grande", label: "Grande", polarity: "positive" },
  ];
  await call(admin, "POST", "/api/v1/review-config/types", {
    key: id,
    name: `Dimensione ${id}`,
    team,
    scope: "request",
    template_key: tpl,
    outcomes,
    output_fields: [
      { source: "outcome", field: "urgenza", map: { piccolo: options[0], grande: options[options.length - 1] } },
    ],
  });

  // Configurazione: la sezione «Cosa scrive sull'elemento» c'è, con la frase e senza scorrimento orizzontale a 375 px.
  await login(page, "admin");
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/configurazione/valutazioni?tab=tipi");
  const tipo = page
    .getByRole("listitem")
    .filter({ hasText: `Dimensione ${id}` })
    .filter({ has: page.getByTestId("scrive-sull-elemento") })
    .last();
  const filtro = page.getByRole("checkbox", { name: /Solo tipi attivi senza apertura automatica/ });
  await filtro.check();
  await expect(tipo.getByTestId("scrive-sull-elemento")).toContainText("Urgenza");
  await filtro.uncheck();
  await tipo.getByRole("button", { name: "Modifica" }).click();
  const uscite = page.getByTestId("uscite");
  await expect(uscite.getByText("Quando la valutazione si conclude, scrivi nel campo")).toBeVisible();
  await expect(uscite.getByText("Se l'esito è «Grande», scrivi")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1280, height: 800 });

  // Il giro: il punteggio pieno propone «Grande»; scegliere «Piccolo» senza motivo non si può.
  const { req: rq } = await apiAs(playwright, baseURL!, "richiedente");
  const { id: reqId } = await newRequest(rq, uniq("Nuovo portale"));
  await rq.dispose();
  const opened = await call(admin, "POST", `/api/v1/elements/${reqId}/reviews`, { type: id });
  const rk = opened.review.key as string;
  await call(admin, "PUT", `/api/v1/reviews/${rk}/answers`, { answers: { utenti: 5 } });
  await call(admin, "POST", `/api/v1/elements/${opened.element.id}/transitions`, { to: "Inviata al team" });
  await admin.dispose();
  await page.context().clearCookies();
  await login(page, "compliance");
  await page.goto(`/valutazioni/${rk}`);
  await page.getByRole("button", { name: "Prendi in carico" }).click();
  await expect(page.getByText(/Fase: In esame/).first()).toBeVisible();
  const outcomesBox = page.getByRole("radiogroup", { name: "Esito" });
  const record = page.getByRole("button", { name: "Registra l'esito" });
  await outcomesBox.getByRole("radio", { name: "Piccolo" }).click();
  await expect(
    page.getByText(
      "Il punteggio propone «Grande» e tu scegli «Piccolo»: la motivazione è obbligatoria e resta nella storia.",
    ),
  ).toBeVisible();
  await expect(record).toBeDisabled();
  await page.getByTestId("esito-nota").fill("Parte con un solo reparto.");
  await expect(record).toBeEnabled();
  await record.click();
  await expect(record).toHaveCount(0);
  // Il campo della richiesta è stato scritto dalla valutazione.
  const { req: again } = await apiAs(playwright, baseURL!, "admin");
  const el = await call(again, "GET", `/api/v1/elements/${reqId}`);
  expect(JSON.stringify(el.custom_fields ?? el.element?.fields)).toContain(options[0]);
  await again.dispose();
});
