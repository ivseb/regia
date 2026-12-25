// Il calendario degli organi lavorato da un membro semplice, non presidente né segretario: seduta da un clic sul
// giorno, serie, trascinamento nel mese e nella settimana, durata, annullamento e indirizzo per Outlook. Chi non siede
// nell'organo lo legge soltanto.
import { test, expect, type Page } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

const pad = (n: number) => String(n).padStart(2, "0");
const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
/** Un giorno feriale del mese prossimo: il primo martedì, poi quelli dopo. */
const nextMonth = (() => {
  const now = new Date();
  const d = new Date(now.getFullYear(), now.getMonth() + 1, 1);
  while (d.getDay() !== 2) d.setDate(d.getDate() + 1);
  return d;
})();
const plus = (n: number) => new Date(nextMonth.getFullYear(), nextMonth.getMonth(), nextMonth.getDate() + n);
const cell = (page: Page, d: Date) =>
  page
    .getByTestId("calendario-organi")
    .getByRole("button", { name: `Nuova seduta il ${d.toLocaleDateString("it", { day: "numeric", month: "long" })}` });

type Api = Awaited<ReturnType<typeof apiAs>>;
const memberOf = async (a: Api) => (await call(a.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
const sessionsOf = async (a: Api, body: string) =>
  (
    await call<{ items: { scheduled_at: string; duration_minutes: number; status: string }[] }>(
      a.req,
      "GET",
      `/api/v1/governance/meetings?body=${body}`,
    )
  ).items.filter((m) => m.status !== "cancelled");

test("un membro lavora sul calendario del suo organo; chi non ne fa parte lo legge", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const admin = await apiAs(playwright, baseURL!, "admin");
  const member = await apiAs(playwright, baseURL!, "dev");
  const name = uniq("Comitato calendario");
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name,
    kind: "committee",
    chair_id: await memberOf(admin),
    members: [{ member_id: await memberOf(member) }],
  });
  await login(page, "dev");
  await page.goto("/governance");
  const calendar = page.getByTestId("calendario-organi");
  await scegli(calendar.getByLabel("Quali organi"), name);
  await calendar.getByRole("button", { name: "Mese successivo" }).click();

  // Una serie da un clic sul giorno, senza dire l'organo: è l'unico che gestisce.
  await cell(page, nextMonth).click();
  const form = page.getByTestId("nuova-seduta");
  await expect(form.getByLabel("Giorno")).toHaveValue(ymd(nextMonth));
  await form.getByLabel("Dalle").fill("10:00");
  await expect(form.getByLabel("Alle", { exact: true })).toHaveValue("11:00");
  await scegli(form.getByLabel("Si ripete"), "Ogni settimana");
  await form.getByLabel("Fino al").fill(ymd(plus(14)));
  await expect(form.getByTestId("nuova-seduta-anteprima")).toBeVisible();
  const skip = form.getByLabel("Salta i giorni di festa e di chiusura");
  if (await skip.count()) await skip.uncheck();
  await expect(form.getByTestId("nuova-seduta-anteprima")).toContainText("Nascono 3 sedute");
  await page.screenshot({ path: test.info().outputPath("new-1440.png") });
  await form.getByRole("button", { name: "Crea 3 sedute" }).click();
  await expect(calendar.getByTestId("calendario-esito")).toContainText("Create 3 sedute");
  await expect(calendar.getByTestId("calendario-seduta")).toHaveCount(3);
  // Ognuna sta sotto il suo giorno della settimana.
  const tuesday = (await calendar.getByText("mar", { exact: true }).boundingBox())!;
  const first = (await calendar.getByTestId("calendario-seduta").first().boundingBox())!;
  expect(first.x).toBeGreaterThanOrEqual(tuesday.x);
  expect(first.x).toBeLessThan(tuesday.x + tuesday.width);
  await page.screenshot({ path: test.info().outputPath("month-1440.png"), fullPage: true });

  // Trascinata sul giorno dopo: si vede prima che cosa cambia, e si sposta solo lei.
  const target = cell(page, plus(8)).locator("xpath=ancestor::div[1]");
  await calendar.getByTestId("calendario-seduta").nth(1).dragTo(target);
  const move = page.getByTestId("sposta-seduta");
  await expect(move.getByTestId("calendario-anteprima")).toContainText("Riceve");
  await page.screenshot({ path: test.info().outputPath("move-1440.png") });
  await move.getByRole("button", { name: "Sposta", exact: true }).click();
  await expect(calendar.getByTestId("calendario-esito")).toContainText("Seduta aggiornata");
  expect((await sessionsOf(member, body.id)).map((m) => ymd(new Date(m.scheduled_at)))).toEqual([
    ymd(nextMonth),
    ymd(plus(8)),
    ymd(plus(14)),
  ]);

  // Nella settimana si tira il bordo: da un'ora a due.
  await calendar.getByRole("button", { name: "Settimana", exact: true }).click();
  while (!(await calendar.locator(`[data-day="${ymd(nextMonth)}"]`).count()))
    await calendar.getByRole("button", { name: "Settimana successiva" }).click();
  const edge = (await calendar.getByTestId("calendario-durata").first().boundingBox())!;
  await page.mouse.move(edge.x + edge.width / 2, edge.y + 3);
  await page.mouse.down();
  await page.mouse.move(edge.x + edge.width / 2, edge.y + 3 + 48, { steps: 6 });
  await page.mouse.up();
  await page.getByTestId("sposta-seduta").getByRole("button", { name: "Salva" }).click();
  await expect(calendar.getByTestId("calendario-esito")).toBeVisible();
  await expect(calendar.getByTestId("calendario-seduta").first()).toContainText("10:00–12:00");
  await page.screenshot({ path: test.info().outputPath("week-1440.png"), fullPage: true });
  await expectNoHorizontalScroll(page);

  // Il resto della serie si annulla insieme, con il perché.
  await calendar.getByTestId("calendario-seduta").first().click();
  const panel = page.getByTestId("seduta-aperta");
  await expect(panel).toContainText("si ripete");
  await page.screenshot({ path: test.info().outputPath("panel-1440.png") });
  await panel.getByRole("button", { name: /Annulla la seduta/ }).click();
  const cancel = page.getByTestId("annulla-seduta");
  await cancel.getByLabel("Tutta la serie ancora da tenere").check();
  await expect(cancel.getByTestId("annulla-anteprima")).toContainText("Si annullano 3 sedute");
  await cancel.locator("textarea").fill("Il comitato non serve più");
  await cancel.getByRole("button", { name: "Annulla 3 sedute" }).click();
  await expect(calendar.getByTestId("calendario-esito")).toContainText("Annullate 3 sedute");
  expect(await sessionsOf(member, body.id)).toHaveLength(0);

  // Chi non siede nell'organo lo vede ma non ci lavora; sul telefono è un elenco.
  await call(admin.req, "POST", "/api/v1/governance/calendar", {
    body_id: body.id,
    start: new Date(plus(1).getTime() + 15 * 3_600_000).toISOString(),
    duration: 60,
  });
  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  await scegli(calendar.getByLabel("Quali organi"), name);
  await expect(calendar.getByTestId("calendario-elenco").getByRole("button", { name: /Sposta o annulla/ })).toHaveCount(
    1,
  );
  await page.screenshot({ path: test.info().outputPath("list-375.png"), fullPage: true });
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1440, height: 900 });
  await login(page, "dev2");
  await page.goto("/governance");
  await scegli(calendar.getByLabel("Quali organi"), name);
  await calendar.getByRole("button", { name: "Mese successivo" }).click();
  await expect(calendar.getByTestId("calendario-seduta")).toHaveCount(1);
  await expect(calendar.getByRole("button", { name: /^Nuova seduta/ })).toHaveCount(0);
  await calendar.getByTestId("calendario-seduta").click();
  await expect(page.getByTestId("seduta-aperta").getByRole("link", { name: "Apri la seduta" })).toBeVisible();
  await expect(page.getByTestId("seduta-aperta").getByRole("button", { name: "Modifica" })).toHaveCount(0);
});

test("l'indirizzo del calendario si crea, si legge senza accesso e si spegne", async ({
  page,
  playwright,
  baseURL,
}) => {
  await login(page, "admin");
  await page.goto("/governance");
  await page.getByRole("button", { name: "Aggiungi a Outlook o Google" }).click();
  const feed = page.getByTestId("calendario-indirizzo");
  await feed.getByRole("button", { name: /Crea (il mio indirizzo|un indirizzo nuovo)/ }).click();
  const url = new URL((await feed.locator("code").textContent())!);
  await page.screenshot({ path: test.info().outputPath("feed-1440.png") });
  const outlook = await playwright.request.newContext({ baseURL });
  const read = await outlook.get(url.pathname);
  expect(read.headers()["content-type"]).toContain("text/calendar");
  expect(await read.text()).toContain("BEGIN:VCALENDAR");
  await feed.getByRole("button", { name: "Spegni l'indirizzo" }).click();
  await expect(feed.getByRole("button", { name: "Crea il mio indirizzo" })).toBeVisible();
  expect((await outlook.get(url.pathname)).status()).toBe(404);
});
