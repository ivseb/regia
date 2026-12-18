import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { scegli, call, createTenant, expectNoHorizontalScroll, login, reteFerma } from "../fixtures";

async function sandbox(page: Page, prefix: string) {
  const tenant = prefix + "-" + randomUUID().slice(0, 12);
  const api = page.request;
  await login(page, "admin");
  await createTenant(api, tenant, tenant);
  const me = await login(page, "admin", tenant);
  expect(me.active_tenant?.tenant_id).toBe(me.tenants.find((t) => t.slug === tenant)?.tenant_id);
  const url = "/api/v1/tenant/modules";
  const initial = (await call(api, "GET", url)).items as { key: string; enabled: boolean }[];
  const save = (modules: Record<string, boolean>) => call(api, "PUT", url, { modules });
  return {
    only: (...keys: string[]) => save(Object.fromEntries(initial.map((m) => [m.key, keys.includes(m.key)]))),
    restore: () => save(Object.fromEntries(initial.map((m) => [m.key, m.enabled]))),
  };
}

test("Moduli · 25 viste isolate, pagine complementari e ripristino", async ({ page }) => {
  test.setTimeout(180_000);
  const { only, restore } = await sandbox(page, "isolamento");
  const api = page.request;
  const post = (path: string, data: unknown) => call(api, "POST", "/api/v1/" + path, data);
  await only("projects");
  const pj = await post("projects", { title: "Rinnovi", template: "mixed" });
  const plan = await call(api, "GET", "/api/v1/projects/" + pj.key + "/plan");
  const wp = await post("projects/" + pj.key + "/items", {
    kind: "work_package",
    title: "Aggiorna tariffe",
    delivery_mode: "waterfall",
    phase_id: plan.phases[0].id,
  });
  await only("knowledge");
  await post("kb/spaces", { key: "ADMOD", name: "Procedure" });
  const doc = (await post("kb/spaces/ADMOD/pages", { title: "Guida rinnovi", body: "Procedura operativa." })).page;
  const docTab = "/e/" + pj.key + "?scheda=documenti";
  const workPackage = "/e/" + wp.key;
  const paths: Record<string, string[]> = {
    discovery: ["/discovery"],
    projects: ["/progetti", docTab, "/e/" + pj.key + "?scheda=requisiti", workPackage],
    knowledge: ["/documenti", "/documenti/" + doc.key],
    work: ["/delivery/board", "/delivery/backlog"],
    demand: ["/richieste", "/richieste/nuova", "/governance"],
    devsecops: ["/devsecops", "/devsecops/vulnerabilita", "/rilasci", "/change/calendario", "/configurazione/avvio"],
    architecture: ["/architettura", "/architettura/capability"],
    testing: ["/test", "/configurazione/test"],
    grc: ["/conformita", "/rischi"],
    continuity: ["/architettura/continuita", "/configurazione/continuita"],
  };
  const faults: string[] = [];
  let current = "";
  page.on("pageerror", (err) => faults.push(current + " " + err.message));
  page.on("response", (response) => {
    const url = new URL(response.url());
    if (url.pathname.startsWith("/api/v1/") && (response.status() === 404 || response.status() >= 500))
      faults.push(current + " " + response.status() + " " + url.pathname);
  });
  async function visit(path: string) {
    current = path;
    await page.goto(path);
    await expect(page.locator("main")).toBeVisible();
    await reteFerma(page);
    const main = await page.locator("main").innerText();
    if (
      /modulo .+ spento|modulo disattivato|errore inatteso/i.test(main) ||
      !main.trim() ||
      new URL(page.url()).pathname !== path.split("?")[0]
    )
      faults.push(path + " " + main.slice(0, 120));
  }
  try {
    for (const [key, views] of Object.entries(paths)) {
      await only(key);
      for (const path of views) await visit(path);
      if (key === "discovery")
        await expect(page.getByTestId("discovery").getByRole("button", { name: /Nuova Discovery/ })).toBeVisible();
      if (key === "devsecops") await expect(page.getByTestId("passo-richiesta")).toHaveCount(0);
    }
    await only("projects", "knowledge");
    await visit(docTab);
    await only("projects", "work");
    await visit(workPackage);
    await only("projects", "work", "knowledge", "demand");
    await visit(workPackage);
    expect(JSON.stringify(await call(api, "GET", "/api/v1/projects/" + pj.key + "/plan"))).toContain(wp.key);
    expect(faults).toEqual([]);
  } finally {
    await restore();
  }
});

