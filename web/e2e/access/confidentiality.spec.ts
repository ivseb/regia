// Riservatezza della singola richiesta: dalla scheda si marca la richiesta «Riservata» e si sceglie chi la
// vede; chi non è nell'elenco non la trova (lettura, ricerca); chi è nell'elenco, lo sponsor e
// l'amministratore sì; si può togliere. La vista da telefono non scorre in orizzontale.
import { test, expect } from "@playwright/test";
import { apiAs, openSection, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";

test("si marca riservata con l'elenco, gli altri non la trovano, si toglie", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const titolo = uniq("Segreta");
  const { key } = await newRequest(req, titolo);
  const lead = (await apiAs(playwright, baseURL!, "lead")).req;
  const dev = (await apiAs(playwright, baseURL!, "dev")).req;
  const sponsor = (await apiAs(playwright, baseURL!, "sponsor")).req;

  await login(page, "admin");
  await page.goto(`/e/${key}`);
  await openSection(page, "Accesso ristretto");
  const box = page
    .getByRole("group", { name: "Accesso ristretto" })
    .or(page.locator("details", { hasText: "Accesso ristretto" }))
    .first();
  await expect(box).toBeVisible();
  await box.getByRole("checkbox", { name: "Limita l'accesso a questa richiesta" }).check();
  // Scelta multipla: la lista resta aperta dopo ogni voce, si chiude con Esc.
  await box.getByRole("combobox", { name: "Persone" }).click();
  await page.getByRole("combobox", { name: /^Cerca/ }).fill("Paolo");
  await page.getByRole("option", { name: "Paolo Riva" }).click();
  await page.keyboard.press("Escape");
  await expect(box.getByText("Paolo Riva")).toBeVisible();
  await box.getByRole("button", { name: "Salva chi la vede" }).click();
  await expect(box.getByRole("status")).toContainText("la richiesta ha l'accesso ristretto");
  // Etichetta ben visibile nell'intestazione.
  await expect(page.locator("header").getByText("Accesso ristretto", { exact: true })).toBeVisible();

  // Chi è nell'elenco, lo sponsor (stakeholder) e l'amministratore la vedono; l'editor estraneo no.
  await call(lead, "GET", `/api/v1/elements/${key}`);
  await call(sponsor, "GET", `/api/v1/elements/${key}`);
  const r = await dev.fetch(`/api/v1/elements/${key}`);
  expect(r.status()).toBe(404);
  const found = await call<{ items: { key: string }[] }>(
    dev,
    "GET",
    `/api/v1/elements?q=${encodeURIComponent(titolo)}`,
  );
  expect(found.items.map((i) => i.key)).not.toContain(key);
  const mine = await call<{ items: { key: string }[] }>(
    lead,
    "GET",
    `/api/v1/elements?q=${encodeURIComponent(titolo)}`,
  );
  expect(mine.items.map((i) => i.key)).toContain(key);

  // Negli elenchi un segno «Accesso ristretto» accanto al titolo (non «Riservata»: è un valore della Classificazione).
  await page.goto("/requests");
  await expect(page.getByText("Accesso ristretto", { exact: true }).first()).toBeVisible();

  // Vista da telefono: niente scorrimento orizzontale.
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto(`/e/${key}`);
  await expect(page.locator("header").getByText("Accesso ristretto", { exact: true })).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto(`/e/${key}`);

  // Si toglie: serve la conferma, poi la richiesta torna visibile a tutti.
  await openSection(page, "Accesso ristretto");
  const box2 = page.locator("details", { hasText: "Accesso ristretto" }).first();
  await box2.getByRole("checkbox", { name: "Limita l'accesso a questa richiesta" }).uncheck();
  page.once("dialog", (d) => d.accept());
  await box2.getByRole("button", { name: "Togli l'accesso ristretto" }).click();
  await expect(box2.getByRole("status")).toContainText("non ha più l'accesso ristretto");
  await call(dev, "GET", `/api/v1/elements/${key}`);
});

test("l'amministratore apre d'ufficio, con il motivo, una riservata di cui non fa parte", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req: lead } = await apiAs(playwright, baseURL!, "lead");
  const titolo = uniq("Storia riservata");
  const story = await call<{ id: string; key: string }>(lead, "POST", "/api/v1/work/spaces/WEB/items", {
    type: "story",
    title: titolo,
  });
  await call(lead, "PUT", `/api/v1/elements/${story.id}/confidential`, { on: true, members: [] });
  await lead.dispose();

  await login(page, "admin");
  await page.goto(`/e/${story.key}`);
  const dialogo = page.getByTestId("ufficio-dialogo");
  await expect(dialogo).toContainText("è riservata e tu non sei tra chi la vede");
  await dialogo.getByLabel("Perché agisci d'ufficio").fill("Verifica chiesta dall'audit interno");
  await dialogo.getByRole("button", { name: "Conferma d'ufficio" }).click();
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
  // La seconda volta non chiede più nulla: resta nella storia, il riesame tocca a un altro amministratore.
  await page.reload();
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
  await expect(page.getByTestId("ufficio-dialogo")).toHaveCount(0);
});
