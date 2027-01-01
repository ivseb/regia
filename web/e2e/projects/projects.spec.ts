// Progetti: richiesta approvata che diventa progetto, Panoramica del PM, tabella dei
// work package, «Nuovo progetto» misto e telefono senza scorrimento orizzontale.
import { test, expect } from "@playwright/test";
import {
  scegli,
  advance,
  apiAs,
  call,
  expectNoHorizontalScroll,
  login,
  newRequest,
  uniq,
  wholeCompany,
} from "../fixtures";
import { budgetApprovato } from "../budget";

/** Richiesta con due impatti, approvata dallo sponsor: nel tenant demo diventa da sola un progetto. */
async function approvedRequestWithImpacts(playwright: Parameters<typeof apiAs>[0], baseURL: string, label: string) {
  const { req } = await apiAs(playwright, baseURL, "richiedente");
  const title = uniq(label);
  const { id, key } = await newRequest(req, title);
  await req.dispose();
  const dm = await apiAs(playwright, baseURL, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  // Gli impatti si aggiungono dopo le valutazioni (che con impatti aperti chiedono esiti obbligatori).
  const app = async (code: string) =>
    (await call(dm.req, "GET", `/api/v1/architecture/applications?q=${code}`)).items[0].id as string;
  await call(dm.req, "POST", `/api/v1/demand/requests/${id}/impacts`, {
    application_id: await app("IAM"),
    change_kind: "change",
    estimate_effort_days: 4,
  });
  await call(dm.req, "POST", `/api/v1/demand/requests/${id}/impacts`, {
    application_id: await app("API-CLI"),
    change_kind: "change",
    estimate_effort_days: 6,
  });
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key); // in Approvazione con il budget approvato
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();
  const sp = await apiAs(playwright, baseURL, "sponsor");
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
  return { id, key, title };
}

