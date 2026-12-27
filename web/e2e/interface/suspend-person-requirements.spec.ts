// Sospensione con passaggio di consegne, modifica
// del requisito, spazio documentale archiviato e modello con revisione, rischio
// segnalato da chi non è risk manager, elemento senza storia eliminato e team archiviato.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, memberId, newRequest, scegli, uniq, wholeCompany } from "../fixtures";

test("prima di sospendere una persona si vede cosa resta e si passa tutto a un'altra", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const email = `uscita-${Date.now().toString(36)}@demo.test`;
  const nome = uniq("Persona in uscita");
  const added = await call<{ member_id: string }>(req, "POST", "/api/v1/admin/members", {
    email,
    display_name: nome,
    member_type: "standard",
    mode: "invite",
    role_ids: [],
    group_ids: [],
  });
  const team = uniq("Team da passare");
  const tm = await call<{ id: string }>(req, "POST", "/api/v1/teams", { name: team, lead_id: added.member_id });
  const erede = await memberId(req, "Marta Ferri");

  await login(page, "admin");
  await page.goto(`/settings/people?sel=${added.member_id}`);
  const box = page.getByTestId("consegne");
  await expect(box).toContainText("Team che guida");
  await expect(box).toContainText(team);
  await scegli(box.getByLabel("Passa tutto a"), "Marta Ferri", { cerca: "Marta" });
  await box.getByTestId("consegne-passa").click();
  await expect(page.getByRole("button", { name: "Riattiva" })).toBeVisible();

  const teams = await call<{ items: { id: string; lead_id: string | null }[] }>(req, "GET", "/api/v1/teams");
  expect(teams.items.find((x) => x.id === tm.id)?.lead_id).toBe(erede);
  const h = await call<{ items: unknown[] }>(req, "GET", `/api/v1/admin/members/${added.member_id}/handover`);
  expect(h.items).toHaveLength(0);
  await req.dispose();
});

test("categoria, criterio di verifica e chi verifica di un requisito si cambiano dalla scheda", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "dm");
  const br = await newRequest(req, uniq("Richiesta con requisito"), { send: false });
  const cfg = await call<{ teams: { key: string; name: string; archived: boolean }[] }>(
    req,
    "GET",
    "/api/v1/requirement-config",
  );
  const teams = cfg.teams.filter((x) => !x.archived);
  const rv = await call<{ requirement: { key: string } }>(req, "POST", `/api/v1/elements/${br.key}/requirements`, {
    title: uniq("Accesso con MFA"),
    category: "Sicurezza",
    scope: "project",
    verifier_team: teams[0].key,
  });
  await login(page, "dm");
  await page.goto(`/e/${rv.requirement.key}`);
  await page
    .getByRole("tab", { name: "Verifica" })
    .or(page.getByRole("link", { name: "Verifica", exact: true }))
    .first()
    .click();
  await page
    .getByRole("region", { name: "Il requisito" })
    .getByRole("button", { name: "Modifica", exact: true })
    .click();
  const form = page.getByRole("form", { name: "Modifica del requisito" });
  await form.getByLabel("Categoria").fill("Identità digitale");
  await form.getByLabel("Come si verifica").fill("Prova di accesso con secondo fattore");
  // Verifica anche un'unità che finora non valutava nulla: si sceglie dall'albero, non solo tra quelle già in uso.
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const nuova = uniq("Verifica identità");
  await call(admin, "POST", "/api/v1/org/units", { name: nuova, kind: "department" });
  await admin.dispose();
  await scegli(form.getByLabel(/Team che verifica/), nuova, { cerca: nuova });
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(form).toHaveCount(0);
  // Dentro la scheda: il selettore tiene nel DOM, nascosta, la voce appena scelta.
  await expect(page.getByRole("region", { name: "Il requisito" })).toContainText(nuova);
  await expect(page.getByText("Identità digitale")).toBeVisible();
  await expect(page.getByText("Prova di accesso con secondo fattore")).toBeVisible();
  await req.dispose();
});

test("uno spazio documentale si archivia e si ripristina; il modello ha revisione e archiviazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const key = "A" + Math.random().toString(36).slice(2, 7).toUpperCase();
  const nome = uniq("Spazio da archiviare");
  await call(req, "POST", "/api/v1/kb/spaces", { key, name: nome });
  const tpl = uniq("Modello procedura");
  await call(req, "POST", `/api/v1/kb/spaces/${key}/templates`, { key: "proc_" + Date.now().toString(36), name: tpl });

  await login(page, "admin");
  await page.goto(`/documents/spaces/${key}/settings`);
  // Modello: revisione ogni 12 mesi.
  const riga = page.getByRole("listitem").filter({ hasText: tpl });
  await expect(riga).toContainText("Nessuna revisione periodica");
  await riga.getByRole("button", { name: "Modifica" }).click();
  await scegli(page.getByLabel("Revisione periodica"), "Revisione ogni 12 mesi");
  await page.getByRole("button", { name: "Salva" }).last().click();
  await expect(riga).toContainText("Revisione ogni 12 mesi");

  // Archiviazione dello spazio.
  const arch = page.getByTestId("archivia-spazio");
  await arch.getByRole("button", { name: "Archivia lo spazio" }).click();
  await arch.getByRole("button", { name: "Archivia lo spazio" }).click();
  await expect(arch).toContainText("Questo spazio è archiviato");
  await page.goto("/documents");
  await expect(page.getByRole("link", { name: new RegExp(nome) })).toHaveCount(0);
  await page.getByTestId("spazi-archiviati").locator("summary").click();
  await page
    .getByTestId("spazi-archiviati")
    .getByRole("listitem")
    .filter({ hasText: nome })
    .getByRole("link", { name: "Impostazioni" })
    .click();
  await page.getByRole("button", { name: "Ripristina lo spazio" }).click();
  await expect(page.getByTestId("archivia-spazio").getByRole("button", { name: "Archivia lo spazio" })).toBeVisible();
  await req.dispose();
});

