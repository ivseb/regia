// Editor dei ruoli nella scheda (verifica di usabilità N1, G14, G34, G35): il Responsabile con «Seguo io»,
// un ruolo aggiunto, cambiato e tolto; lo sponsor che non cambia sé stesso; «Mancano ruoli obbligatori»
// che dice quali e «Assegna» che apre l'editor; la voce di menu del responsabile degli accessi e
// «Indica l'owner» che porta al team owner dell'applicazione.
import { expect, test } from "@playwright/test";
import { apiAs, apriSezione, call, login, newRequest, PASSWORD, scegli, uniq } from "../fixtures";

test("richiesta: Responsabile con «Seguo io», un ruolo aggiunto, cambiato e tolto", async ({
  page,
  playwright,
  baseURL,
}) => {
  const r = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(r.req, uniq("Rinnovo del parco stampanti"));
  await r.req.dispose();
  await login(page, "dm");
  await page.goto(`/e/${key}`);
  await apriSezione(page, "Persone e ruoli");
  const side = page.getByTestId("persone-e-ruoli");
  const owner = side.getByTestId("responsabile");
  await expect(owner).toContainText("Nessuno");
  await owner.getByRole("button", { name: "Seguo io" }).click();
  await expect(owner).toContainText("Sara Villa");

  // Un ruolo che non c'era: si sceglie dall'elenco e si assegna a una persona.
  await scegli(side.getByRole("combobox", { name: "Aggiungi un altro ruolo" }), "Referente di business");
  let form = side.getByRole("form", { name: "Chi è Referente di business?" });
  await scegli(form.getByRole("combobox", { name: "Scegli la persona per Referente di business" }), /Paolo Riva/, {
    cerca: "Paolo",
  });
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(side.getByRole("status")).toHaveText("Referente di business: fatto.");
  await expect(side).toContainText("Paolo Riva");

  // Ruolo a titolare unico: «Cambia» sostituisce, con la motivazione (chi aveva il ruolo lo perde).
  await side.getByRole("button", { name: "Cambia: Referente di business" }).click();
  form = side.getByRole("form", { name: "Chi è Referente di business?" });
  await expect(form).toContainText("Prende il posto di Paolo Riva.");
  await scegli(form.getByRole("combobox", { name: "Scegli la persona per Referente di business" }), /Elena Conti/, {
    cerca: "Elena",
  });
  await expect(form.getByRole("button", { name: "Salva" })).toBeDisabled();
  await form
    .getByRole("textbox", { name: "Perché cambi Referente di business?" })
    .fill("Paolo passa a un altro progetto");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(side).toContainText("Elena Conti");
  await expect(side).not.toContainText("Paolo Riva");

  // «Togli» chiede perché.
  await side.getByRole("button", { name: "Togli Elena Conti dal ruolo Referente di business" }).click();
  const why = side.getByRole("form", { name: "Perché togli Elena Conti dal ruolo Referente di business?" });
  await expect(why.getByRole("button", { name: "Togli" })).toBeDisabled();
  await why.getByRole("textbox").fill("Il referente lo indica la direzione");
  await why.getByRole("button", { name: "Togli" }).click();
  await expect(side.getByRole("status")).toHaveText("Elena Conti non è più Referente di business.");
  await expect(side.getByRole("button", { name: /^Togli Elena Conti/ })).toHaveCount(0);

  // La storia dice perché.
  const dm = await apiAs(playwright, baseURL!, "dm");
  const storia = await call<{ items: { kind: string; added: { reason?: string } | null }[] }>(
    dm.req,
    "GET",
    `/api/v1/elements/${key}/activity`,
  );
  await dm.req.dispose();
  expect(
    storia.items
      .filter((a) => a.kind.startsWith("stakeholder"))
      .map((a) => a.added?.reason)
      .filter(Boolean),
  ).toEqual(["Paolo passa a un altro progetto", "Il referente lo indica la direzione"]);

  // Lo sponsor vede il ruolo ma non lo cambia (sola lettura e sponsor di sé stesso).
  await page.context().clearCookies();
  await login(page, "sponsor");
  // Lo sponsor (lettore) apre la vista breve: il ruolo è in «Chi è coinvolto»; l'editor sta nella vista completa.
  await page.goto(`/e/${key}`);
  await expect(page.getByTestId("vista-breve").getByRole("region", { name: "Chi è coinvolto" })).toContainText(
    "Marta Ferri",
  );
  await page.goto(`/e/${key}?scheda=attivita`);
  await apriSezione(page, "Persone e ruoli");
  await expect(page.getByTestId("persone-e-ruoli")).toContainText("Marta Ferri");
  await expect(page.getByTestId("persone-e-ruoli").getByRole("button", { name: "Cambia: Sponsor" })).toHaveCount(0);
});

