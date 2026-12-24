import { randomUUID } from "node:crypto";
import { expect, test, type APIRequestContext } from "@playwright/test";
import { call, createTenant, login } from "../fixtures";

type Policy = { id: string; type: string; version: number; rules: Record<string, unknown> };

/** Cambia chi approva gli elementi di un tipo, come da «Chi approva». */
async function decides(req: APIRequestContext, type: string, rules: unknown[]) {
  const url = "/api/v1/approval-policies";
  const all = await call<{ items: Policy[] }>(req, "GET", url);
  const id = all.items.find((p) => p.type === type)!.id;
  const policy = await call<Policy>(req, "GET", `${url}/${id}`);
  await call(req, "PUT", `${url}/${id}`, { version: policy.version, rules: { ...policy.rules, rules } });
}

test("CAB senza Demand, stesso fascicolo nelle tre viste e piano condivisibile", async ({ page }) => {
  const slug = "cab-" + randomUUID().slice(0, 10);
  const api = "/api/v1";
  const root = api + "/devsecops/cab";
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  const me = await login(page, "admin", slug);
  const post = (url: string, data: unknown) => call(page.request, "POST", url, data);
  await post(api + "/architecture/applications", { code: "PRI", name: "Portale premi" });
  await call(page.request, "PUT", api + "/tenant/modules", { modules: { demand: false } });
  const body = await post(root + "/bodies", {
    name: "CAB polizze",
    kind: "cab",
    chair_id: me.active_tenant!.member_id,
    quorum: 1,
    members: [],
  });
  const change = await post(api + "/changes", {
    title: "Calcolo premio annuale",
    class: "Normale",
    applications: ["PRI"],
  });
  const meeting = await post(root + "/meetings", {
    body_id: body.id,
    scheduled_at: new Date().toISOString(),
    propose: false,
  });
  await post(root + "/meetings/" + meeting.id + "/items", { element: change.key });
  await post(root + "/meetings/" + meeting.id + "/status", { status: "held" });
  const unexpected: string[] = [];
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/governance/")) unexpected.push(r.url());
  });
  await page.goto("/change/cab");
  await expect(page.getByTestId("cab-desk")).toContainText(body.name);
  const held = page.getByRole("heading", { name: "Da verbalizzare", exact: true }).locator("..");
  const row = held.locator('a[href$="/' + meeting.id + '"]');
  await expect(row).toBeVisible();
  await expect(row).toContainText("Decisioni registrate · 0 su 1");
  await expect(held.getByRole("heading")).toHaveAccessibleDescription("1");
  await expect(
    page
      .getByRole("heading", { name: "Sedute da svolgere", exact: true })
      .locator("..")
      .locator('a[href$="/' + meeting.id + '"]'),
  ).toHaveCount(0);
  await page.goto("/todo");
  await page
    .getByTestId("cab-inbox")
    .getByRole("link", { name: /Calcolo premio/ })
    .click();
  const file = page.getByTestId("cab-evidence");
  await expect(file).toContainText(change.title);
  const original = await file.getAttribute("data-version");
  expect(original).toMatch(/^[a-f0-9]{64}$/);
  await file.getByRole("button", { name: "Segna come esaminato" }).click();
  await expect(file).toContainText("Ultimo riesame personale");
  await page.goto("/e/" + change.key);
  await page.getByTestId("change-cab-file").click();
  await expect(file).toHaveAttribute("data-version", original!);
  const { plan } = await post(api + "/devsecops/release-plans", {
    application: "PRI",
    environment: "prod",
    version: "2026.12.3",
    change: change.number,
    planned_for: "2026-12-17",
  });
  await page.goto("/change/cab/meetings/" + meeting.id);
  await expect(page.getByTestId("cab-role")).toContainText("Presiedi la seduta");
  await page.screenshot({ path: test.info().outputPath("cab-presidente.png") });
  await expect(file).toContainText("Aggiornamenti dal riesame");
  await expect(file).toContainText(plan.version);
  await expect(file).not.toHaveAttribute("data-version", original!);
  await page.screenshot({ path: "test-results/cab-indipendente.png", fullPage: true });
  await page.goto("/releases?view=planning");
  const search = page.getByRole("searchbox");
  await search.fill(plan.version);
  await page.getByRole("link", { name: "Contenuto e dipendenze" }).click();
  await expect(page).toHaveURL(new RegExp("plan_id=" + plan.id));
  await page.reload();
  await expect(search).toHaveValue(plan.version);
  await expect(page.getByTestId("plan-content")).toContainText("Nessun elemento collegato");
  await page.screenshot({ path: "test-results/piano-condivisibile.png", fullPage: true });
  expect(unexpected).toEqual([]);
});

