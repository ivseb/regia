// Gli elenchi lunghi che si ordinano premendo un'intestazione: progetti, rischi, persone, rilasci e conti di
// un'applicazione. L'ordine si guarda sulle righe, non solo sulla freccia.
import { expect, test, type Page } from "@playwright/test";
import { call, login, scegli, uniq } from "../fixtures";

/** Preme un'intestazione tre volte: il primo verso, l'altro, di nuovo l'ordine di partenza. */
async function pressHeader(page: Page, table: string, name: RegExp, first: "ascending" | "descending") {
  const header = page.locator(table).getByRole("columnheader", { name });
  for (const dir of first === "ascending" ? ["ascending", "descending"] : ["descending", "ascending"]) {
    await header.getByRole("button").click();
    await expect(header).toHaveAttribute("aria-sort", dir);
    await expect(page.locator(`${table} th[aria-sort]`)).toHaveCount(1);
    await expect(page).toHaveURL(dir === "descending" ? /sort=-/ : /sort=[^-]/);
    await expect(page.locator(`${table} tbody tr`).first()).toBeVisible();
  }
  await header.getByRole("button").click();
  await expect(header).not.toHaveAttribute("aria-sort", /./);
  await expect(page).not.toHaveURL(/sort=/);
}

test("projects sort from every header and the address keeps the order", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/projects");
  const table = "main table[aria-label]";
  await expect(page.locator(table)).toBeVisible();
  const headers: [RegExp, "ascending" | "descending"][] = [
    [/^Progetto/, "ascending"],
    [/^Semaforo/, "descending"],
    [/^Avanzamento/, "ascending"],
    [/^Ritardi/, "descending"],
  ];
  for (const [name, first] of headers) await pressHeader(page, table, name, first);
  // Tre progetti di questa prova: le altre ne creano intanto, e l'elenco intero non starebbe fermo.
  const tag = uniq("Ordine");
  for (const letter of ["b", "c", "a"])
    await call(page.request, "POST", "/api/v1/projects", { title: `${tag} ${letter}`, template: "mixed" });
  await page.goto("/projects?sort=-title");
  await page.getByRole("searchbox").fill(tag);
  const titles = page.locator(`${table} tbody tr td:first-child`);
  const order = (letters: string) => [...letters].map((l) => new RegExp(`${tag} ${l}`));
  await expect(titles).toHaveText(order("cba"));
  const header = page
    .locator(table)
    .getByRole("columnheader", { name: /^Progetto/ })
    .getByRole("button");
  // Tolto l'ordine valgono i più recenti prima; poi di nuovo crescente.
  await header.click();
  await expect(titles).toHaveText(order("acb"));
  await header.click();
  await expect(titles).toHaveText(order("abc"));
});

test("risks sort by level with the unassessed ones last", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/risks?tab=risks&stage=all");
  const table = "main table.ux-catalog";
  await expect(page.locator(table)).toBeVisible();
  for (const name of [/^Chiave/, /^Rischio/, /^Trattamento/, /^Fase/, /^Titolare/])
    await pressHeader(page, table, name, "ascending");
  for (const name of [/^Inerente/, /^Residuo/]) await pressHeader(page, table, name, "descending");
  const tag = uniq("Ordine");
  const levels = { basso: [1, 1], alto: [4, 4], medio: [2, 3], ignoto: [] as number[] };
  for (const [name, [likelihood, impact]] of Object.entries(levels))
    await call(page.request, "POST", "/api/v1/risks", {
      title: `${tag} ${name}`,
      ...(likelihood ? { inherent_likelihood: likelihood, inherent_impact: impact } : {}),
    });
  for (const [sort, names] of [
    ["-inherent", ["alto", "medio", "basso", "ignoto"]],
    ["inherent", ["basso", "medio", "alto", "ignoto"]],
  ] as const) {
    await page.goto(`/risks?tab=risks&stage=all&q=${encodeURIComponent(tag)}&sort=${sort}`);
    await expect(page.locator(`${table} tbody tr .font-medium`)).toHaveText(names.map((n) => `${tag} ${n}`));
  }
});

test("people sort on the server, with the filters they already have", async ({ page }) => {
  await login(page, "admin");
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/settings/people?status=active");
  const table = "main table";
  await expect(page.locator(table)).toBeVisible();
  for (const name of [/^Persona/, /^Reparto/, /^Accesso/]) await pressHeader(page, table, name, "ascending");
  await expect(page).toHaveURL(/status=active/);
  const tag = uniq("Ordine");
  for (const letter of ["b", "c", "a"])
    await call(page.request, "POST", "/api/v1/admin/members", {
      email: `${tag}-${letter}@demo.test`.toLowerCase().replace(/[^a-z0-9@.]+/g, "-"),
      display_name: `${tag} ${letter}`,
      mode: "create",
    });
  await page.goto(`/settings/people?q=${encodeURIComponent(tag)}&sort=-name`);
  const names = page.locator(`${table} tbody tr td:first-child button`);
  await expect(names).toHaveText([`${tag} c`, `${tag} b`, `${tag} a`]);
  await page
    .locator(table)
    .getByRole("columnheader", { name: /^Persona/ })
    .getByRole("button")
    .click();
  await expect(names).toHaveText([`${tag} a`, `${tag} b`, `${tag} c`]);
});

