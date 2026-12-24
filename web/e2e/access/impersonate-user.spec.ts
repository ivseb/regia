// Simulare un utente (docs/impersonate-user.md): chi amministra sceglie una persona leggendo chi è per Regia,
// entra nei suoi panni (menu e permessi sono i suoi), passa a un'altra, anche del portale, e torna se
// stesso con tutti i suoi poteri. Chi non amministra non ha il comando. Le schermate vanno in
// test-results/schermate/simula/ (relativo a web/).
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, scegli } from "../fixtures";

const SHOTS = "test-results/schermate/simula";

test("l'amministratore simula una persona, cambia persona e torna se stesso", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/");
  await page.getByTestId("simula-apri").click();
  const finestra = page.getByTestId("simula-finestra");
  await expect(finestra).toBeVisible();
  // L'elenco non contiene chi amministra; la ricerca trova per nome, ruolo o gruppo.
  await expect(finestra.getByTestId("simula-persona").filter({ hasText: "Admin Demo" })).toHaveCount(0);
  await finestra.getByRole("searchbox").fill("giulia sala");
  await finestra.getByTestId("simula-persona").filter({ hasText: "Giulia Sala" }).click();
  // La scheda dice chi è per Regia e da dove le arrivano i permessi, prima di entrare.
  const scheda = finestra.getByTestId("simula-scheda").filter({ visible: true });
  await expect(scheda.getByTestId("simula-profili")).toContainText("Sicurezza operativa");
  await expect(scheda).toContainText("sicurezza@demo.test");
  await expect(scheda).toContainText("Sicurezza");
  await page.screenshot({ path: `${SHOTS}/scelta-1400.png` });
  await scheda.getByTestId("simula-entra").click();

  // Dentro: la barra dice nei panni di chi si è; i permessi sono i suoi, non quelli di chi amministra.
  const barra = page.getByTestId("simula-barra");
  await expect(barra).toContainText("Giulia Sala");
  await expect(barra.getByTestId("simula-barra-profili")).toContainText("Sicurezza operativa");
  await expect(page.getByTestId("simula-apri")).toHaveCount(0);
  expect((await page.request.get("/api/v1/admin/members")).status()).toBe(403);
  const me = await (await page.request.get("/api/v1/me")).json();
  expect(me.email).toBe("sicurezza@demo.test");
  expect(me.impersonated_by.email).toBe("admin@demo.test");
  await page.screenshot({ path: `${SHOTS}/dentro-1400.png` });

  // L'identità della persona non si tocca: il token non si crea.
  expect((await page.request.post("/api/v1/me/tokens", { data: { name: "x", expires_in_days: 1 } })).status()).toBe(
    403,
  );

  // Un'azione fatta nei suoi panni (nomina un sostituto): resta a suo nome, e l'audit dirà chi c'era davvero.
  const persone = await (await page.request.get("/api/v1/members")).json();
  const altra = persone.items.find((x: { display_name: string }) => x.display_name === "Paolo Riva");
  const giorno = new Date(Date.now() + 5 * 86_400_000).toISOString().slice(0, 10);
  const creata = await page.request.post("/api/v1/me/delegations", {
    data: { to_member_id: altra.id, from: giorno, to: giorno },
  });
  expect(creata.status(), await creata.text()).toBe(201);
  const delega = (await creata.json()).delegation.id as string;

  // Sul telefono la barra resta in basso e non allarga la pagina.
  await page.setViewportSize({ width: 375, height: 800 });
  await expect(barra).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `${SHOTS}/dentro-375.png` });
  await page.setViewportSize({ width: 1400, height: 900 });

  // Cambia persona senza tornare indietro: un richiedente vede solo il portale, con la barra.
  await barra.getByTestId("simula-cambia").click();
  await page.getByTestId("simula-finestra").getByRole("searchbox").fill("luca neri");
  await page.getByTestId("simula-finestra").getByTestId("simula-persona").filter({ hasText: "Luca Neri" }).click();
  await page
    .getByTestId("simula-finestra")
    .getByTestId("simula-scheda")
    .filter({ visible: true })
    .getByTestId("simula-entra")
    .click();
  await expect(page.getByTestId("simula-barra")).toContainText("Luca Neri");
  await expect(page).toHaveURL(/\/portal/);
  await page.screenshot({ path: `${SHOTS}/portale-1400.png` });

  // Torna se stesso: amministratore come prima.
  await page.getByTestId("simula-torna").click();
  await expect(page.getByTestId("simula-barra")).toHaveCount(0);
  await expect(page.getByTestId("simula-apri")).toBeVisible();
  expect((await page.request.get("/api/v1/admin/members")).status()).toBe(200);

  // Il registro di audit dice chi c'era davvero: l'avvio è a nome di chi amministra, sulla persona simulata.
  const avvii = await (
    await page.request.get("/api/v1/audit?action=auth.impersonation.start&entity_id=" + me.active_tenant.member_id)
  ).json();
  expect(avvii.items.length).toBeGreaterThan(0);
  expect(avvii.items[0].actor_member_id).toBe(me.impersonated_by.member_id);
  await page.goto("/settings/audit?entity_id=" + me.active_tenant.member_id);
  await expect(page.getByText("Simulazione di un utente avviata").first()).toBeVisible();
  // La delega è di Giulia Sala, con la nota di chi la simulava.
  await page.goto("/settings/audit?entity_id=" + delega);
  await expect(page.getByTestId("audit-simulata-da").first()).toHaveText("simulata da Admin Demo");
  await page.screenshot({ path: `${SHOTS}/audit-1400.png` });
  await page.request.delete("/api/v1/members/" + me.active_tenant.member_id + "/delegations/" + delega);
});