test("standard dentro e fuori modello, urgenza con ratifica ancora pendente", async ({ page }) => {
  const slug = "cab-demo-" + randomUUID().slice(0, 10);
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  const admin = (await login(page, "admin", slug)).active_tenant!.member_id;
  const post = (path: string, data: unknown) => call(page.request, "POST", "/api/v1" + path, data);
  const root = "/devsecops/cab";
  await post("/architecture/applications", { name: "Gestione polizze", code: "POL" });
  await call(page.request, "PUT", "/api/v1/tenant/modules", { modules: { demand: false } });
  const body = { chair_id: admin, quorum: 1, members: [], auto_agenda: true };
  const cab = await post(root + "/bodies", { ...body, name: "CAB ordinario", kind: "cab" });
  await post(root + "/bodies", { ...body, name: "CAB ristretto", kind: "cab_emergency", ratify_offsession: true });
  const model = await post("/change-models", {
    title: "Correttivo su polizze",
    condition: "tipo_intervento: Correttivo",
  });
  // Un'organizzazione nuova non dà per scontato nessun CAB: chi lo crea dice in «Chi approva» che cosa decide.
  const sign = (body: string) => [{ approvers: [{ body }] }];
  await decides(page.request, "change_model", [{ when: {}, steps: sign("cab") }]);
  await decides(page.request, "change", [
    { when: { if: "classe_change: Emergenza" }, steps: sign("cab_emergency") },
    { when: {}, steps: [{ approvers: [{ role: "application_owner" }] }] },
  ]);
  const move = (id: string, to: string) => post("/elements/" + id + "/transitions", { to });
  await move(model.id, "In approvazione");
  const meeting = await post(root + "/meetings", { body_id: cab.id, scheduled_at: new Date().toISOString() });
  const path = root + "/meetings/" + meeting.id;
  await post(path + "/status", { status: "held" });
  await call(page.request, "PUT", "/api/v1" + path + "/attendance", {
    attendance: [{ member_id: admin, present: true }],
  });
  await post(path + "/items/" + model.key + "/decision", {
    decision: "approved",
    note: "Approvazione del modello dimostrativo in seduta",
  });
  const create = (title: string, kind: string, work: string) =>
    post("/changes", {
      title,
      class: kind,
      applications: ["POL"],
      window_start: new Date(Date.now() + 3600000).toISOString(),
      window_end: new Date(Date.now() + 7200000).toISOString(),
      fields: {
        tipo_intervento: work,
        strategia_rollback: "Ripristino della versione validata",
        ...(kind === "Standard" ? { modello_standard: model.key } : {}),
      },
    });
  const std = await create("Correttivo premio", "Standard", "Correttivo");
  const outside = await create("Nuova gestione premi", "Standard", "Evolutivo minore");
  const urgent = await create("Ripristino urgente portale polizze", "Emergenza", "Correttivo");
  const element = (key: string) => call(page.request, "GET", "/api/v1/elements/" + key);
  await move((await element(std.key)).element.id, "Autorizzato");
  const rejected = await page.request.post(
    "/api/v1/elements/" + (await element(outside.key)).element.id + "/transitions",
    { data: { to: "Autorizzato" } },
  );
  expect(rejected.status()).toBe(422);
  await move((await element(urgent.key)).element.id, "In autorizzazione");
  const requests = (await element(urgent.key)).approvals as { steps: { id: string; decision: string }[] }[];
  const pending = requests.flatMap((req) => req.steps).find((st) => st.decision === "pending");
  expect(pending).toBeTruthy();
  await post("/approvals/steps/" + pending!.id + "/decision", {
    decision: "approved",
    comment: "Intervento urgente nella finestra concordata",
  });
  await page.goto("/change/cab");
  await expect(page.getByTestId("organo-da-ratificare")).toContainText(urgent.key);
  await page.screenshot({ path: "test-results/cab-ratifica-pendente.png", fullPage: true });
});