test("releases sort by date across pages and keep the filters", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/releases?list=true&environment=prod");
  const table = "[data-testid=elenco-rilasci]";
  await expect(page.locator(table)).toBeVisible();
  for (const name of [/^Applicazione/, /^Stato/]) await pressHeader(page, table, name, "ascending");
  for (const name of [/^Data/, /^Elementi a mano/]) await pressHeader(page, table, name, "descending");
  await expect(page).toHaveURL(/environment=prod/);
  // Le righe sono quelle dell'ultima risposta che la pagina ha ricevuto: altre prove dichiarano rilasci nel frattempo.
  let last: { version: string; at: string | null; planned_for: string | null }[] = [];
  page.on("response", async (r) => {
    if (r.url().includes("/devsecops/releases?") && r.url().includes("sort=date")) last = (await r.json()).items;
  });
  await page.goto("/releases?sort=date&environment=prod");
  await expect
    .poll(async () => {
      const shown = await page.locator(`${table} tbody tr td:first-child a`).allInnerTexts();
      return shown.length > 1 && shown.join() === last.map((r) => r.version).join();
    })
    .toBe(true);
  const days = last.map((r) => Date.parse(r.at ?? r.planned_for ?? "")).filter((d) => !Number.isNaN(d));
  expect(days).toEqual([...days].sort((a, b) => a - b));
});

test("the accounts of an application are searched, filtered and sorted, page by page", async ({ page }) => {
  await login(page, "admin");
  const code = `LNG${Date.now().toString(36)}`.toUpperCase();
  await call(page.request, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome\n${code};Conti ${code}\n`,
  });
  const apps = await call<{ items: { key: string; code: string }[] }>(
    page.request,
    "GET",
    "/api/v1/access/applications",
  );
  const app = apps.items.find((a) => a.code === code)!;
  const two = (n: number) => String(n).padStart(2, "0");
  const accounts = Array.from({ length: 60 }, (_, i) => ({
    account: `conto-${two(i)}`,
    email: `conto-${two(i)}@altrove.test`,
    name: `Persona ${two(i)}`,
    roles: [i % 2 ? "lettura" : "operatore"],
    privileged: i === 7,
    // Chi ha il numero più alto è entrato prima; l'ultimo non è mai entrato.
    last_login_at: i === 59 ? undefined : new Date(Date.now() - (i + 1) * 3_600_000).toISOString(),
  }));
  await call(page.request, "POST", `/api/v1/access/applications/${app.key}/accounts`, { accounts });

  await page.goto(`/settings/access-reviews/applications/${app.key}`);
  const list = page.getByRole("region", { name: "Conti" });
  const names = list.getByRole("listitem").filter({ hasText: "@altrove.test" }).locator(".font-medium");
  await expect(list.getByText("60 conti")).toBeVisible();
  await expect(names).toHaveCount(50);
  await expect(names.first()).toHaveText("Persona 00");
  await list.getByRole("button", { name: "Avanti" }).click();
  await expect(names).toHaveCount(10);
  await expect(names.first()).toHaveText("Persona 50");

  // Cambiare l'ordine riparte dalla prima pagina; chi non è mai entrato resta in fondo nei due versi.
  await scegli(list.getByLabel("Ordina per"), "Ultimo accesso");
  await expect(names.first()).toHaveText("Persona 58");
  await list.getByRole("button", { name: /^Crescente/ }).click();
  await expect(names.first()).toHaveText("Persona 00");
  await expect(page).toHaveURL(/sort=-last_login/);
  await list.getByRole("button", { name: "Avanti" }).click();
  await expect(names.last()).toHaveText("Persona 59");

  await scegli(list.getByLabel("Da guardare"), "Privilegiati");
  await expect(names).toHaveText(["Persona 07"]);
  await list.getByLabel("Cerca un conto").fill("conto-08");
  await expect(list.getByText("Nessun conto con questi filtri.")).toBeVisible();
  await page.reload();
  await expect(list.getByLabel("Cerca un conto")).toHaveValue("conto-08");
  await list.getByRole("button", { name: "Togli i filtri" }).click();
  await expect(list.getByText("60 conti")).toBeVisible();
});

test("on a phone projects and risks are sorted from the menu", async ({ page }) => {
  await login(page, "admin");
  await page.setViewportSize({ width: 390, height: 844 });
  for (const [path, option, sort] of [
    ["/projects", "Semaforo", "-signal"],
    ["/risks?tab=risks", "Residuo", "-residual"],
  ]) {
    await page.goto(path);
    await scegli(page.getByLabel("Ordina per"), option);
    await expect(page).toHaveURL(new RegExp(`sort=${sort}`));
    await page.getByRole("button", { name: /^Decrescente/ }).click();
    await expect(page).toHaveURL(new RegExp(`sort=${sort.slice(1)}`));
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  }
});
