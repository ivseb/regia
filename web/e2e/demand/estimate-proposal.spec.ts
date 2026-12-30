// La stima che non torna: chi la verifica la trova in «Da fare» e propone la sua con il perché; chi ha in carico la
// richiesta la usa. Finché aspetta, la pagina lo dice prima di chiedere il budget.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, showAllTodo, uniq } from "../fixtures";

/** Il nome di «dev» nei dati di prova. */
const checker = "Anna Moretti";

test("chi verifica la stima ne propone un'altra e chi segue la richiesta la usa", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("App per i clienti"));
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, { estimate_high_cents: 25_000_000 });
  await advance(dm.req, id, "Prioritizzazione");
  const admin = await apiAs(playwright, baseURL!, "admin");
  const dev = await apiAs(playwright, baseURL!, "dev");
  await call(admin.req, "PUT", `/api/v1/elements/${id}/stakeholders/it_contact`, {
    member_id: dev.me.active_tenant!.member_id,
  });
  await call(dm.req, "PUT", `/api/v1/work/elements/${key}/assignee`, {
    member_id: dm.me.active_tenant!.member_id,
  });
  await call(dm.req, "POST", `/api/v1/demand/requests/${id}/questions`, {
    question: "Chi lavora sull'app?",
    member_id: dev.me.active_tenant!.member_id,
  });
  await Promise.all([dm, admin, dev].map((x) => x.req.dispose()));

  // Chi segue la richiesta legge prima chi verifica la stima, poi il budget che manca.
  await login(page, "dm");
  await page.goto(`/e/${key}`);
  await expect(page.getByTestId("prima-la-stima")).toContainText(`Prima ${checker} verifica la stima`);
  const now = page.getByRole("region", { name: "Cosa faccio adesso" });
  await expect(now.getByRole("listitem").first()).toContainText("la stima verificata da");

  await page.context().clearCookies();
  await login(page, "dev");
  await page.goto("/todo");
  await showAllTodo(page);
  const todo = page.getByRole("listitem", { name: key, exact: true });
  await expect(todo.getByText("Verifica la stima")).toBeVisible();
  await todo.getByRole("link", { name: "Apri e verifica" }).click();
  const facts = page.getByTestId("cosa-fatti");
  await facts.getByRole("button", { name: "Non mi torna" }).click();
  await facts.getByLabel("Quanto costa secondo te, al massimo (€)").fill("350000");
  await facts.getByLabel("Al minimo (€), se lo sai").fill("316520");
  await facts.getByLabel("Perché").fill("Manca il servizio nuovo");
  await facts.getByRole("button", { name: "Invia" }).click();
  await expect(facts.getByTestId("stima-proposta")).toContainText("Manca il servizio nuovo");
  await expect(facts.getByRole("button", { name: "Ritira la proposta" })).toBeVisible();
  await expect(facts.getByRole("button", { name: "Usa questa stima" })).toHaveCount(0);
  // La stima ora la guarda un altro: prima si legge ciò che resta da fare a chi l'ha proposta.
  await expect(now.getByRole("listitem")).toContainText(["Aspettano la tua risposta", "C'è una stima diversa"]);

  await page.context().clearCookies();
  await login(page, "dm");
  await page.goto("/todo");
  await showAllTodo(page);
  const decide = page.getByRole("listitem", { name: key, exact: true }).filter({ hasText: "un'altra stima" });
  await expect(decide).toContainText("«Manca il servizio nuovo»");
  await decide.getByRole("link", { name: "Apri e decidi" }).click();
  await expect(page.getByTestId("prima-la-stima")).toContainText("Prima decidi sulla stima proposta");
  await expect(facts.getByTestId("stima-proposta")).toContainText(/316\.520.*350\.000/);
  await facts.getByRole("button", { name: "Usa questa stima" }).click();
  await expect(facts).toContainText(`Verificata da ${checker}`);
  await expect(facts.getByTestId("stima-proposta")).toHaveCount(0);
  await expect(page.getByTestId("prima-la-stima")).toHaveCount(0);
});
