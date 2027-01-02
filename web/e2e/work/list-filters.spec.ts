// Board, backlog e ore con un filtro o un elenco lungo: i numeri dicono il vero e il filtro si può togliere.
import { expect, test } from "@playwright/test";
import { apiAs, call, login, scegli, uniq } from "../fixtures";

async function newSpace(playwright: Parameters<typeof apiAs>[0], baseURL: string, items: number) {
  const { req } = await apiAs(playwright, baseURL, "admin");
  const team = uniq("Team filtri");
  await call(req, "POST", "/api/v1/teams", { name: team });
  const spaces = await call(req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s: { team: string }) => s.team === team).key as string;
  const keys: string[] = [];
  for (let i = 0; i < items; i++)
    keys.push(
      (await call(req, "POST", `/api/v1/work/spaces/${space}/items`, { type: "task", title: `Voce ${i}` })).key,
    );
  return { req, space, keys };
}

test("closing a sprint counts the open items hidden by the filter", async ({ page, playwright, baseURL }) => {
  const { req, space, keys } = await newSpace(playwright, baseURL!, 3);
  const day = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10);
  const sprint = await call(req, "POST", `/api/v1/work/spaces/${space}/sprints`, {
    title: "Sprint 1",
    start: day(0),
    end: day(10),
  });
  for (const k of keys) await call(req, "PUT", `/api/v1/work/elements/${k}/sprint`, { sprint: sprint.key });
  await call(req, "POST", `/api/v1/work/sprints/${sprint.key}/start`);
  await req.dispose();

  await login(page, "admin");
  await page.goto(`/delivery/backlog?space=${space}&q=${encodeURIComponent(`chiave: ${keys[0]}`)}`);
  await expect(page.getByText("Voce 0")).toBeVisible();
  await expect(page.getByText("Voce 1")).toHaveCount(0);
  await page.getByRole("button", { name: "Chiudi lo sprint" }).click();
  await expect(page.getByRole("dialog")).toContainText("3 elementi non sono chiusi");
});

test("a filter that hides everything says so and can be removed", async ({ page, playwright, baseURL }) => {
  const { req, space } = await newSpace(playwright, baseURL!, 1);
  await req.dispose();
  await login(page, "admin");
  const q = encodeURIComponent("tipo: bug");
  await page.goto(`/delivery/backlog?space=${space}&q=${q}`);
  await expect(page.getByText("Nessun elemento con questo filtro.").first()).toBeVisible();
  await page.goto(`/delivery/board?space=${space}&sprint=all&q=${q}`);
  await expect(page.getByText("Nessun elemento con questo filtro.")).toBeVisible();
  // Sopra le colonne, non in fondo alla pagina.
  const said = (await page.getByTestId("stato-vuoto").boundingBox())!;
  const column = (await page.getByText("Da fare", { exact: true }).first().boundingBox())!;
  expect(said.y).toBeLessThan(column.y);
  await page.getByTestId("stato-vuoto").getByRole("button", { name: "Togli i filtri" }).click();
  await expect(page.getByText("Voce 0")).toBeVisible();
  await expect(page).not.toHaveURL(/[?&]q=/);
});

test("every hour logged on an item can be reached", async ({ page, playwright, baseURL }) => {
  const { req, keys } = await newSpace(playwright, baseURL!, 1);
  const day = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString().slice(0, 10);
  for (let i = 0; i < 9; i++)
    await call(req, "POST", `/api/v1/work/elements/${keys[0]}/time`, {
      date: day(i),
      duration: "15m",
      text: `Giorno ${i}`,
    });
  await req.dispose();
  await login(page, "admin");
  await page.goto(`/e/${keys[0]}`);
  const all = page.getByRole("button", { name: "Mostra tutte (9)" });
  await all.click();
  await expect(page.getByText("Giorno 8")).toBeVisible();
  await expect(all).toHaveCount(0);
});

test("the hours without a team can be used as a filter", async ({ page, playwright, baseURL }) => {
  const { req, keys } = await newSpace(playwright, baseURL!, 1);
  await call(req, "POST", `/api/v1/work/elements/${keys[0]}/time`, {
    date: new Date().toISOString().slice(0, 10),
    duration: "15m",
  });
  await req.dispose();
  await login(page, "admin");
  await page.goto("/time/report");
  await scegli(page.getByRole("combobox", { name: "Raggruppa per" }), { value: "epic" });
  const asked = page.waitForRequest((r) => r.url().includes("/work/time/report") && r.url().includes("epic=none"));
  await page.getByRole("button", { name: "Senza epic", exact: true }).click();
  await asked;
  await expect(page.getByTitle("Togli il filtro")).toContainText("Senza epic");
});

test("the cost of the inner rows and of the total is under its own column", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/time/report");
  const table = page.getByRole("table").first();
  const total = table.getByRole("row").filter({ has: page.getByRole("rowheader", { name: "Totale" }) });
  await expect(total).toBeVisible();
  const columns = await table.getByRole("columnheader").allInnerTexts();
  const cost = columns.findIndex((c) => c.trim().toLowerCase() === "costo");
  await expect(total.locator("th, td").nth(cost)).toContainText(/€|senza tariffa/);
});