test("Pipeline · dal repository alla prova e alla prima ricezione con il solo DevSecOps", async ({ page }) => {
  const { only, restore } = await sandbox(page, "pipeline");
  const api = page.request;
  try {
    await only("devsecops");
    await page.goto("/configurazione/collegamenti");
    const guide = page.getByTestId("pipeline-guide");
    await guide.getByPlaceholder("org/shop").fill("demo/vendite");
    await guide.getByPlaceholder("shop-api, shop-web").fill("vendite-api, vendite-web");
    await guide.locator("summary").click();
    await guide.getByPlaceholder("prod").fill("prod-a");
    await guide.getByPlaceholder("1.0.0").fill("5.1.0");
    const code = await guide.getByTestId("pipeline-code").innerText();
    expect(code).toContain("secrets.REGIA_TOKEN");
    const bodies = Array.from(code.matchAll(/-d '([^']+)'/g), (m) => JSON.parse(m[1]));
    expect(bodies).toHaveLength(2);
    const { token } = await call(api, "POST", "/api/v1/me/tokens", { name: "Pilot", scopes: ["devsecops.write"] });
    async function send(path: string, data: unknown) {
      const r = await api.post("/api/v1/devsecops/" + path, { data, headers: { Authorization: "Bearer " + token } });
      expect(r.ok(), path + " " + r.status()).toBeTruthy();
    }
    for (const body of bodies) await send("pipeline-checks", body);
    await guide.getByRole("button", { name: "Aggiorna ricevute" }).click();
    await expect(guide.getByText(/Prova · in attesa/)).toHaveCount(0);
    await page.setViewportSize({ width: 375, height: 812 });
    await expectNoHorizontalScroll(page);
    const real = {
      service: bodies[0].service,
      format: bodies[0].format,
      commit: "a1",
      run_id: "123",
      verdict: "passed",
      at: new Date(Date.now() - 60000).toISOString(),
    };
    await send("check-runs", real);
    await send("check-runs", real);
    await page.goto("/devsecops/vulnerabilita/prepara");
    await expect(page.getByTestId("pipeline-unmapped")).toContainText("Servizi da associare · 1");
    await expectNoHorizontalScroll(page);
    const signals = async () => (await call(api, "GET", "/api/v1/devsecops/signals")).items;
    const [before] = await signals();
    expect(before.first_seen_at).toBeTruthy();
    await only("devsecops", "architecture");
    await call(api, "POST", "/api/v1/architecture/applications/import", {
      csv: "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nVT;Vendite;media;no;nessuno;Team Vendite;\n",
    });
    await call(api, "PATCH", "/api/v1/devsecops/services/" + before.service_id, { application: "VT" });
    expect(await signals()).toMatchObject([
      { service_id: before.service_id, first_seen_at: before.first_seen_at, application: "Vendite" },
    ]);
    await page.goto("/devsecops/vulnerabilita/prepara");
    await expect(page.getByTestId("cve-profile")).toContainText("Servizi 1");
    await expectNoHorizontalScroll(page);
  } finally {
    await restore();
  }
});

test("Gruppo pilota · ingresso CVE, menu, permessi, rimozione e ritorno al profilo abituale", async ({ page }) => {
  const { restore } = await sandbox(page, "gruppocve");
  const api = page.request;
  const roles = await call(api, "GET", "/api/v1/admin/roles");
  const id = roles.items.find((r: { key: string }) => r.key === "security_ops").id;
  const { id: group } = await call(api, "POST", "/api/v1/admin/groups", { name: "Sicurezza applicativa" });
  const { member_id } = await call(api, "POST", "/api/v1/admin/members", {
    email: "sicurezza-" + randomUUID().slice(0, 12) + "@demo.test",
    display_name: "Operatore sicurezza",
    mode: "create",
    member_type: "standard",
    role_ids: [id],
    group_ids: [group],
  });
  const profile = "/api/v1/tenant/cve-profile";
  const act = "/api/v1/admin/impersonation";
  const me = async () => (await call(api, "GET", "/api/v1/me")).active_tenant;
  try {
    await page.goto("/devsecops/vulnerabilita/prepara");
    const panel = page.getByTestId("cve-profile");
    await panel.getByText(/Perimetro operativo CVE/).click();
    const trigger = panel.getByRole("combobox");
    await scegli(trigger.first(), "Gruppo pilota");
    const apply = panel.getByRole("button", { name: "Applica profilo" });
    await expect(apply).toBeDisabled();
    await scegli(trigger.last(), "Sicurezza applicativa");
    await panel.getByTestId("feature-cab").check();
    await expect(panel.getByTestId("feature-changes")).toBeChecked();
    await panel.getByTestId("feature-changes").uncheck();
    await expect(panel.getByTestId("feature-cab")).not.toBeChecked();
    await apply.click();
    await expect(panel).toContainText("Profilo salvato");
    expect((await me()).cve_only).toBeFalsy();
    const faults: string[] = [];
    page.on("response", (response) => {
      const path = new URL(response.url()).pathname;
      if (path.startsWith("/api/v1/") && (response.status() === 404 || response.status() >= 500)) faults.push(path);
    });
    await call(api, "POST", act, { member_id, read_only: true });
    expect((await me()).cve_only).toBeTruthy();
    await page.goto("/rilasci");
    await expect(page).toHaveURL(/\/devsecops\/vulnerabilita/);
    await reteFerma(page);
    await expect(page.getByTestId("simula-barra")).toBeVisible();
    await expect(page.locator("a[href='/rilasci']:visible")).toHaveCount(0);
    await expect(page.locator("a[href='/progetti']:visible")).toHaveCount(0);
    await expect(page.getByTestId("apri-assistente")).toHaveCount(0);
    await page.goto("/devsecops/vulnerabilita/prepara");
    await expect(page.getByTestId("pipeline-unmapped")).toBeVisible();
    await reteFerma(page);
    expect(faults).toEqual([]);
    await call(api, "DELETE", act);
    await call(api, "PUT", profile, { scope: "group", group_id: group, features: ["releases"] });
    await call(api, "POST", act, { member_id, read_only: true });
    await page.goto("/rilasci");
    await reteFerma(page);
    await expect(page).toHaveURL(/\/rilasci/);
    await expect(page.locator("main")).toContainText("Rilasci");
    expect(faults).toEqual([]);
    await call(api, "DELETE", act);
    await call(api, "DELETE", "/api/v1/admin/groups/" + group + "/members/" + member_id);
    await call(api, "POST", act, { member_id, read_only: true });
    expect((await me()).cve_only).toBeFalsy();
  } finally {
    if ((await api.get("/api/v1/admin/roles")).status() === 403) await call(api, "DELETE", act);
    await call(api, "PUT", profile, { scope: "off" });
    await restore();
  }
});

