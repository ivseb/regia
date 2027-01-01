// Correzioni di usabilità dopo l'unione: la richiesta ferma per il budget compare in «Da fare» con il
// motivo e il rimedio, e il rimedio porta a scriverlo; il budget chiesto a chi lo prepara si trova nel suo
// «Da fare»; «Avvia l'esecuzione» lanciato da «Da fare» chiede la stessa conferma della scheda.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { advance, apiAs, call, login, memberId, showAllTodo, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

type Detail = {
  element: { state: string; version: number };
  approvals: { status: string; steps: { id: string; can_decide: boolean }[] }[];
};

/** Una richiesta nuova portata in Prioritizzazione dal demand manager, con la stima. */
async function inPrioritization(playwright: Parameters<typeof apiAs>[0], baseURL: string, title: string) {
  const rq = await apiAs(playwright, baseURL, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq(title));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  return { id, key, dm: dm.req };
}

test("richiesta ferma per il budget: il demand manager lo chiede alla finanza, che lo trova in «Da fare»", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { key, dm } = await inPrioritization(playwright, baseURL!, "Portale dei fornitori");
  await dm.dispose();
  await login(page, "dm");
  await page.goto("/todo");
  await showAllTodo(page);
  const card = page.getByRole("listitem", { name: key, exact: true });
  await expect(card.getByText("Ferma: Chiedi l'approvazione")).toBeVisible();
  await expect(card.getByTestId("dafare-blocco")).toContainText("serve il budget approvato");
  // Il demand manager scrive i dati della richiesta, budget compreso: il rimedio porta al modulo, sulla richiesta.
  await card.getByRole("button", { name: "Apri il budget" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${key}\\?tab=details`));
  await expect(page.getByRole("region", { name: "Budget e costi" })).toBeInViewport();
  const lead = await apiAs(playwright, baseURL!, "dm");
  await call(lead.req, "POST", `/api/v1/elements/${key}/budget-ask`);
  await lead.req.dispose();

  await page.context().clearCookies();
  await login(page, "finanza");
  await page.goto("/todo");
  await showAllTodo(page);
  const voce = page.getByRole("listitem", { name: key, exact: true });
  await expect(voce.getByText("Budget da preparare")).toBeVisible();
  await expect(voce.getByText(/Chiesto da/)).toBeVisible();
  await expect(voce.getByRole("link", { name: "Prepara il budget" })).toBeVisible();
});

test("«Avvia l'esecuzione» da «Da fare» chiede la conferma della scheda", async ({ page, playwright, baseURL }) => {
  const { id, key, dm } = await inPrioritization(playwright, baseURL!, "Archivio ottico");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call<Detail>(dm, "GET", `/api/v1/elements/${id}`);
  await call(dm, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await advance(dm, id, "Approvazione");
  // Approvano tutti i passi, ognuno da una persona diversa (separazione dei passi).
  const deciders: APIRequestContext[] = [];
  for (const who of ["sponsor", "pmo", "admin"]) deciders.push((await apiAs(playwright, baseURL!, who)).req);
  for (let round = 0; round < 4; round++) {
    for (const u of deciders) {
      const d = await call<Detail>(u, "GET", `/api/v1/elements/${id}`);
      for (const s of d.approvals[0]?.steps ?? []) {
        if (s.can_decide) await call(u, "POST", `/api/v1/approvals/steps/${s.id}/decision`, { decision: "approved" });
      }
    }
  }
  expect((await call<Detail>(dm, "GET", `/api/v1/elements/${id}`)).element.state).toBe("Pianificazione");

  // Il progetto nato dalla richiesta non ha ancora project manager né piano: «Da fare» porta a impostarlo
  // invece di proporre «Avvia l'esecuzione».
  const admin = deciders[2];
  const { project } = await call<{ project: { key: string } }>(admin, "GET", `/api/v1/demand/requests/${key}/project`);
  await login(page, "pmo");
  await page.goto("/todo");
  await showAllTodo(page);
  const card = page.getByRole("listitem", { name: key, exact: true });
  await expect(card.getByRole("link", { name: `Imposta il progetto ${project.key}` })).toHaveAttribute(
    "href",
    `/e/${project.key}`,
  );
  await expect(card.getByRole("button", { name: "Avvia l'esecuzione", exact: true })).toHaveCount(0);
  await call(admin, "PUT", `/api/v1/elements/${project.key}/stakeholders/project_manager`, {
    reason: "prova",
    member_id: await memberId(admin, "Davide Costa"),
  });
  await call(admin, "POST", `/api/v1/projects/${project.key}/items`, {
    kind: "milestone",
    title: uniq("Collaudo"),
    date: "2031-06-30",
  });
  await page.reload();
  // Dopo il ricarico le sezioni tornano a cinque voci: con altre prove in parallelo la carta può stare oltre.
  await showAllTodo(page);
  // Il progetto c'è e impostato: l'esecuzione si avvia lì, «Da fare» dice «avanza con il progetto» senza un secondo «Avvia».
  await expect(card.getByRole("link", { name: `Avanza con il progetto ${project.key}` })).toHaveAttribute(
    "href",
    `/e/${project.key}`,
  );
  await expect(card.getByRole("button", { name: "Avvia l'esecuzione", exact: true })).toHaveCount(0);
  // La richiesta, dalla sua pagina, chiede sempre la conferma della scheda.
  await page.goto(`/e/${key}`);
  await page.getByRole("button", { name: "Avvia l'esecuzione", exact: true }).click();
  const conferma = page.getByTestId("conferma-passaggio");
  await expect(conferma).toContainText("il lavoro parte");
  await expect(conferma).toContainText("Correggi la fase");
  await conferma.getByRole("button", { name: "Lascia com'è" }).click();
  await expect(conferma).toHaveCount(0);
  expect((await call<Detail>(dm, "GET", `/api/v1/elements/${id}`)).element.state).toBe("Pianificazione");
  await page.getByRole("button", { name: "Avvia l'esecuzione", exact: true }).click();
  await page.getByRole("button", { name: "Conferma «Avvia l'esecuzione»" }).click();
  // Prima il risultato vero (la richiesta è partita), poi l'elenco, che sotto carico si aggiorna dopo.
  await expect
    .poll(async () => (await call<Detail>(dm, "GET", `/api/v1/elements/${id}`)).element.state)
    .toBe("In esecuzione");
  await page.goto("/todo");
  await showAllTodo(page);
  await expect(card).toHaveCount(0, { timeout: 30_000 });
  for (const u of deciders) await u.dispose();
  await dm.dispose();
});
