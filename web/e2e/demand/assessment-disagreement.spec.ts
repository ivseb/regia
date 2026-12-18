// Disaccordo sull'esito di una valutazione: chi l'ha chiesta non è d'accordo, la valutazione sale al responsabile
// del team, che la trova in «Da fare» e conferma o cambia l'esito. Screenshot a 1440 e 375 px da guardare a occhio.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, mostraTutteDaFare, newRequest, uniq } from "../fixtures";

async function foto(page: Page, nome: string) {
  for (const [w, h, tag] of [
    [1440, 1000, "1440"],
    [375, 900, "375"],
  ] as const) {
    await page.setViewportSize({ width: w, height: h });
    await expectNoHorizontalScroll(page);
    await page.screenshot({ path: test.info().outputPath(`${nome}-${tag}.png`), fullPage: true });
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
}

test("disaccordo sull'esito: sale al responsabile del team, che cambia l'esito", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const { req: dm } = await apiAs(playwright, baseURL!, "dm");
  const { req: esamina } = await apiAs(playwright, baseURL!, "compliance");
  const { req: capo, me: capoMe } = await apiAs(playwright, baseURL!, "lead");
  const sfx = Math.random().toString(36).slice(2, 7);

  // Un team suo, con lo stesso gruppo di chi esamina i pareri di conformità e un responsabile: il livello sopra.
  const cfg = await call(admin, "GET", "/api/v1/review-config");
  const base = cfg.teams.find(
    (x: { name: string }) => x.name === cfg.types.find((y: { key: string }) => y.key === "parere_compliance").team,
  );
  const teamName = `Pareri ${sfx}`;
  await call(admin, "POST", "/api/v1/review-config/teams", {
    key: `pareri_${sfx}`,
    name: teamName,
    group_id: base.group_id,
    lead_id: capoMe.active_tenant!.member_id,
  });
  const tpl = `disaccordo_${sfx}`;
  await call(admin, "PUT", `/api/v1/review-config/templates/${tpl}/draft`, {
    definition: {
      name: `Parere ${sfx}`,
      sections: [
        {
          key: "g",
          title: "Generale",
          questions: [{ key: "nuovo", label: "È un sistema nuovo?", type: "yes_no", required: true }],
        },
      ],
    },
  });
  await call(admin, "POST", `/api/v1/review-config/templates/${tpl}/publish`, {});
  await call(admin, "POST", "/api/v1/review-config/types", {
    key: tpl,
    name: `Parere ${sfx}`,
    team: teamName,
    scope: "request",
    mandatory: true,
    template_key: tpl,
    outcomes: [
      { key: "ok", label: "Favorevole", polarity: "positive" },
      { key: "no", label: "Non favorevole", polarity: "negative" },
    ],
  });

  // Chi governa la domanda chiede il parere; il team conclude con esito non favorevole.
  const br = await newRequest(dm, uniq("Portale dei sinistri"), { send: false });
  const opened = await call(dm, "POST", `/api/v1/elements/${br.key}/reviews`, { type: tpl });
  const rk = opened.review.key as string;
  await call(dm, "PUT", `/api/v1/reviews/${rk}/answers`, { answers: { nuovo: true } });
  await call(dm, "POST", `/api/v1/elements/${opened.element.id}/transitions`, { to: "Inviata al team" });
  await call(esamina, "POST", `/api/v1/elements/${opened.element.id}/transitions`, { to: "In esame" });
  await call(esamina, "POST", `/api/v1/reviews/${rk}/decision`, {
    outcome: "no",
    note: "Il sistema duplica una funzione che c'è già.",
  });

  // Chi l'ha chiesta non è d'accordo: lo dice, con il perché.
  await login(page, "dm");
  await page.goto(`/valutazioni/${rk}`);
  const box = page.getByTestId("disaccordo");
  await box.getByTestId("disaccordo-apri").click();
  await expect(box.getByTestId("disaccordo-invia")).toBeDisabled();
  await box.getByTestId("disaccordo-nota").fill("Il sistema nuovo **sostituisce** i due vecchi: non duplica niente.");
  await box.getByTestId("disaccordo-invia").click();
  await expect(box.getByTestId("disaccordo-stato")).toContainText(
    "In attesa della decisione: decide il responsabile del team",
  );
  await expect(box.getByTestId("disaccordo-stato")).toContainText(teamName);
  await expect(box.getByTestId("disaccordo-apri")).toHaveCount(0);
  await expect(box.getByTestId("disaccordo-decisione")).toHaveCount(0);
  await foto(page, "disaccordo-aperto");

  // Il responsabile lo trova in «Da fare» e decide.
  await login(page, "lead");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const riga = page
    .locator("div")
    .filter({ has: page.getByRole("link", { name: rk, exact: true }) })
    .filter({ has: page.getByRole("link", { name: "Decidi", exact: true }) })
    .last();
  await expect(riga).toContainText("Disaccordo da decidere");
  await riga.getByRole("link", { name: "Decidi" }).click();
  await expect(page).toHaveURL(new RegExp(`/valutazioni/${rk}`));
  const decisione = page.getByTestId("disaccordo-decisione");
  await expect(decisione.getByTestId("disaccordo-decidi")).toHaveText("Conferma l'esito");
  await expect(decisione.getByTestId("disaccordo-decidi")).toBeDisabled();
  await decisione.getByTestId("disaccordo-esito-ok").check();
  await decisione.getByTestId("disaccordo-motivo").fill("La sostituzione è nel piano: l'esito diventa favorevole.");
  await expect(decisione.getByTestId("disaccordo-decidi")).toHaveText("Cambia l'esito");
  await foto(page, "disaccordo-da-decidere");
  await decisione.getByTestId("disaccordo-decidi").click();
  await expect(page.getByTestId("disaccordo-stato")).toContainText(
    "Esito cambiato: da «Non favorevole» a «Favorevole».",
  );
  await expect(page.getByTestId("disaccordo-decisione")).toHaveCount(0);
  // Sotto l'esito nuovo c'è la motivazione di chi ha deciso sul disaccordo; quella di prima resta col disaccordo.
  await expect(page.getByTestId("esito-deciso")).toContainText("La sostituzione è nel piano");
  await expect(page.getByTestId("esito-deciso")).not.toContainText("duplica una funzione");
  await expect(page.getByTestId("disaccordo")).toContainText("Esito di prima: «Non favorevole»");
  await expect(page.getByTestId("disaccordo")).toContainText("duplica una funzione");
  await foto(page, "disaccordo-deciso");

  // Deciso: chi l'ha chiesta legge la decisione e non può riaprire il disaccordo.
  await login(page, "dm");
  await page.goto(`/valutazioni/${rk}`);
  await expect(page.getByTestId("disaccordo-stato")).toContainText("Esito cambiato");
  await expect(page.getByTestId("disaccordo-apri")).toHaveCount(0);
  for (const r of [admin, dm, esamina, capo]) await r.dispose();
});