test("Ingressi alternativi · richiesta minima e ripresa senza AI o doppioni", async ({ page }) => {
  const { only, restore } = await sandbox(page, "ingressi");
  try {
    await only("demand");
    await page.goto("/richieste/nuova");
    await page.getByTestId("request-minimal").check();
    const form = page.locator("main form").last();
    await form.locator("input[required]").first().fill("Aggiornare le quietanze");
    await form.locator("textarea").first().fill("Mostrare le imposte separate sul riepilogo di pagamento.");
    await form.locator("button.btn-primary").last().click();
    await expect(page).toHaveURL(/\/e\//);
    await only("projects");
    const start = async () => {
      await page.goto("/progetti/nuovo");
      await page.getByTestId("toggle-resume").click();
      const f = page.getByTestId("project-resume");
      await f.locator("input").first().fill("Tariffe e rinnovi annuali");
      await f.locator("input").last().fill("PMO-2026-009");
      await f.locator("textarea").fill("Revisione del calcolo dei premi approvata dalla direzione commerciale");
      await f.getByText("Verifica se il progetto esiste").click();
      return f;
    };
    const f = await start();
    await f.getByText("Crea dal riferimento").click();
    await expect(page).toHaveURL(/\/e\//);
    const key = new URL(page.url()).pathname.split("/").pop()!;
    const again = await start();
    await expect(again.getByRole("link")).toContainText(key);
    await expect(again.getByText("Crea dal riferimento")).toHaveCount(0);
    await expectNoHorizontalScroll(page);
  } finally {
    await restore();
  }
});

test("Navigazione · profili combinati, admin escluso e nessun nuovo permesso", async ({ page }) => {
  const { restore } = await sandbox(page, "menu");
  const api = page.request;
  const roles = await call(api, "GET", "/api/v1/admin/roles");
  const group = async (name: string) => (await call(api, "POST", "/api/v1/admin/groups", { name })).id;
  const a = await group("Acquisti"),
    b = await group("Qualità");
  const endpoint = "/api/v1/tenant/navigation",
    act = "/api/v1/admin/impersonation";
  const { member_id } = await call(api, "POST", "/api/v1/admin/members", {
    email: randomUUID() + "@example.org",
    display_name: "Giulia Test",
    mode: "create",
    member_type: "standard",
    role_ids: [roles.items.find((x: { key: string }) => x.key === "editor").id],
    group_ids: [a, b],
  });
  const write = (id: string, modules: string[], revision = "") =>
    call(api, "PUT", endpoint, { group_id: id, modules, revision });
  const state = async () => (await call(api, "GET", "/api/v1/me")).active_tenant;
  await page.goto("/configurazione/moduli");
  await expect(page.getByRole("link", { name: /Personalizza il menu/ })).toBeVisible();
  await expect(page.getByTestId("cve-profile")).toHaveCount(0);
  await page.goto("/configurazione/persone?tab=gruppi&sel=" + a);
  const card = page.getByTestId("group-navigation");
  await card.getByLabel("Progetti", { exact: true }).check();
  await card.getByRole("button", { name: "Salva menu" }).click();
  await expect(card).toContainText("Profilo salvato");
  const p1 = (await call(api, "GET", endpoint)).items.find((x: { group_id: string }) => x.group_id === a);
  const p2 = await write(b, ["demand", "projects"]);
  expect((await api.put(endpoint, { data: { group_id: a, modules: ["work"], revision: "" } })).status()).toBe(409);
  expect((await state()).navigation_modules).toBeUndefined();
  await call(api, "POST", act, { member_id, read_only: true });
  try {
    expect((await state()).navigation_modules).toEqual(["demand", "projects"]);
    expect((await api.get(endpoint)).status()).toBe(403);
    await page.goto("/progetti");
    await expect(page.locator("a[href='/progetti']:visible").first()).toBeVisible();
    await expect(page.locator("a[href='/documenti']:visible")).toHaveCount(0);
  } finally {
    await call(api, "DELETE", act);
  }
  await write(a, [], p1.revision);
  await write(b, [], p2.revision);
  await restore();
});