test("chi non amministra non ha il comando e non può simulare", async ({ page }) => {
  await login(page, "lead");
  await page.goto("/");
  await expect(page.getByRole("navigation", { name: "Navigazione principale" })).toBeVisible();
  await expect(page.getByTestId("simula-apri")).toHaveCount(0);
  expect((await page.request.get("/api/v1/admin/impersonation/people")).status()).toBe(403);
});

test("da Persone e accessi si apre la scelta già sulla persona", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/people");
  await page.getByPlaceholder("Cerca per nome o email").fill("Irene Fabbri");
  await page.getByText("Irene Fabbri").first().click();
  await page.getByTestId("simula-da-persona").click();
  const scheda = page.getByTestId("simula-finestra").getByTestId("simula-scheda").filter({ visible: true });
  await expect(scheda).toContainText("rilasci@demo.test");
  await expect(scheda.getByTestId("simula-profili")).toContainText("Release manager");
});

test("il comando c'è anche nel menu a sole icone e sul telefono, dove la scheda si apre sotto la persona", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/");
  // Menu a sole icone: il comando sta nel pannello dell'account.
  await page.getByTestId("menu-solo-icone").click();
  await page.getByRole("button", { name: /Admin Demo/ }).click();
  await expect(page.getByTestId("simula-apri")).toBeVisible();
  await page.screenshot({ path: `${SHOTS}/menu-icone-1400.png` });
  await page.getByTestId("simula-apri").click();
  await expect(page.getByTestId("simula-finestra")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("simula-finestra")).toHaveCount(0);
  await page.getByTestId("menu-mostra-nomi").click();

  // Telefono: il comando è nel menu a scomparsa; la scheda si apre sotto la persona scelta.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.getByRole("button", { name: "Menu", exact: true }).click();
  await page.getByTestId("simula-apri").click();
  const finestra = page.getByTestId("simula-finestra");
  await finestra.getByRole("searchbox").fill("davide costa");
  await finestra.getByTestId("simula-persona").filter({ hasText: "Davide Costa" }).click();
  const scheda = finestra.getByTestId("simula-scheda").filter({ visible: true });
  await expect(scheda.getByTestId("simula-entra")).toBeVisible();
  await expect(scheda).toContainText("pmo@demo.test");
  // Chi siede in un organo ha il nome dell'organo e il suo posto, non un segnaposto.
  await expect(scheda.getByTestId("simula-profili")).toContainText("Segretario di «Comitato investimenti»");
  await expect(finestra).not.toContainText("{");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: `${SHOTS}/scelta-375.png` });
});

test("vedi come è in sola lettura anche dopo il ricaricamento", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/");
  await page.getByTestId("simula-apri").click();
  const dialog = page.getByTestId("simula-finestra");
  await dialog.getByRole("searchbox").fill("giulia sala");
  await dialog.getByTestId("simula-persona").filter({ hasText: "Giulia Sala" }).click();
  await dialog.getByTestId("simula-scheda").filter({ visible: true }).getByTestId("simula-anteprima").click();
  const bar = page.getByTestId("simula-barra");
  await expect(bar).toContainText("Giulia Sala");
  await page.reload();
  await expect(bar.getByTestId("simula-modalita")).toContainText("sola lettura");
  await expect(bar.getByTestId("simula-cambia")).toHaveCount(0);
  const deny = await page.request.post("/api/v1/me/delegations", { data: {} });
  expect(deny.status()).toBe(403);
  expect((await deny.json()).code).toBe("impersonation.read_only");
  await page.screenshot({ path: `${SHOTS}/anteprima-1400.png` });
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await bar.getByTestId("simula-torna").click();
  await expect(bar).toHaveCount(0);
  await page.getByRole("button", { name: "Menu", exact: true }).click();
  await expect(page.getByTestId("simula-apri")).toBeVisible();
  expect((await page.request.get("/api/v1/admin/members")).status()).toBe(200);
});