test("progetto: «Mancano ruoli obbligatori» dice quali e «Assegna» apre l'editor", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const title = uniq("Rifacimento della intranet");
  const p = await call<{ key: string }>(dm.req, "POST", "/api/v1/projects", { title });
  // Con almeno una voce la Panoramica mostra lo stato del progetto e i suoi motivi.
  await call(dm.req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Analisi",
    delivery_mode: "waterfall",
  });
  await dm.req.dispose();
  await login(page, "dm");
  await page.goto(`/e/${p.key}`);
  const semaforo = page.getByTestId("semaforo");
  await expect(semaforo).toContainText("Mancano ruoli obbligatori: Referente di business, Sponsor");

  await semaforo.getByRole("button", { name: "Assegna Referente di business" }).click();
  const side = page.getByTestId("persone-e-ruoli");
  const form = side.getByRole("form", { name: "Chi è Referente di business?" });
  await expect(form).toBeVisible();
  await scegli(form.getByRole("combobox", { name: "Scegli la persona per Referente di business" }), /Paolo Riva/, {
    cerca: "Paolo",
  });
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(semaforo).toContainText("Mancano ruoli obbligatori: Sponsor");

  // Il riquadro in cima a «Persone e ruoli» elenca ciò che manca, con «Assegna».
  await expect(side).toContainText("Manca un ruolo obbligatorio:");
  await side.getByRole("button", { name: "Assegna", exact: true }).click();
  const sp = side.getByRole("form", { name: "Chi è Sponsor?" });
  await scegli(sp.getByRole("combobox", { name: "Scegli la persona per Sponsor" }), /Marta Ferri/, { cerca: "Marta" });
  await sp.getByRole("button", { name: "Salva" }).click();
  await expect(semaforo).not.toContainText("Mancano ruoli obbligatori");
  await expect(side).not.toContainText("Manca un ruolo obbligatorio");
});

test("revisione degli accessi: voce di menu e «Indica l'owner» porta al team owner dell'applicazione", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const appName = uniq("Gestionale ferie");
  const app = await call<{ id: string; key: string }>(admin.req, "POST", "/api/v1/architecture/applications", {
    name: appName,
  });
  const roles = await call<{ items: { id: string; key: string | null }[] }>(admin.req, "GET", "/api/v1/admin/roles");
  const accessRole = roles.items.find((x) => x.key === "access_manager")!;
  const local = `accessi-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const added = await call(admin.req, "POST", "/api/v1/admin/members", {
    email: `${local}@demo.test`,
    display_name: "Responsabile accessi",
    member_type: "standard",
    mode: "invite",
    role_ids: [accessRole.id],
    group_ids: [],
  });
  await call(admin.req, "POST", `/api/v1/auth/invitations/${added.link.path.split("/").pop()}/accept`, {
    display_name: "Responsabile accessi",
    password: PASSWORD,
  });
  const teams = await call<{ items: { id: string; name: string; lead: string | null }[] }>(
    admin.req,
    "GET",
    "/api/v1/teams",
  );
  const team = teams.items.find((x) => x.lead)!;
  await admin.req.dispose();

  // Il responsabile degli accessi ha la sua voce nel menu.
  await login(page, local);
  await page.goto("/");
  await page
    .getByRole("navigation", { name: "Navigazione principale" })
    .getByRole("link", { name: "Revisione degli accessi" })
    .click();
  await expect(page.getByRole("heading", { name: "Revisione degli accessi", level: 1 })).toBeVisible();

  // «senza owner» porta alla scheda dell'applicazione, al team owner.
  await page.goto("/configurazione/revisioni-accessi?tab=applicazioni");
  const row = page.getByRole("listitem").filter({ hasText: appName });
  await expect(row).toContainText("senza owner");
  await row.getByRole("link", { name: `Indica l'owner di ${app.key}` }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${app.key}`));
  await expect(page.getByTestId("team-owner")).toContainText("Nessun team");

  // Chi modifica l'architettura sceglie il team: il responsabile del team diventa l'owner.
  await page.context().clearCookies();
  await login(page, "admin");
  await page.goto(`/e/${app.key}`);
  const owner = page.getByTestId("team-owner");
  await owner.getByRole("button", { name: "Assegna" }).click();
  await scegli(owner.getByRole("combobox", { name: "Team owner" }), team.name, { cerca: team.name });
  await expect(owner).toContainText(`responsabile: ${team.lead}`);
  await page.goto("/configurazione/revisioni-accessi?tab=applicazioni");
  await expect(page.getByRole("listitem").filter({ hasText: appName })).toContainText(`owner: ${team.lead}`);
});
