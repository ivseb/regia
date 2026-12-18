// Il referente di business vede dal portale l'avanzamento del progetto nato dalla sua richiesta: stato, fase del
// piano, avanzamento, prossima milestone, ultimo status report e chi coordina. Il progetto non lo apre.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

test("richiesta col suo progetto: chi ha chiesto ne legge l'avanzamento dal portale", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  // Una richiesta di chi chiede, approvata dallo sponsor: nel tenant demo diventa da sola un progetto.
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Portale dei fornitori");
  const { id, key } = await newRequest(ric.req, title);
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  const app = (await call(dm.req, "GET", "/api/v1/architecture/applications?q=IAM")).items[0].id as string;
  await call(dm.req, "POST", `/api/v1/demand/requests/${id}/impacts`, {
    application_id: app,
    change_kind: "change",
    estimate_effort_days: 4,
  });
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key);
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();
  const sp = await apiAs(playwright, baseURL!, "sponsor");
  const inbox = await call<{ items: { step_id: string; element_key: string }[] }>(
    sp.req,
    "GET",
    "/api/v1/approvals/inbox",
  );
  const step = inbox.items.find((i) => i.element_key === key)!;
  expect(step, "decisione dello sponsor in attesa").toBeTruthy();
  await call(sp.req, "POST", `/api/v1/approvals/steps/${step.step_id}/decision`, {
    decision: "approved",
    comment: "Approvata dai test.",
  });
  await sp.req.dispose();

  // Il progetto: una milestone con la sua data e uno status report pubblicato.
  const admin = await apiAs(playwright, baseURL!, "admin");
  let project: { key: string } | null = null;
  await expect
    .poll(
      async () =>
        (project = (
          await call<{ project: { key: string } | null }>(admin.req, "GET", `/api/v1/demand/requests/${key}/project`)
        ).project),
      { message: "il progetto nato dalla richiesta" },
    )
    .toBeTruthy();
  const pk = project!.key;
  await call(admin.req, "POST", `/api/v1/projects/${pk}/items`, {
    kind: "milestone",
    title: "Collaudo con i fornitori",
    date: "2031-03-31",
  });
  const sr = await call<{ id: string; version: number; sections: Record<string, unknown> }>(
    admin.req,
    "POST",
    `/api/v1/projects/${pk}/status-reports`,
    {},
  );
  await call(admin.req, "PATCH", `/api/v1/project-reports/${sr.id}`, {
    version: sr.version,
    sections: {
      ...sr.sections,
      summary: "Il collaudo slitta di **due settimane**.",
      risks: "Riservato a chi governa il progetto.",
    },
    overall: "amber",
  });
  await call(admin.req, "POST", `/api/v1/project-reports/${sr.id}/submit`);
  const over = await call<{ numbers: { progress: number }; project: { state: string } }>(
    admin.req,
    "GET",
    `/api/v1/projects/${pk}/overview`,
  );
  await admin.req.dispose();

  await login(page, "richiedente");
  await page.goto(`/portale/richieste/${key}`);
  const box = page.getByTestId("portale-progetto");
  await expect(box.getByRole("heading", { name: "Il progetto" })).toBeVisible();
  await expect(box).toContainText(pk);
  await expect(box.getByTestId("portale-progetto-stato")).toHaveText(over.project.state);
  await expect(box.getByTestId("portale-progetto-fase")).toContainText(/, 1 di \d+/);
  await expect(box.getByTestId("portale-progetto-avanzamento")).toContainText(`${Math.round(over.numbers.progress)}%`);
  await expect(box.getByTestId("portale-progetto-milestone")).toContainText("Collaudo con i fornitori, 31/03/2031");
  await expect(box.getByTestId("portale-progetto-report")).toContainText("Giallo, al ");
  await expect(box).toContainText("Chi coordina");
  // Del report passa la sintesi di chi coordina; importi e altre sezioni restano a chi governa il progetto.
  await expect(box.getByTestId("portale-progetto-sintesi")).toContainText("Il collaudo slitta di due settimane.");
  await expect(box).not.toContainText("€");
  await expect(box).not.toContainText("Riservato a chi governa il progetto.");
  await page.screenshot({ path: test.info().outputPath("portale-progetto-1400.png"), fullPage: true });
  // Il progetto non lo apre: lo legge solo da qui.
  const diretto = await page.request.get(`/api/v1/projects/${pk}/overview`);
  expect([403, 404]).toContain(diretto.status());

  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  await expect(box).toBeVisible();
  await expectNoHorizontalScroll(page);
  await box.scrollIntoViewIfNeeded();
  await page.screenshot({ path: test.info().outputPath("portale-progetto-375.png") });
});