test("accesso a un oggetto da configurazione e dalla persona", async ({ page }) => {
  await login(page, "admin");
  const items = (await (await page.request.get("/api/v1/elements?q=tipo:business_request")).json()).items;
  const key = items.find((e: { key: string }) => !!e.key).key as string;
  await page.goto("/settings");
  const links = page.getByTestId("config-accessi");
  await expect(links.getByRole("link")).toHaveCount(5);
  await expect(links.getByRole("link", { name: "Chi può fare che cosa" })).toBeVisible();
  await page.goto("/settings/people?tab=objects");
  await expect(page).toHaveURL(/\/settings\/element-roles/);
  const panel = page.getByTestId("object-access");
  await panel.getByTestId("object-access-ref").fill(key);
  await panel.getByRole("button", { name: "Verifica accessi" }).click();
  await expect(panel.getByTestId("object-access-results")).toContainText("Firma ora");
  const channels = panel.getByTestId("object-access-channels").first();
  await channels.locator("summary").click();
  await expect(channels).toContainText("Caricare un allegato");
  await expect(channels).toContainText("Scaricare l’ultimo allegato");
  await panel.scrollIntoViewIfNeeded();
  await page.screenshot({ path: `${SHOTS}/accessi-oggetto-1400.png` });
  await page.goto("/settings/people");
  await page.getByPlaceholder("Cerca per nome o email").fill("Irene Fabbri");
  await page.getByText("Irene Fabbri").first().click();
  await panel.getByTestId("object-access-ref").fill(key);
  await panel.getByRole("button", { name: "Verifica accessi" }).click();
  await expect(panel.getByTestId("object-access-results")).toContainText("Irene Fabbri");
  await expect(panel.getByRole("article")).toHaveCount(1);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});

test("anteprima di ingresso in un gruppo locale senza cambiare la persona", async ({ page }) => {
  await login(page, "admin");
  const name = `Controllo budget ${Date.now().toString(36)}`;
  const group = await call(page.request, "POST", "/api/v1/admin/groups", { name });
  let grant = "";
  try {
    const roles = await call(page.request, "GET", "/api/v1/admin/roles");
    const role = roles.items.find((r: { key: string }) => r.key === "finance");
    grant = (await call(page.request, "POST", `/api/v1/admin/roles/${role.id}/assignments`, { group_id: group.id })).id;
    await page.goto("/settings/access");
    const panel = page.getByTestId("idp-preview");
    const query = page.waitForResponse(
      (response) =>
        response.url().includes("/api/v1/admin/members") && decodeURIComponent(response.url()).includes("Fabbri"),
    );
    await panel.getByRole("searchbox").fill("Fabbri");
    await query;
    await scegli(panel.getByRole("combobox").first(), /Irene Fabbri/);
    const target = panel.getByRole("combobox").nth(2);
    await expect(target).toBeEnabled();
    await scegli(target, { value: `local:${group.id}` });
    await panel.getByRole("button", { name: "Simula variazione" }).click();
    const result = panel.getByTestId("idp-preview-results");
    await expect(result).toContainText("Nessuna modifica salvata");
    await expect(result).toContainText("Permessi acquisiti");
    await expect(result).toContainText(name);
    await expect(result).toContainText("Incarichi sugli oggetti dopo");
    await panel.scrollIntoViewIfNeeded();
    await page.screenshot({ path: `${SHOTS}/simula-gruppo-1400.png` });
    await page.setViewportSize({ width: 375, height: 800 });
    await expectNoHorizontalScroll(page);
    const after = await call(page.request, "GET", "/api/v1/admin/groups");
    expect(after.items.find((g: { id: string }) => g.id === group.id).members).toHaveLength(0);
  } finally {
    if (grant) await call(page.request, "DELETE", `/api/v1/admin/role-assignments/${grant}`);
    await call(page.request, "DELETE", `/api/v1/admin/groups/${group.id}`);
  }
});
