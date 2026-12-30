// Chi entra solo dal portale trova le domande che gli hanno affidato e risponde da lì, sulle sue richieste e su quelle di
// altri in cui è coinvolto. Anche a 375 px.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";

const home = (page: Page, key: string) =>
  page.getByTestId("portale-domande-home").getByRole("listitem", { name: key, exact: true });

test("the portal home lists the entrusted questions and takes the answers", async ({ page, playwright, baseURL }) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const dm = await apiAs(playwright, baseURL!, "dm");
  const title = uniq("Archivio delle polizze");
  const { id, key } = await newRequest(rq.req, title);
  const member_id = rq.me.active_tenant!.member_id;
  for (const question of ["Dove stanno oggi le polizze?", "Quante sono all'anno?"])
    await call(dm.req, "POST", `/api/v1/demand/requests/${id}/questions`, { question, member_id });

  await login(page, "richiedente");
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/portal");
  const row = home(page, key);
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(title);
  await expect(row.getByTestId("portale-domanda")).toHaveText([/polizze\?Sara Villa/, /all'anno\?Sara Villa/]);
  await expectNoHorizontalScroll(page);
  await row.getByRole("button", { name: "Rispondi a: Dove stanno oggi le polizze?" }).click();
  await row.getByLabel("La tua risposta").fill("In un archivio di carta");
  await expectNoHorizontalScroll(page);
  await row.getByRole("button", { name: "Rispondi", exact: true }).click();
  await expect(row.getByTestId("portale-domanda")).toHaveCount(1);

  // L'avviso porta alla richiesta nel portale, con la domanda in cima e il campo per rispondere.
  await page.goto(`/e/${key}`);
  await expect(page).toHaveURL(new RegExp(`/portal/requests/${key}`));
  const box = page.getByTestId("portale-domande");
  await expect(box).toBeInViewport();
  await expect(box).toContainText("Quante sono all'anno?");
  await expect(box).toContainText("La risposta arriva a Sara Villa.");
  await expect(page.getByText(/Per ora non devi fare niente|Per ora niente/)).toHaveCount(0);
  await expectNoHorizontalScroll(page);
  await box.getByLabel("La tua risposta").fill("Circa duemila");
  await box.getByRole("button", { name: "Rispondi", exact: true }).click();
  await expect(page.getByTestId("portale-risposta-inviata")).toHaveText("La tua risposta è arrivata a Sara Villa.");
  await expect(box).toHaveCount(0);

  await page.goto("/portal");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(home(page, key)).toHaveCount(0);
  const { items } = await call(dm.req, "GET", `/api/v1/demand/requests/${id}/questions`);
  expect(items.map((x: { answer: string }) => x.answer).sort()).toEqual(["Circa duemila", "In un archivio di carta"]);
  await Promise.all([rq, dm].map((x) => x.req.dispose()));
});

test("someone else's request shows only its title and the questions, if it can be seen", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const dm = await apiAs(playwright, baseURL!, "dm");
  const admin = await apiAs(playwright, baseURL!, "admin");
  const member_id = rq.me.active_tenant!.member_id;
  const seen = await newRequest(dm.req, uniq("Rimborsi in un giorno"));
  const hidden = await newRequest(dm.req, uniq("Listino riservato"));
  await call(admin.req, "PUT", `/api/v1/elements/${seen.id}/stakeholders/it_contact`, { member_id });
  for (const { id } of [seen, hidden])
    await call(dm.req, "POST", `/api/v1/demand/requests/${id}/questions`, {
      question: "Quanti sono al mese?",
      member_id,
    });
  await Promise.all([rq, dm, admin].map((x) => x.req.dispose()));

  await login(page, "richiedente");
  await page.goto("/portal");
  await expect(home(page, seen.key)).toContainText("Quanti sono al mese?");
  await expect(home(page, hidden.key)).toHaveCount(0);
  await page.goto("/notifications");
  await page.locator(`a[href*="${seen.key}"]`).first().click();
  const only = page.getByTestId("portale-solo-domande");
  await expect(only.getByRole("heading", { level: 1 })).toContainText("Rimborsi in un giorno");
  await expect(only.getByRole("link", { name: /in Regia/ })).toHaveCount(0);
  await only.getByLabel("La tua risposta").fill("Una trentina");
  await only.getByRole("button", { name: "Rispondi", exact: true }).click();
  await expect(only.getByTestId("portale-risposta-inviata")).toBeVisible();
  await expect(only.getByTestId("portale-domande")).toHaveCount(0);

  await page.goto(`/portal/requests/${hidden.key}`);
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page.getByText("Listino riservato")).toHaveCount(0);
});