test("richiesta approvata: il progetto, la Panoramica e i work package agili", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Segue la richiesta dal progetto alla chiusura del secondo: sui runner condivisi sfiora il minuto.
  test.setTimeout(150_000);
  const { key } = await approvedRequestWithImpacts(playwright, baseURL!, "MFA sui canali digitali");
  await login(page, "dm");
  // La Sintesi della richiesta approvata nomina il progetto nato da lei.
  await page.goto(`/e/${key}?tab=summary`);
  const nato = page.getByTestId("progetto-nato");
  // I progetti nati si leggono dopo il resto della Sintesi: sui runner condivisi possono superare i dieci secondi.
  const slow = { timeout: 30_000 };
  await expect(nato).toContainText(/È nato il progetto PRJ-\d+/, slow);
  await expect(nato.getByRole("link", { name: "Apri il progetto" })).toBeVisible();
  await page.goto(`/e/${key}?tab=plan`);
  const banner = page.getByTestId("progetto-della-richiesta");
  await expect(banner).toContainText(/Questa richiesta è il progetto PRJ-\d+/);
  await banner.getByRole("link", { name: "Apri il piano del progetto" }).click();

  // La Panoramica prima dell'avvio: stato del progetto, senza avanzamento, baseline e riquadri ancora vuoti.
  await page.getByTestId("schede-gruppi").getByRole("button", { name: "Avanzamento", exact: true }).click();
  await page.getByRole("tab", { name: "Panoramica" }).click();
  await expect(page.getByTestId("semaforo")).toBeVisible();
  await expect(page.getByText("0 di 2 work package completati")).toHaveCount(0);
  await expect(page.getByText("Baseline non ancora fissata")).toHaveCount(0);
  await expect(page.getByTestId("panoramica-change-request")).toHaveCount(0);
  await expect(page.getByText("Niente da segnalare su")).toHaveCount(0);

  // Le schede del progetto sono raggruppate: «Piano» apre Piano, Work package e Milestone.
  await page.getByTestId("schede-gruppi").getByRole("button", { name: "Piano", exact: true }).click();
  await page.getByRole("tab", { name: "Work package" }).click();
  const rows = page.getByRole("table", { name: "Work package del progetto" }).getByRole("row");
  await expect(rows).toHaveCount(3); // intestazione + 2
  await expect(rows.filter({ hasText: "Agile" })).toHaveCount(2);
  await page.getByRole("tab", { name: "Milestone" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();

  // Dalla stessa richiesta un altro progetto: ha un titolo suo e nessuno degli interventi del primo.
  await page.goto(`/e/${key}?tab=summary`);
  await page.getByRole("button", { name: "Crea un altro progetto" }).click();
  const form = page.getByRole("form", { name: "Crea un altro progetto" });
  const extra = uniq("Formazione degli sportelli");
  await expect(form.getByRole("button", { name: "Crea il progetto" })).toBeDisabled();
  await form.getByLabel("Titolo del nuovo progetto").fill(extra);
  await form.getByRole("button", { name: "Crea il progetto" }).click();
  await expect(page.getByRole("heading", { name: extra, level: 1 })).toBeVisible();
  await page.getByTestId("schede-gruppi").getByRole("button", { name: "Avanzamento", exact: true }).click();
  await page.getByRole("tab", { name: "Panoramica" }).click();
  await expect(page.getByText("Il piano non ha ancora voci")).toBeVisible();
  await page.goto(`/e/${key}?tab=summary`);
  await expect(nato).toHaveCount(2, slow);
  await expect(nato.first()).not.toContainText(extra);
  await expect(nato.last()).toContainText(extra);

  // Chiuderlo non chiude la richiesta, che va avanti con il primo progetto, e lo dice prima di confermare.
  await nato.last().getByRole("link", { name: "Apri il progetto" }).click();
  await page.getByTestId("ritorno-chiudi").click();
  const close = page.getByTestId("restituzione-form");
  await expect(close).toContainText(`La richiesta resta aperta, perché ha altri progetti in corso: ${key}.`);
  await expect(close).not.toContainText("Si chiude anche la richiesta");
  await close.getByTestId("restituzione-motivo").fill("La formazione si fa con il primo progetto");
  await close.scrollIntoViewIfNeeded();
  await page.screenshot({ path: "test-results/chiusura-progetto-aggiuntivo.png" });
  await close.getByTestId("restituzione-conferma").click();
  await expect(close).toBeHidden();
  // Chi guida il progetto propone: si chiude quando il business dice di sì.
  await expect(page.getByTestId("ritorno-attesa")).toContainText("Il business deve dire se chiudere il progetto");
  const business = await apiAs(playwright, baseURL!, "richiedente");
  await call(business.req, "POST", `/api/v1/portal/requests/${key}/return/decide`, {
    decision: "close",
    note: "Va bene così",
  });
  await business.req.dispose();
  await page.goto(`/e/${key}?tab=summary`);
  await expect(nato).toHaveCount(1);
  await expect(page.getByTestId("progetto-annullato")).toBeVisible();
});

test("Nuovo progetto misto: Panoramica vuota con le fasi", async ({ page }) => {
  await login(page, "dm");
  await page.goto("/projects/new");
  const title = uniq("Archivio documentale");
  await page.getByLabel("Titolo").fill(title);
  await page.getByRole("radio", { name: /Misto/ }).check();
  await wholeCompany(page);
  await page.getByRole("button", { name: "Crea il progetto" }).click();
  await expect(page.getByRole("heading", { name: title, level: 1 })).toBeVisible();
  await expect(page.getByText("Il piano non ha ancora voci")).toBeVisible();
  // La fase in corso si legge nella testata, una volta sola.
  await expect(page.getByTestId("fase-progetto")).toBeVisible();
  await expect(page.getByTestId("fase-corrente")).toHaveCount(0);

  await page.goto("/projects");
  await expect(page.getByRole("table", { name: "Progetti" }).getByText(title)).toBeVisible();
  await page.setViewportSize({ width: 790, height: 900 });
  await expect(page.getByRole("list", { name: "Progetti" }).getByText(title)).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("telefono: Panoramica e tabella senza scorrimento orizzontale", async ({ page, playwright, baseURL }) => {
  const { key } = await approvedRequestWithImpacts(playwright, baseURL!, "Firma remota dei contratti");
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "dm");
  await page.goto(`/e/${key}?tab=plan`);
  await page.getByRole("link", { name: "Apri il piano del progetto" }).click();
  await page.getByTestId("schede-gruppi").getByRole("button", { name: "Avanzamento", exact: true }).click();
  await page.getByRole("tab", { name: "Panoramica" }).click();
  await expect(page.getByTestId("semaforo")).toBeVisible();
  await expectNoHorizontalScroll(page);
  // Le schede del progetto sono raggruppate: «Piano» apre Piano, Work package e Milestone.
  await page.getByTestId("schede-gruppi").getByRole("button", { name: "Piano", exact: true }).click();
  await page.getByRole("tab", { name: "Work package" }).click();
  await expect(page.getByRole("list", { name: "Work package del progetto" })).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.goto("/projects");
  await expect(page.getByRole("list", { name: "Progetti" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});

test("Riconciliazione · due aree, stesso lavoro e totali invariati", async ({ page, playwright, baseURL }) => {
  const { key } = await approvedRequestWithImpacts(playwright, baseURL!, "Copertura condivisa");
  await login(page, "admin");
  const { project } = await call(page.request, "GET", "/api/v1/demand/requests/" + key + "/project");
  await page.goto("/e/" + project.key + "?tab=overview");
  const trace = page.getByTestId("project-trace");
  await trace.locator("summary").click();
  await expect(trace).toContainText("2 pacchetti");
  const total = await trace.locator("strong").first().innerText();
  await scegli(trace.getByRole("combobox").first(), { index: 1 });
  const remove = trace.getByRole("button", { name: /Scollega/ });
  await expect(remove).toBeVisible();
  await expect(trace.locator("strong").first()).toHaveText(total);
  await remove.click();
  await expect(remove).toHaveCount(0);
  await expect(trace.locator("strong").first()).toHaveText(total);
});
