// Persone e ruoli (verifica di usabilità K31, K32, K25, C30, C31, K37/L41/C40): chi si aggiunge sa che il project
// manager si sceglie nel progetto; «Chi fa cosa» e «Ruoli sugli oggetti» dicono come si guida un progetto; il catalogo
// del portale crea il campo nuovo senza uscire; cambiando organizzazione le conferme non restano e un indirizzo
// dell'altra organizzazione dice dov'è; sul telefono «+ Crea» non copre Configurazione né le decisioni di una seduta.
import { test, expect } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";

test("project manager: «Aggiungi persona», «Chi fa cosa» e «Ruoli sugli oggetti» dicono come si dà", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/configurazione/persone");
  await page.getByRole("button", { name: "Aggiungi persona" }).click();
  await expect(page.getByTestId("ruoli-nota-pm")).toContainText("Il project manager non è un ruolo qui");
  await expect(page.getByTestId("ruoli-nota-pm")).toContainText("«Editor»");
  await expect(page.getByText("Governance → Organi e sedute")).toBeVisible();

  await page.goto("/configurazione/persone?tab=compiti");
  const guida = page.getByTestId("compito-guidare-progetto");
  await expect(guida).toBeVisible();
  await expect(guida).toContainText("Guidare un progetto");
  await expect(guida).toContainText("si sceglie in ogni progetto");
  await expect(guida.getByRole("link", { name: "Vai ai progetti" })).toBeVisible();

  await page.goto("/configurazione/persone?tab=oggetti");
  await expect(page.getByTestId("ruoli-oggetto-come")).toContainText("«Persone»");
});

test("catalogo del portale: «Crea un campo nuovo» lo crea, lo collega al tipo e lo mette nel passo", async ({
  page,
  playwright,
  baseURL,
}) => {
  const sfx = `${Date.now().toString(36)}${Math.floor(Math.random() * 1e3).toString(36)}`;
  const typeKey = `domanda_${sfx}`;
  const typeName = `Domanda ${sfx}`;
  const admin = await apiAs(playwright, baseURL!, "admin");
  await call(admin.req, "POST", "/api/v1/types", {
    key: typeKey,
    name: typeName,
    from: "business_request",
    module: "strategy",
  });

  await login(page, "admin");
  await page.goto("/configurazione/portale");
  const label = uniq("Voce con campo nuovo");
  await page.getByRole("textbox", { name: "Nome della voce" }).fill(label);
  await scegli(page.getByRole("combobox", { name: "Che cosa crea" }), typeName);
  await page.getByRole("button", { name: "Aggiungi la voce" }).click();
  await expect(page.getByRole("heading", { name: label, level: 2 })).toBeVisible();

  const step1 = page.getByRole("listitem", { name: "Passo 1" });
  await step1.getByRole("button", { name: "Crea un campo nuovo" }).click();
  await page.getByTestId("campo-nuovo-nome").fill("Data di go-live");
  await scegli(page.getByTestId("campo-nuovo-tipo"), "Data");
  await page.getByLabel("Obbligatoria nel modulo").check();
  await page.getByTestId("campo-nuovo-crea").click();
  // Messaggio dopo la creazione, e il campo è già nel passo, obbligatorio.
  await expect(page.getByTestId("campo-nuovo-esito")).toContainText("«Data di go-live» creato e aggiunto al passo 1");
  await expect(step1.getByText("Data di go-live").first()).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Data di go-live: obbligatorio" })).toBeChecked();
  // Il campo esiste ed è collegato al tipo della voce.
  const campo = await call<{ types: { key?: string; type?: string }[] }>(
    admin.req,
    "GET",
    "/api/v1/fields/data_di_go_live",
  );
  expect(JSON.stringify(campo)).toContain(typeKey);
  await admin.req.dispose();
});

