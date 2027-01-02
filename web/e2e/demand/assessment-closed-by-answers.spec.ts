// Valutazione che nessuno decide: chi la compila legge con quale esito si chiude, la invia ed è finita. Se le risposte
// non bastano la pagina dice che la esamina il team. Ogni prova usa un tipo e un modello suoi.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";

async function answersType(admin: APIRequestContext) {
  const key = `auto_${Math.random().toString(36).slice(2, 7)}`;
  const team = `Pareri ${key}`;
  await call(admin, "POST", "/api/v1/teams", { name: team });
  await call(admin, "PUT", `/api/v1/review-config/templates/${key}/draft`, {
    definition: {
      name: `Parere ${key}`,
      sections: [
        {
          key: "g",
          title: "Generale",
          questions: [
            { key: "maturity", label: "Quanto è matura la soluzione?", type: "scale", min: 1, max: 5, required: true },
          ],
        },
      ],
      scoring: {
        thresholds: [
          { min: 0, outcome: "no" },
          { min: 50, outcome: "ok" },
        ],
      },
    },
  });
  await call(admin, "POST", `/api/v1/review-config/templates/${key}/publish`, {});
  await call(admin, "POST", "/api/v1/review-config/types", {
    key,
    name: `Parere ${key}`,
    team,
    scope: "request",
    mandatory: true,
    template_key: key,
    deciders: "answers",
    outcomes: [
      { key: "ok", label: "Favorevole", polarity: "positive" },
      { key: "no", label: "Non favorevole", polarity: "negative" },
    ],
  });
  return { key, team };
}

test("la valutazione si chiude con l'esito calcolato dalle risposte", async ({ page, playwright, baseURL }) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const { req: dm } = await apiAs(playwright, baseURL!, "dm");
  const { key, team } = await answersType(admin);
  const br = await newRequest(dm, uniq("Portale dei sinistri"), { send: false });
  const rk = (await call(dm, "POST", `/api/v1/elements/${br.key}/reviews`, { type: key })).review.key as string;

  await login(page, "dm");
  await page.goto(`/assessments/${rk}`);
  const note = page.getByTestId("chiusura-risposte");
  await expect(note).toContainText("Mancano ancora risposte");
  await expect(note).toContainText(team);

  await call(dm, "PUT", `/api/v1/reviews/${rk}/answers`, { answers: { maturity: 5 } });
  await page.reload();
  await expect(note).toContainText("nessuno deve esaminarla");
  await expect(note).toContainText("«Favorevole»");
  await page.setViewportSize({ width: 375, height: 900 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 1000 });

  await page.getByRole("button", { name: "Invia e chiudi" }).click();
  await expect(page.getByTestId("esito-deciso")).toContainText("Favorevole");
  await expect(page.getByTestId("chiusa-dalle-risposte")).toContainText("Chiusa dalle risposte");
  await expect(note).toHaveCount(0);
  for (const r of [admin, dm]) await r.dispose();
});

test("la configurazione dice chi decide e avvisa se il modello non porta sempre a un esito", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const { key } = await answersType(admin);
  // L'esito a cui porta la soglia più bassa non c'è più tra quelli del tipo.
  await call(admin, "PATCH", `/api/v1/review-config/types/${key}`, {
    outcomes: [{ key: "ok", label: "Favorevole", polarity: "positive" }],
  });
  await login(page, "admin");
  await page.goto("/settings/assessments");
  const row = page.locator(`#review-type-${key}`);
  await expect(row).toContainText("Si chiude con l'esito calcolato dalle risposte");
  await expect(row.getByTestId("chiusura-risposte-avviso")).toContainText("porta a un esito che qui non c'è");
  await admin.dispose();
});
