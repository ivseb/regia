// Progetto annullato: la richiesta torna a chi governa la domanda in una fase fuori percorso, da cui si chiude o si
// rimette in portafoglio (modello «Dal demand al progetto»). I due passaggi sono pulsanti in testata, non voci del
// menu «Altro»; «Cosa faccio adesso» dice che tocca decidere; il progetto annullato non si presenta più come il
// progetto nato dalla richiesta; «Da fare» porta alla richiesta. In un'organizzazione creata apposta, a 1400 e 375 px.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

type Finance = { fiscal_years: { id: string; status: string }[]; categories: { id: string }[] };
type Detail = {
  element: { id: string; key: string; state: string };
  approvals: { status: string; steps: { id: string; can_decide: boolean }[] }[];
};

test("progetto annullato: la richiesta torna a chi governa la domanda, che la chiude o la rimette in portafoglio", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const slug = `ann-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const plat = await apiAs(playwright, baseURL!, "admin");
  await createTenant(plat.req, uniq("Org annullato"), slug);
  await plat.req.dispose();
  const admin = await apiAs(playwright, baseURL!, "admin", slug);
  const req = admin.req;
  await call(req, "POST", "/api/v1/setup/models/demand_project", {});
  const me = admin.me.active_tenant!.member_id;
  // Il gruppo che governa le richieste nasce vuoto: qui ne fa parte chi fa la prova.
  const groups = await call<{ items: { id: string; name: string }[] }>(req, "GET", "/api/v1/admin/groups");
  const demand = groups.items.find((g) => g.name === "Demand management")!;
  await call(req, "POST", `/api/v1/admin/groups/${demand.id}/members`, { member_id: me });
  const decide = async (key: string) => {
    const d = await call<Detail>(req, "GET", `/api/v1/elements/${key}`);
    for (const a of d.approvals.filter((x) => x.status === "pending")) {
      for (const s of a.steps.filter((x) => x.can_decide))
        await call(req, "POST", `/api/v1/approvals/steps/${s.id}/decision`, {
          decision: "approved",
          comment: "Va bene",
        });
    }
  };

  // --- La richiesta arriva in portafoglio e nasce il progetto ------------------------------------------------
  const unit = await call<{ id: string }>(req, "POST", "/api/v1/org-units", {
    name: uniq("Unità"),
    kind: "division",
  });
  const titolo = uniq("Apertura del conto online");
  const br = await call<{ id: string; key: string }>(req, "POST", "/api/v1/demand/requests", {
    title: titolo,
    description: "Un bisogno del business.",
    sponsor_id: me,
    requesting_unit_id: unit.id,
    estimate_high_cents: 500_000,
    fields: {
      obiettivi: "- Uno",
      requisiti_business: "- Uno",
      benefici_attesi: "Meno code",
      perimetro_vincoli: "Nessuno",
    },
  });
  await advance(req, br.id, "Candidata", "In messa a punto");
  const ov = await call<Finance>(req, "GET", "/api/v1/finance/overview");
  const fy =
    ov.fiscal_years.find((f) => f.status === "open")?.id ??
    (
      await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
        name: "E2E 9100",
        start_date: "9100-01-01",
        end_date: "9100-12-31",
      })
    ).id;
  const cat =
    ov.categories[0]?.id ??
    (await call<{ id: string }>(req, "POST", "/api/v1/finance/categories", { name: "Servizi", nature: "opex" })).id;
  const b = await call<{ id: string }>(req, "POST", "/api/v1/finance/budgets", {
    element: br.key,
    fiscal_year_id: fy,
    note: "Budget della prova",
    lines: [{ cost_category_id: cat, amount_cents: 500_000 }],
  });
  await call(req, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  await decide(br.key);
  await call(req, "PATCH", `/api/v1/demand/requests/${br.id}`, { period_from: "2027-Q1", period_to: "2027-Q3" });
  await advance(req, br.id, "Verifica del budget");
  await decide(br.key);
  expect((await call<Detail>(req, "GET", `/api/v1/elements/${br.key}`)).element.state).toBe("In portafoglio");
  const prj = (
    await call<{ project: { id: string; key: string } }>(req, "GET", `/api/v1/demand/requests/${br.key}/project`)
  ).project;
  await call(req, "POST", `/api/v1/elements/${prj.id}/transitions`, {
    to: "Annullato",
    comment: "Il fornitore si è ritirato",
  });
  expect((await call<Detail>(req, "GET", `/api/v1/elements/${br.key}`)).element.state).toBe("Progetto annullato");

  // --- «Da fare» porta alla richiesta -----------------------------------------------------------------------
  await login(page, "admin", slug);
  await page.goto("/todo");
  await expect(page.getByText("Il progetto è stato annullato: decidi che fare della richiesta")).toBeVisible();
  await page.locator("a, button").filter({ hasText: "Apri la richiesta e decidi" }).click();

  // --- Sulla richiesta: i due passaggi sono pulsanti, la pagina dice che tocca decidere ----------------------
  await expect(page).toHaveURL(new RegExp(`/e/${br.key}`));
  const chiudi = page.getByRole("button", { name: "Chiudi la richiesta", exact: true });
  const putBack = page.getByRole("button", { name: "Rimetti in portafoglio", exact: true });
  await expect(chiudi).toBeVisible();
  await expect(putBack).toBeVisible();
  // Pulsanti pieni, non discreti, e senza la riga dei passaggi «all'indietro».
  await expect(chiudi).not.toHaveClass(/btn-quiet/);
  await expect(putBack).not.toHaveClass(/btn-quiet/);
  await expect(page.getByText("chi l'aveva mandata la corregge", { exact: false })).toHaveCount(0);
  await expect(page.getByText("decidi tu che cosa farne", { exact: false })).toBeVisible();
  await expect(page.getByTestId("progetto-annullato")).toContainText(
    `Il progetto ${prj.key} di questa richiesta è stato annullato`,
  );
  await expect(page.getByTestId("progetto-nato")).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("progetto-annullato-1400.png"), fullPage: false });
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(putBack).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("progetto-annullato-375.png"), fullPage: false });
  await page.setViewportSize({ width: 1400, height: 900 });

  // --- Rimetterla in portafoglio chiede il motivo e fa nascere un progetto nuovo ------------------------------
  await putBack.click();
  await page.getByRole("textbox").last().fill("Si riparte con un altro fornitore");
  await page
    .getByRole("button", { name: /Conferma|Rimetti in portafoglio/ })
    .last()
    .click();
  await expect
    .poll(async () => (await call<Detail>(req, "GET", `/api/v1/elements/${br.key}`)).element.state)
    .toBe("In portafoglio");
  const nuovo = await call<{ project: { key: string }; cancelled: boolean }>(
    req,
    "GET",
    `/api/v1/demand/requests/${br.key}/project`,
  );
  expect(nuovo.cancelled).toBe(false);
  expect(nuovo.project.key).not.toBe(prj.key);
  await req.dispose();
});
