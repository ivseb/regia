// Chi deve rispondere a una domanda aperta di una richiesta la trova in «Da fare», e da lì arriva alla domanda.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, newRequest, showAllTodo, uniq } from "../fixtures";

test("le domande affidate a una persona stanno in «Da fare» finché risponde", async ({ page, playwright, baseURL }) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const title = uniq("Archivio delle polizze");
  const { id, key } = await newRequest(rq.req, title);
  const dev = await apiAs(playwright, baseURL!, "dev");
  const dm = await apiAs(playwright, baseURL!, "dm");
  const member_id = dev.me.active_tenant!.member_id;
  for (const question of ["Dove stanno oggi le polizze?", "Quante sono all'anno?"])
    await call(dm.req, "POST", `/api/v1/demand/requests/${id}/questions`, { question, member_id });
  await Promise.all([rq, dev, dm].map((x) => x.req.dispose()));

  await login(page, "dev");
  await page.goto("/todo");
  await showAllTodo(page);
  const todo = page.getByRole("listitem", { name: key, exact: true });
  await expect(todo).toHaveCount(1);
  await expect(todo).toContainText(title);
  await expect(todo.getByText("Ti hanno chiesto di rispondere")).toBeVisible();
  await expect(todo.getByTestId("dafare-domande").getByRole("listitem")).toHaveText([
    /«Dove stanno oggi le polizze\?» · Chiesto da .+/,
    /«Quante sono all'anno\?» · Chiesto da .+/,
  ]);
  await todo.getByRole("link", { name: "Apri e rispondi" }).click();

  // Si arriva alla domanda, e la pagina dice che tocca a chi legge.
  const questions = page.getByTestId("domanda");
  await expect(questions.first()).toBeInViewport();
  const now = page.getByRole("region", { name: "Cosa faccio adesso" });
  await expect(now).toContainText("Tocca a te");
  await expect(now).toContainText("2 domande aspettano la tua risposta.");

  const answer = async (question: string, text: string) => {
    const row = questions.filter({ hasText: question });
    await row.getByRole("button", { name: "Rispondi" }).click();
    await row.getByLabel(`Risposta a: ${question}`).fill(text);
    await row.getByRole("button", { name: "Salva" }).click();
    await expect(page.getByTestId("domande-richiesta").getByRole("button", { name: "Rispondi" })).toHaveCount(
      question.startsWith("Dove") ? 1 : 0,
    );
  };
  await answer("Dove stanno oggi le polizze?", "In un archivio di carta");
  await expect(now).toContainText("Aspettano la tua risposta: «Quante sono all'anno?»");
  await now.getByRole("button", { name: "Vai a rispondere" }).click();
  await expect(questions.first()).toBeInViewport();
  await answer("Quante sono all'anno?", "Circa duemila");
  await expect(now).not.toContainText("risposta");

  await page.goto("/todo");
  await showAllTodo(page);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("listitem", { name: key, exact: true })).toHaveCount(0);
});
