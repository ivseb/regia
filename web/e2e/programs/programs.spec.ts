import { test, expect } from "@playwright/test";
import { scegli, apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";
import type { Settings } from "../../src/api/programsApi";

test("program configuration previews membership before publishing", async ({ page }) => {
  const me = await login(page, "admin");
  await page.goto("/settings/programs");
  const name = uniq("Digital");
  await page.getByLabel("Nome del programma").fill(name);
  await scegli(page.getByRole("combobox", { name: "Responsabile", exact: true }), {
    value: me.active_tenant!.member_id,
  });
  await page.getByRole("button", { name: "Controlla gli accessi" }).click();
  await expect(page.getByText("Dopo la modifica", { exact: false })).toBeVisible();
  const config = await call<Settings>(page.request, "GET", "/api/v1/org/programs/configuration");
  expect(config.programs.some((a) => a.name === name)).toBeFalsy();
  await expectNoHorizontalScroll(page);
});

test("business tracks a defect and attaches evidence from a phone", async ({ page, playwright, baseURL }) => {
  const me = await login(page, "richiedente");
  const { req, me: admin } = await apiAs(playwright, baseURL!, "admin");
  const path = "/api/v1/org/programs/configuration";
  const config = await call<Settings>(req, "GET", path);
  const team = config.teams.find((t) => t.ready)!;
  const app = config.applications[0];
  const name = uniq("Canali");
  const { id: areaId } = await call<{ id: string }>(req, "POST", path, {
    name,
    mode: "restricted",
    owner: admin.active_tenant!.member_id,
    reason: "Configurazione",
    assignments: [{ member: me.active_tenant!.member_id, duty: "business" }],
    applications: [{ id: app.id, team: team.id }],
  });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/portal");
  await page.getByRole("link", { name: "I miei programmi e le anomalie" }).click();
  await page.getByRole("button", { name: "Segnala un’anomalia" }).click();
  // L'area è implicita solo se la persona può segnalare anomalie in una sola area.
  const application = page.getByRole("combobox", { name: "Applicazione", exact: true });
  await expect(application).toBeVisible();
  const program = page.getByRole("combobox", { name: "Programma", exact: true });
  if (await program.isVisible()) await scegli(program, { value: areaId });
  await scegli(application, { value: app.id });
  await scegli(page.getByRole("combobox", { name: "Dove è successo", exact: true }), { value: "production" });
  const title = uniq("Pagamento");
  for (const [field, value] of [
    ["Titolo", title],
    ["Che cosa è successo", "Errore"],
    ["Che cosa ti aspettavi", "Conferma"],
    ["Chi è coinvolto", "Clienti"],
    ["Entro quando", "Oggi"],
  ]) {
    await page.getByLabel(field).fill(value);
  }
  await scegli(page.getByRole("combobox", { name: "Gravità", exact: true }), { value: "high" });
  await expectNoHorizontalScroll(page);
  await page.getByRole("button", { name: "Invia segnalazione" }).click();
  await expect(page.getByText(title)).toBeVisible();
  await expect(page.getByText("Apri nel backlog")).toHaveCount(0);
  await scegli(page.getByRole("combobox", { name: "Prossima azione", exact: true }), { value: "attach" });
  await page
    .getByLabel("File condiviso")
    .setInputFiles({ name: "riscontro.txt", mimeType: "text/plain", buffer: Buffer.from("Test") });
  await page.getByRole("button", { name: "Allega una prova" }).click();
  await expect(page.getByRole("link", { name: "riscontro.txt" })).toBeVisible();
  const bugs = await call<{ id: string; headline: string; ref: string }[]>(req, "GET", "/api/v1/work/defects");
  const { id, ref } = bugs.find((x) => x.headline === title)!;
  const other = config.teams.find((t) => t.ready && t.id !== team.id)!;
  const spaces = await call<{ items: { key: string; team: string }[] }>(req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s) => s.team === other.name)!.key;
  const headers = { "X-Regia-Reason": "Verifica dello smistamento" };
  const moved = await req.post("/api/v1/work/elements/" + ref + "/move", { headers, data: { space } });
  expect(moved.ok(), await moved.text()).toBeTruthy();
  const next = await moved.json();
  expect(next.key).not.toEqual(ref);
  for (const [i, action] of ["analysis", "fixing", "ready", "available"].entries()) {
    const response = await req.post("/api/v1/work/defects/" + id + "/updates", {
      headers,
      data: {
        reason: "Prova di distribuzione",
        action,
        revision: i + 2,
        message: "Correzione",
        version: "2.0",
        environment: "UAT",
      },
    });
    expect(response.ok(), await response.text()).toBeTruthy();
  }
  await req.dispose();
  await page.reload();
  await page.getByText(title).click();
  await expect(page.getByText(next.key, { exact: false })).toBeVisible();
  const evidence = page.getByRole("link", { name: "riscontro.txt" });
  await expect(evidence).toBeVisible();
  expect(await (await page.request.get((await evidence.getAttribute("href"))!)).text()).toBe("Test");
  await scegli(page.getByRole("combobox", { name: "Prossima azione", exact: true }), { value: "verified" });
  await page.getByRole("button", { name: "Conferma la soluzione" }).click();
  await expect(page.getByText(title)).toHaveCount(0);
  await expectNoHorizontalScroll(page);
});