test("cambio di organizzazione: «Vai» per un indirizzo dell'altra e «da fare» altrove", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const titolo = uniq("Richiesta nell'altra");
  const { key } = await newRequest(admin.req, titolo);
  const slug = `altra-${Date.now().toString(36)}${Math.floor(Math.random() * 1e3).toString(36)}`;
  await createTenant(admin.req, `Altra ${slug}`, slug);
  const me = await call<{ tenants: { tenant_id: string; slug: string }[] }>(admin.req, "GET", "/api/v1/me");
  const altra = me.tenants.find((t) => t.slug === slug)!;
  await call(admin.req, "POST", "/api/v1/me/tenant", { tenant_id: altra.tenant_id });
  // Nell'altra organizzazione, il server dice che l'elemento sta in «demo» e quanto aspetta lì (solo dove è membro).
  const dove = await call<{ items: { name: string }[] }>(admin.req, "GET", `/api/v1/me/dove?key=${key}`);
  expect(dove.items.length).toBe(1);
  const fuori = await call<{ items: unknown[] }>(admin.req, "GET", "/api/v1/me/dove?key=NESSUNA-99999");
  expect(fuori.items).toHaveLength(0);
  const altrove = await call<{ items: { tenant_id: string; total: number }[] }>(
    admin.req,
    "GET",
    "/api/v1/me/da-fare-altrove",
  );
  expect(altrove.items.some((x) => x.tenant_id !== altra.tenant_id)).toBeTruthy();
  await admin.req.dispose();

  // Nel browser: l'indirizzo dell'elemento di «demo», aperto nell'altra organizzazione, offre di andarci.
  await login(page, "admin", slug);
  await page.goto(`/e/${key}`);
  const avviso = page.getByTestId("altra-organizzazione");
  await expect(avviso).toContainText(`${key} sta nell'altra tua organizzazione`);
  await avviso.getByRole("button", { name: /^Vai a/ }).click();
  await expect(page.getByRole("heading", { name: titolo, level: 1 })).toBeVisible();
});

test.describe("telefono (375 px)", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("«+ Crea» non compare in Configurazione; nella seduta le decisioni sono pulsanti in griglia", async ({
    page,
    playwright,
    baseURL,
  }) => {
    await login(page, "admin");
    await page.goto("/configurazione/persone");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("button", { name: "+ Crea" })).toHaveCount(0);
    await expectNoHorizontalScroll(page);
    await page.goto("/richieste");
    await expect(page.getByRole("button", { name: "+ Crea" })).toBeVisible();

    // Una seduta in corso, con un punto da decidere.
    const admin = await apiAs(playwright, baseURL!, "admin");
    const me = await call(admin.req, "GET", "/api/v1/me");
    const meId = me.active_tenant.member_id as string;
    const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
      name: uniq("Tavolo telefono"),
      kind: "steering",
      chair_id: meId,
      members: [{ member_id: meId }],
    });
    const req = await apiAs(playwright, baseURL!, "richiedente");
    const { key } = await newRequest(req.req, uniq("Richiesta da decidere"));
    await req.req.dispose();
    const meeting = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/meetings", {
      body_id: body.id,
      title: uniq("Seduta telefono"),
      scheduled_at: new Date(Date.now() + 86_400_000).toISOString(),
      location: "Sala B",
      propose: false,
    });
    await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting.id}/items`, { element: key });
    await call(admin.req, "POST", `/api/v1/governance/meetings/${meeting.id}/status`, { status: "held" });
    await call(admin.req, "PUT", `/api/v1/governance/meetings/${meeting.id}/attendance`, {
      attendance: [{ member_id: meId, present: true }],
    });
    await admin.req.dispose();

    await page.goto(`/governance/sedute/${meeting.id}`);
    const approva = page.getByRole("button", { name: "Approva", exact: true });
    await expect(approva).toBeVisible();
    await expect(page.getByRole("button", { name: "+ Crea" })).toHaveCount(0);
    const respingi = page.getByRole("button", { name: "Respingi", exact: true });
    const a = (await approva.boundingBox())!;
    const r = (await respingi.boundingBox())!;
    // In griglia a due colonne: stessa larghezza, niente pulsante a capo da solo con l'aspetto di testo.
    expect(Math.abs(a.width - r.width)).toBeLessThan(2);
    expect(r.width).toBeGreaterThan(100);
    await expectNoHorizontalScroll(page);
  });
});
