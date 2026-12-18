// «Da fare» completo (verifica di usabilità, G1, G23, F21): la richiesta inviata si prende in carico
// dalla pagina; quella rimandata torna al richiedente con il motivo e si rinvia da lì; il SAL del
// fornitore si accetta in un passo, dalla Panoramica del progetto e da «Da fare»; sul telefono niente
// scorrimento laterale.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, mostraTutteDaFare, newRequest, uniq } from "../fixtures";

type Item = { id: string; key: string; title: string };

async function supplierClaim(req: APIRequestContext) {
  const p = await call<{ key: string; title: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Commessa firma"),
    template: "contract",
    no_phases: true,
  });
  const wp = await call<Item>(req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: uniq("Integrazione firma"),
    delivery_mode: "supplier",
    estimate_effort_days: 10,
    start: "2032-03-01",
    end: "2032-03-26",
  });
  await call(req, "PUT", `/api/v1/plan-items/${wp.id}/supplier`, {
    contract_ref: "Ordine 32/1",
    contract_amount_cents: 2_000_000,
  });
  // Il PM registra il SAL ricevuto fuori da Regia senza accettarlo: resta da accettare.
  const sv = await call<{ claims: { key: string }[] }>(req, "POST", `/api/v1/plan-items/${wp.id}/claims`, {
    percent: 30,
    note: "SAL di marzo",
  });
  return { p, wp, claim: sv.claims[0].key };
}

test("richiesta inviata: il demand manager la prende in carico da Da fare", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(req, uniq("Archivio delle delibere"));
  await req.dispose();
  await login(page, "dm");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const sec = page.getByRole("region", { name: /^Richieste da far avanzare/ });
  const card = sec.getByRole("listitem", { name: key, exact: true });
  await expect(card).toBeVisible();
  await expect(card.getByText("Da prendere in carico")).toBeVisible();
  await card.getByRole("button", { name: "Prendi in carico", exact: true }).click();
  await expect(card).toHaveCount(0);
  await expect(page.getByText(`${key}: fatto.`)).toBeVisible();
  const d = await call(page.request, "GET", `/api/v1/elements/${id}`);
  expect(d.element.state).toBe("Triage");
});

// Il richiedente del portale non usa «Da fare» (la pagina lo porta al portale): qui chiede un architetto.
test("richiesta rimandata: tocca al richiedente, con il motivo, e la rinvia da Da fare", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "arch");
  const { id, key } = await newRequest(req, uniq("Firma digitale dei contratti"));
  await req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await call(dm.req, "POST", `/api/v1/elements/${id}/transitions`, {
    to: "Bozza",
    comment: "Manca il preventivo del fornitore.",
  });
  await dm.req.dispose();
  await login(page, "arch");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const card = page.getByRole("listitem", { name: key, exact: true });
  await expect(card.getByText("Rimandata a te")).toBeVisible();
  await expect(card.getByText(/Manca il preventivo del fornitore\./)).toBeVisible();
  await expect(card.getByRole("link", { name: "Apri e correggi" })).toBeVisible();
  await card.getByRole("button", { name: "Invia", exact: true }).click();
  await expect(card).toHaveCount(0);
  const d = await call(page.request, "GET", `/api/v1/elements/${id}`);
  expect(d.element.state).toBe("Inviata");
});

test("SAL da accettare: un passo dalla Panoramica del progetto", async ({ page, playwright, baseURL }) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { p, wp, claim } = await supplierClaim(req);
  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=panoramica`);
  const list = page.getByTestId("panoramica-sal");
  const row = list.getByRole("listitem").filter({ hasText: wp.title });
  await expect(row.getByText("SAL da accettare")).toBeVisible();
  await expect(row.getByRole("link", { name: new RegExp(`Work package ${wp.key}`) })).toBeVisible();
  await row.getByRole("button", { name: "Accetta", exact: true }).click();
  await expect(page.getByText(`${claim}: accettato.`)).toBeVisible();
  await expect(page.getByTestId("panoramica-sal")).toHaveCount(0);
  const sv = await call<{ progress: number }>(req, "GET", `/api/v1/plan-items/${wp.id}/supplier`);
  expect(sv.progress).toBe(30);
  await req.dispose();
});

test("SAL da accettare: anche da Da fare, con il collegamento al work package", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { wp, claim } = await supplierClaim(req);
  await login(page, "admin");
  await page.goto("/da-fare");
  await mostraTutteDaFare(page);
  const sec = page.getByRole("region", { name: /^Progetti/ });
  const card = sec.getByRole("listitem", { name: claim, exact: true });
  await expect(card.getByRole("link", { name: "Apri il work package" })).toHaveAttribute("href", `/e/${wp.key}`);
  // Respingere chiede il motivo.
  await card.getByRole("button", { name: "Respingi", exact: true }).click();
  await expect(card.getByRole("button", { name: "Conferma", exact: true })).toBeDisabled();
  await card.getByRole("textbox", { name: /Perché lo respingi/ }).fill("Manca il verbale di collaudo.");
  await card.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(card).toHaveCount(0);
  const sv = await call<{ claims: { key: string; status: string }[] }>(
    req,
    "GET",
    `/api/v1/plan-items/${wp.id}/supplier`,
  );
  expect(sv.claims.find((c) => c.key === claim)?.status).toBe("rejected");
  await req.dispose();
});

test.describe("telefono (375 px)", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("le sezioni nuove restano in colonna, con pulsanti da 44 px", async ({ page, playwright, baseURL }) => {
    const { req } = await apiAs(playwright, baseURL!, "richiedente");
    const { key } = await newRequest(req, uniq("Registro dei fornitori"));
    await req.dispose();
    await login(page, "dm");
    await page.goto("/da-fare");
    await mostraTutteDaFare(page);
    const card = page.getByRole("listitem", { name: key, exact: true });
    await expect(card).toBeVisible();
    await expectNoHorizontalScroll(page);
    const box = await card.getByRole("button", { name: "Prendi in carico", exact: true }).boundingBox();
    expect(box!.height).toBeGreaterThanOrEqual(43.5);
  });
});