test("chi non è risk manager segnala un rischio, senza titolare né trattamento", async ({ page }) => {
  await login(page, "arch");
  await page.goto("/risks?tab=risks");
  await page.getByRole("button", { name: "Segnala un rischio" }).click();
  const titolo = uniq("Fornitore unico del pagamento");
  await page.getByLabel("Rischio", { exact: true }).fill(titolo);
  await expect(page.getByText("Titolare, rischio residuo e trattamento li decide il risk manager.")).toBeVisible();
  await wholeCompany(page);
  await page.getByRole("button", { name: "Segnala il rischio" }).click();
  // Verifica per compiti: prima la conferma con chi lo prende in carico, poi il rischio.
  await page
    .getByTestId("rischio-segnalato")
    .getByRole("link", { name: /^Apri RIS-\d+$/ })
    .click();
  await expect(page).toHaveURL(/\/e\//);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(titolo);
});

test("un'applicazione senza storia si elimina dalla scheda; un team si archivia e si ripristina", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const app = await call<{ key: string }>(req, "POST", "/api/v1/architecture/applications", {
    name: uniq("Doppione import"),
    code: "D" + Date.now().toString(36).toUpperCase(),
  });
  const team = uniq("Team doppio");
  await call(req, "POST", "/api/v1/teams", { name: team });

  await login(page, "admin");
  await page.goto(`/e/${app.key}`);
  const del = page.getByTestId("elimina-elemento");
  await expect(del).toContainText("Non ha storia");
  await del.getByRole("button", { name: "Elimina" }).click();
  await del.getByRole("button", { name: "Elimina" }).click();
  await expect(page).not.toHaveURL(new RegExp(app.key));
  const r = await req.get(`/api/v1/elements/${app.key}`);
  expect(r.status()).toBe(404);

  await page.goto("/time/team");
  const sez = page.getByRole("region", { name: team });
  await expect(sez).toBeVisible();
  const wrap = page.locator("div").filter({ has: sez }).last();
  await wrap.getByRole("button", { name: "Archivia il team" }).click();
  await wrap.getByRole("button", { name: "Archivia il team" }).click();
  await expect(page.getByRole("region", { name: team })).toHaveCount(0);
  const arch = page.getByTestId("team-archiviati");
  await arch.locator("summary").click();
  await arch.getByRole("listitem").filter({ hasText: team }).getByRole("button", { name: "Ripristina" }).click();
  await expect(page.getByRole("region", { name: team })).toBeVisible();
  await req.dispose();
});

test("un controllo si dichiara non applicabile a un perimetro, con la motivazione, e si riapplica", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await req.post("/api/v1/grc/starters/dora", { data: { enable: true } });
  const ctl = await call<{ id: string; key: string }>(req, "POST", "/api/v1/grc/controls", {
    title: uniq("Backup cifrati"),
    text: "I backup sono cifrati.",
    requirements: [{ ref: "dora:Art. 9" }],
  });
  const me = await call<{ active_tenant: { member_id: string } }>(req, "GET", "/api/v1/me");
  await call(req, "PATCH", `/api/v1/grc/controls/${ctl.key}`, { owner_id: me.active_tenant.member_id });
  await call(req, "POST", `/api/v1/elements/${ctl.id}/transitions`, { to: "In esercizio" });

  await login(page, "admin");
  await page.goto(`/e/${ctl.key}`);
  await page
    .getByRole("tab", { name: "Conformità" })
    .or(page.getByRole("link", { name: "Conformità", exact: true }))
    .first()
    .click();
  const riga = page.getByTestId("perimetro").first();
  await expect(riga).toBeVisible();
  const n = await page.getByTestId("perimetro").count();
  await riga.getByRole("button", { name: "Non si applica qui" }).click();
  await page
    .getByLabel(/Perché il controllo non si applica/)
    .fill("Perimetro gestito dal fornitore, cifratura da contratto");
  await page.getByRole("button", { name: "Escludi questo perimetro" }).click();
  await expect(page.getByTestId("perimetro")).toHaveCount(n - 1);
  const excluded = page.getByTestId("perimetri-esclusi");
  await expect(excluded).toContainText("Perimetro gestito dal fornitore");
  await excluded.getByRole("button", { name: "Si applica di nuovo" }).click();
  await expect(page.getByTestId("perimetro")).toHaveCount(n);
  await req.dispose();
});
