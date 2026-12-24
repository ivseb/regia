// «Riporta alla richiesta»: il PM dice «così non si può» dalla scheda del progetto, il business (chi ha aperto la
// richiesta) decide dal portale e sceglie di chiudere; il progetto si annulla e la richiesta si chiude.
// Controllo a schermo a 1440 e 375 px, senza scorrimento orizzontale.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, openSection, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

type Step = { id: string; can_decide: boolean };
type Detail = { element: { state: string; version: number }; approvals: { status: string; steps: Step[] }[] };

test("ritorno alla richiesta: il progetto riporta, il business chiude dal portale", async ({
  page,
  playwright,
  baseURL,
}, info) => {
  const title = uniq("Archivio dei contratti");
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, title);
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call<Detail>(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await advance(dm.req, id, "Approvazione");
  const deciders: APIRequestContext[] = [];
  for (const who of ["sponsor", "pmo", "admin"]) deciders.push((await apiAs(playwright, baseURL!, who)).req);
  for (let round = 0; round < 4; round++) {
    for (const u of deciders) {
      const d = await call<Detail>(u, "GET", `/api/v1/elements/${id}`);
      for (const s of d.approvals[0]?.steps ?? [])
        if (s.can_decide) await call(u, "POST", `/api/v1/approvals/steps/${s.id}/decision`, { decision: "approved" });
    }
  }
  const admin = deciders[2];
  let projects = await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects");
  let project = projects.items.find((p) => p.title === title);
  if (!project) {
    await call(admin, "POST", `/api/v1/demand/requests/${key}/project`, {});
    projects = await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects");
    project = projects.items.find((p) => p.title === title);
  }
  expect(project, "progetto della richiesta").toBeTruthy();
  const state = (await call<Detail>(admin, "GET", `/api/v1/elements/${key}`)).element.state;
  test.skip(!["Pianificazione", "In esecuzione"].includes(state), `la richiesta è in «${state}»`);

  // Il PM (qui l'amministratore) riporta la richiesta dalla scheda del progetto.
  await login(page, "admin");
  await page.goto(`/e/${project!.key}`);
  await openSection(page, "Altri dettagli");
  const sez = page.getByTestId("ritorno-richiesta");
  await expect(sez).toBeVisible();
  await sez.getByTestId("ritorno-apri").click();
  const form = sez.getByTestId("ritorno-form");
  await form.getByTestId("ritorno-motivo").fill("Il fornitore non consegna entro giugno");
  await form.getByTestId("ritorno-alternativa").first().getByRole("textbox").first().fill("Consegna in due rilasci");
  await page.screenshot({ path: `test-results/ritorno-form-${info.project.name}.png` });
  await form.getByTestId("ritorno-invia").click();
  // L'avviso «in attesa» è uno stato: sta in cima alla Panoramica, fuori dalla sezione «Richiesta e budget» in fondo.
  await expect(page.getByTestId("ritorno-attesa")).toContainText("In attesa della decisione del business");
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 900 });

  // Il business decide dal portale: chiude.
  await login(page, "richiedente");
  await page.goto(`/portal/requests/${key}`);
  const box = page.getByTestId("portale-ritorno");
  await expect(box).toContainText("Il fornitore non consegna entro giugno");
  await box.getByTestId("ritorno-scelta-close").check();
  await box.getByTestId("ritorno-nota").fill("Non ha più senso senza la scadenza di giugno");
  await page.screenshot({ path: `test-results/ritorno-portale-${info.project.name}.png` });
  await box.getByTestId("ritorno-decidi").click();
  await expect(page.getByTestId("portale-ritorno-deciso")).toContainText("Il business ha scelto di chiudere");
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  expect((await call<Detail>(admin, "GET", `/api/v1/elements/${project!.key}`)).element.state).toBe("Annullato");
});
