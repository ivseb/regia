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

  // Si arriva alla prima domanda con la casella già aperta: il riquadro non rimanda dove si è già.
  const mine = page.getByTestId("domande-mie");
  await expect(mine.getByRole("heading", { name: "Tocca a te" })).toBeVisible();
  const box = (question: string) => mine.getByLabel(`Risposta a: ${question}`);
  await expect(box("Dove stanno oggi le polizze?")).toBeFocused();
  await expect(box("Dove stanno oggi le polizze?")).toBeInViewport();
  const now = page.getByRole("region", { name: "Cosa faccio adesso" });
  const go = now.getByRole("button", { name: "Vai a rispondere" });
  await expect(now).toContainText("Tocca a te");
  await expect(now).toContainText("2 domande aspettano la tua risposta.");
  await expect(go).toHaveCount(0);

  // Annullata, la casella si riapre dal riquadro.
  await mine.getByRole("button", { name: "Annulla" }).click();
  await expect(mine.getByRole("textbox")).toHaveCount(0);
  await go.click();
  await box("Dove stanno oggi le polizze?").fill("In un archivio di carta");
  await mine.getByRole("button", { name: "Salva" }).click();

  // Salvata la prima si passa alla seconda.
  await expect(now).toContainText("Aspettano la tua risposta: «Quante sono all'anno?»");
  await box("Quante sono all'anno?").fill("Circa duemila");
  await mine.getByRole("button", { name: "Salva" }).click();
  await expect(mine).toHaveCount(0);
  await expect(now).not.toContainText("risposta");

  await page.goto("/todo");
  await showAllTodo(page);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("listitem", { name: key, exact: true })).toHaveCount(0);
});

test("le proprie domande stanno prima di quelle degli altri, che non sembrano un compito di chi legge", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, uniq("Firma dei contratti dal telefono"));
  const dm = await apiAs(playwright, baseURL!, "dm");
  const ask = (question: string, to: object) =>
    call(dm.req, "POST", `/api/v1/demand/requests/${id}/questions`, { question, ...to });
  await ask("Chi segue l'app dopo il lancio?", { who: "Rocco" });
  await ask("Quanti contratti si firmano al mese?", { member_id: dm.me.active_tenant!.member_id });
  await Promise.all([rq, dm].map((x) => x.req.dispose()));

  await login(page, "dm");
  await page.goto(`/e/${key}`);
  const mine = page.getByTestId("domande-mie");
  const others = page.getByTestId("domande-altri");
  await expect(mine.getByTestId("domanda")).toHaveText([/Quanti contratti si firmano al mese\?/]);
  await expect(others.getByTestId("domanda")).toHaveText([/Chi segue l'app dopo il lancio\?.*Tocca a Rocco/]);
  await expect(page.getByTestId("domande-richiesta")).toContainText("Aspettano altri · 1");
  // Chi apre la richiesta per altro non trova caselle aperte.
  await expect(mine.getByRole("textbox")).toHaveCount(0);
  await expect(mine.getByRole("button", { name: "Rispondi", exact: true })).toBeVisible();
  await expect(others.getByRole("button", { name: "Rispondi", exact: true })).toHaveCount(0);

  // Chi modifica la richiesta può comunque scrivere la risposta di un altro.
  await others.getByRole("button", { name: "Rispondi al posto suo" }).click();
  await others.getByRole("textbox").fill("Il gruppo di Rocco, tre persone");
  await others.getByRole("button", { name: "Salva" }).click();
  await expect(others).toHaveCount(0);
  await expect(page.getByTestId("domande-richiesta")).toContainText("Una domanda con risposta");

  await page.setViewportSize({ width: 375, height: 812 });
  await expect(mine).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
});
