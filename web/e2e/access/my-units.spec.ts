// «Il mio reparto» e il perimetro in testata: chi guida un reparto vede il suo, non tutta l'azienda; il selettore
// compare solo a chi ha fra che cosa scegliere. Un'organizzazione a parte, perché contano tutte le unità di ognuno.
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import {
  PASSWORD,
  apiAs,
  call,
  createTenant,
  expectNoHorizontalScroll,
  login,
  memberId,
  scegli,
  uniq,
} from "../fixtures";

type Company = { slug: string; req: APIRequestContext; id: Record<string, string> };

const unit = (c: Company, name: string, kind: string, parent?: string, manager?: string) =>
  call<{ id: string }>(c.req, "POST", "/api/v1/org/units", {
    name,
    kind,
    parent_id: parent && c.id[parent],
    manager_id: manager,
  }).then((u) => (c.id[name] = u.id));

/** Una persona dell'azienda, che ne fa parte come tutti; restituisce il nome con cui entra. */
async function person(c: Company, name: string, role: string, units: string[] = []) {
  const { items: roles } = await call<{ items: { id: string; key: string }[] }>(c.req, "GET", "/api/v1/admin/roles");
  const local = `${name.toLowerCase()}-${c.slug}`;
  const added = await call<{ link: { path: string } }>(c.req, "POST", "/api/v1/admin/members", {
    email: `${local}@demo.test`,
    display_name: name,
    member_type: "standard",
    mode: "invite",
    role_ids: [roles.find((r) => r.key === role)!.id],
  });
  await call(c.req, "POST", `/api/v1/auth/invitations/${added.link.path.split("/").pop()}/accept`, {
    display_name: name,
    password: PASSWORD,
  });
  const id = await memberId(c.req, name);
  for (const u of ["Compagnia", ...units])
    await call(c.req, "PUT", `/api/v1/org/units/${c.id[u]}/members/${id}`, { role: "member" });
  return { local, id };
}

type Playwright = Parameters<typeof apiAs>[0];

async function company(playwright: Playwright, baseURL: string): Promise<Company> {
  const slug = uniq("reparti").replace(" ", "-");
  await createTenant((await apiAs(playwright, baseURL, "admin")).req, `Reparti ${slug}`, slug);
  const { req } = await apiAs(playwright, baseURL, "admin", slug);
  const c: Company = { slug, req, id: {} };
  await unit(c, "Compagnia", "company");
  await unit(c, "Sinistri", "department", "Compagnia");
  return c;
}

const picker = (page: Page) => page.getByRole("combobox", { name: "Mostra il lavoro di" });
const nav = (page: Page) => page.getByRole("navigation", { name: "Navigazione principale" });

test("chi guida un solo reparto apre la sua scheda, senza l'organigramma e senza selettore", async ({
  page,
  playwright,
  baseURL,
}) => {
  const c = await company(playwright, baseURL!);
  const lead = await person(c, "Tiziano", "viewer");
  await unit(c, "Area digitale", "department", "Compagnia", lead.id);
  await person(c, "Piera", "viewer", ["Area digitale"]);
  await login(page, lead.local, c.slug);
  await page.goto("/requests");
  await nav(page).getByRole("link", { name: "Il mio reparto", exact: true }).click();
  await expect(page).toHaveURL(/\/my-units$/);
  await expect(page.getByRole("heading", { level: 1, name: "Il mio reparto" })).toBeVisible();
  const card = page.getByRole("article", { name: "Area digitale" });
  await expect(card.getByRole("region", { name: "Persone di Area digitale" })).toContainText("Piera");
  await expect(card.getByRole("button", { name: "Assegna un incarico" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Modifica" })).toHaveCount(0);
  await expect(page.getByText("Sinistri")).toHaveCount(0);
  await expect(page.getByRole("heading", { name: /^Sotto a/ })).toHaveCount(0);

  // Un solo reparto: non c'è niente fra cui scegliere, su nessuna pagina.
  await page.goto("/requests");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(nav(page).getByRole("link", { name: "Il mio reparto" })).toBeVisible();
  await expect(picker(page)).toHaveCount(0);

  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/my-units");
  await expect(card).toBeVisible();
  await expectNoHorizontalScroll(page);
  // L'organigramma intero resta raggiungibile, in sola lettura.
  await page.getByRole("link", { name: "Vedi tutto l'organigramma" }).click();
  await expect(page.locator('[data-unit="Sinistri"]')).toBeVisible();
  await expect(page.getByRole("button", { name: "Aggiungi reparto" })).toHaveCount(0);
});

test("chi guida più reparti sceglie fra i suoi e quelli sotto, anche nel perimetro", async ({
  page,
  playwright,
  baseURL,
}) => {
  const c = await company(playwright, baseURL!);
  const lead = await person(c, "Tiziano", "viewer");
  await unit(c, "Area digitale", "division", "Compagnia", lead.id);
  await unit(c, "App", "department", "Area digitale");
  await unit(c, "Filiali", "department", "Compagnia", lead.id);
  await login(page, lead.local, c.slug);
  await page.goto("/requests");
  await nav(page).getByRole("link", { name: "I miei reparti", exact: true }).click();
  const list = page.getByRole("region", { name: "I miei reparti" });
  await expect(list.locator("[data-unit]")).toHaveText([/Area digitale/, /App/, /Filiali/]);
  await list.locator('[data-unit="App"]').click();
  const card = page.getByRole("article", { name: "App" });
  await expect(card).toContainText("Reparto");
  await expect(card).toContainText("Responsabile da assegnare");
  // Un'unità senza persone non mostra un elenco vuoto a chi non può aggiungerne.
  await expect(card.getByRole("region", { name: "Persone di App" })).toHaveCount(0);
  await card.getByRole("navigation", { name: "Sotto a" }).getByRole("button", { name: "Area digitale" }).click();
  await expect(page.getByRole("region", { name: "Sotto a Area digitale" }).locator("[data-unit]")).toHaveCount(1);
  await page.getByRole("button", { name: "I miei reparti" }).click();
  await expect(list).toBeVisible();
  // Qui il perimetro non restringe niente, quindi non c'è; dove restringe propone solo le sue unità.
  await expect(picker(page)).toHaveCount(0);
  await page.goto("/requests");
  await picker(page).click();
  await expect(page.getByRole("option")).toHaveText([/Tutto/, /Area digitale/, /App/, /Filiali/]);
});

test("il perimetro sparisce a chi sta in un solo reparto, con la scelta che aveva; la Finanza lo tiene intero", async ({
  page,
  playwright,
  baseURL,
}) => {
  const c = await company(playwright, baseURL!);
  await unit(c, "Perizie", "department", "Sinistri");
  const member = await person(c, "Piera", "viewer", ["Sinistri", "Perizie"]);
  const finance = await person(c, "Giulia", "finance");
  await login(page, member.local, c.slug);
  await page.goto("/requests");
  await scegli(picker(page), { value: c.id["Perizie"] });
  // Lascia il reparto che aveva scelto: la scelta si azzera da sola e il selettore non serve più.
  await call(c.req, "DELETE", `/api/v1/org/units/${c.id["Perizie"]}/members/${member.id}`);
  await page.reload();
  await expect(picker(page)).toHaveCount(0);
  await expect.poll(() => page.evaluate((id) => sessionStorage.getItem("regia.scope." + id), member.id)).toBe("");

  await login(page, finance.local, c.slug);
  await page.goto("/requests");
  await picker(page).click();
  await expect(page.getByRole("option")).toHaveText([/Tutto/, /Sinistri/, /Perizie/]);
});