test("assigned members open work programs from their daily tasks", async ({ page }) => {
  const me = await login(page, "admin");
  const name = uniq("Mobile");
  const { id } = await call<{ id: string }>(page.request, "POST", "/api/v1/org/programs/configuration", {
    name,
    mode: "restricted",
    owner: me.active_tenant!.member_id,
    reason: "Configurazione",
  });
  const title = uniq("Progetto collegato");
  const unrelated = uniq("Progetto esterno");
  const { key } = await call<{ key: string }>(page.request, "POST", "/api/v1/projects", { title, template: "mixed" });
  await call(page.request, "POST", "/api/v1/projects", { title: unrelated, template: "mixed" });
  await call(page.request, "POST", "/api/v1/org/programs/items", {
    ref: key,
    program: id,
    reason: "Prova di visibilità",
  });
  await page.goto("/projects");
  await expect(page.getByText(unrelated, { exact: false }).first()).toBeVisible();
  await scegli(page.getByRole("combobox", { name: "Mostra il lavoro di" }), { value: id });
  await expect(page.getByText(unrelated, { exact: false })).toHaveCount(0);
  await expect(page.getByText(title, { exact: false }).first()).toBeVisible();
  await page.goto("/todo");
  await page.getByRole("link", { name: "I miei programmi e le anomalie" }).click();
  await expect(page.getByRole("heading", { name: "Programmi", exact: true })).toBeVisible();
  await expect(page.getByText(title, { exact: false }).first()).toBeVisible();
  await expect(page.getByText(unrelated, { exact: false })).toHaveCount(0);
});

test("business prepares and submits an assigned acceptance test on mobile", async ({ page, playwright, baseURL }) => {
  const me = await login(page, "richiedente");
  const { req, me: admin } = await apiAs(playwright, baseURL!, "admin");
  const path = "/api/v1/org/programs";
  const config = await call<Settings>(req, "GET", path + "/configuration");
  const member = me.active_tenant!.member_id;
  const team = config.teams.find((t) => t.ready)!;
  const app = config.applications[0];
  const { id } = await call<{ id: string }>(req, "POST", path + "/configuration", {
    name: uniq("Tablet"),
    owner: admin.active_tenant!.member_id,
    mode: "restricted",
    reason: "Configurazione",
    assignments: [{ member, duty: "business" }],
    applications: [{ id: app.id, team: team.id, planner: member }],
  });
  const { key } = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Portale"),
    template: "mixed",
  });
  await call(req, "POST", path + "/items", {
    ref: key,
    program: id,
    headline: "Portale clienti",
    summary: "Ricevute",
    reason: "Collaudo",
  });
  await req.dispose();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/portal/programs");
  const title = uniq("Ricevuta");
  await page.getByLabel("Cosa vuoi provare?").fill(title);
  await page.getByLabel("Versione", { exact: true }).fill("2.0");
  await page.getByLabel("Ambiente", { exact: true }).fill("UAT");
  await scegli(page.getByRole("combobox", { name: "Chi esegue la prova" }), { value: member });
  await page.getByLabel(/Cosa deve fare chi prova/).fill("Aprire");
  await page.getByLabel(/Risultato atteso/).fill("Documento leggibile");
  await expectNoHorizontalScroll(page);
  await page.getByRole("button", { name: "Assegna le prove" }).click();
  await page.getByRole("button", { name: new RegExp(title) }).click();
  await page.getByRole("button", { name: "Superato", exact: true }).click();
  await page.getByRole("button", { name: "Concludi la prova" }).click();
  await page.getByRole("button", { name: "Chiedi la firma" }).click();
  await expect(page.getByText("In attesa di firma", { exact: true })).toBeVisible();
  await expectNoHorizontalScroll(page);
});
