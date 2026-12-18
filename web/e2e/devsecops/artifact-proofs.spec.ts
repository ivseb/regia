import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { call, createTenant, expectNoHorizontalScroll, login, scegli } from "../fixtures";

test("Prove per artefatto · esito API, versione e incarico dal rischio residuo", async ({ page }) => {
  test.setTimeout(120_000);
  const api = page.request;
  const me = await login(page, "admin");
  const tag = randomUUID().slice(0, 8);
  const service = { name: "prove-" + tag, repository: "example/prove-" + tag };
  const source = { service, format: "regia.devsecops/v1", version: "1.2.3" };
  const at = new Date(Date.now() - 120_000).toISOString();
  const cve = "CVE-2026-" + String(10000000 + (Number.parseInt(tag, 16) % 89999999));
  const { token } = await call(api, "POST", "/api/v1/me/tokens", { name: "prove " + tag, scopes: ["devsecops.write"] });
  async function send(path: string, body: object) {
    const r = await api.post("/api/v1/devsecops/" + path, {
      data: { ...source, ...body },
      headers: { Authorization: "Bearer " + token },
    });
    expect(r.ok(), await r.text()).toBeTruthy();
    return (await r.json()).result;
  }
  const release = await send("releases", { at, environment: "prod" });
  await send("deployments", { at, environment: "prod", source: "pipeline", external_ref: tag, status: "succeeded" });
  await send("vuln-reports", {
    scanner: "grype",
    scanned_at: at,
    vulnerabilities: [
      { id: cve, severity: "critical", package: "example", version: "1.1.0", fixed_in: "1.2.0", layer: "app" },
    ],
  });
  await page.goto("/releases/" + release.id);
  const panel = page.getByTestId("artifact-evidence");
  await panel.locator("summary").first().click();
  await panel.getByRole("button", { name: "Verifica specifica API" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Riferimento alla fonte").fill("API-" + tag);
  await dialog.getByRole("button", { name: "Esempio senza risposte" }).click();
  await dialog.getByRole("button", { name: "Registra verifica" }).click();
  await expect(panel.getByTestId("artifact-blocked")).toContainText("non indicano le risposte");
  await panel.getByRole("button", { name: "Verifica specifica API" }).click();
  await dialog.getByLabel("Riferimento alla fonte").fill("API-2-" + tag);
  await dialog.getByRole("button", { name: "Esempio completo" }).click();
  await dialog.getByRole("button", { name: "Registra verifica" }).click();
  await expect(panel.getByTestId("artifact-valid").filter({ hasText: "API-2-" + tag })).toHaveCount(1);
  await page.setViewportSize({ width: 390, height: 844 });
  await expectNoHorizontalScroll(page);
  await panel.getByTestId("artifact-exposure").getByRole("link", { name: cve }).first().click();
  const handoff = page.getByTestId("handoff").first();
  await handoff.getByRole("button", { name: "Definisci incarico" }).click();
  const { items } = await call(api, "GET", "/api/v1/members");
  const people = items.filter(
    (m: { service: boolean; member_type: string }) => !m.service && m.member_type === "standard",
  );
  const owner = people.find((m: { id: string }) => m.id === me.active_tenant!.member_id) ?? people[0];
  const backup = people.find((m: { id: string }) => m.id !== owner.id);
  await page.setViewportSize({ width: 1280, height: 840 });
  await scegli(dialog.getByRole("combobox", { name: "Titolare" }), { value: owner.id }, { cerca: owner.display_name });
  await scegli(
    dialog.getByRole("combobox", { name: "Sostituto" }),
    { value: backup.id },
    { cerca: backup.display_name },
  );
  await dialog.getByLabel("Ticket esterno").fill("INC-" + tag);
  await dialog.getByLabel("Prossima azione").fill("Confermare la finestra con il fornitore");
  await dialog.getByRole("button", { name: "Conferma incarico" }).click();
  await expect(handoff).toContainText("Confermare la finestra");
  await handoff.locator("summary").click();
  await expect(handoff).toContainText("INC-" + tag);
});

test("Recupero · replay verificato e conservato in un’organizzazione isolata", async ({ page }) => {
  test.setTimeout(90_000);
  const tenant = "receipts-" + randomUUID().slice(0, 8);
  const api = page.request;
  await login(page, "admin");
  await createTenant(api, tenant, tenant);
  const me = await login(page, "admin", tenant);
  expect(me.active_tenant?.tenant_id).toBe(me.tenants.find((t) => t.slug === tenant)?.tenant_id);
  const status = (devsecops: boolean) => call(api, "PUT", "/api/v1/tenant/modules", { modules: { devsecops } });
  const { token } = await call(api, "POST", "/api/v1/me/tokens", { name: "ricevute", scopes: ["devsecops.write"] });
  await status(true);
  async function deliver(id: string, at: string) {
    const r = await api.post("/api/v1/devsecops/check-runs", {
      data: {
        format: "regia.devsecops/v1",
        service: { name: "negozio", repository: "example/negozio" },
        commit: id,
        verdict: "passed",
        at,
      },
      headers: { Authorization: "Bearer " + token, "X-Regia-Source": "CI", "X-Regia-Event-ID": id },
    });
    expect(r.ok(), await r.text()).toBeTruthy();
  }
  await deliver("a100", new Date(Date.now() - 10000).toISOString());
  await status(false);
  await status(true);
  // L'intervallo è [inizio, ripresa). Il browser tronca i microsecondi e
  // può datare l'evento prima della pausa. Usa il confine registrato dal server.
  const [gap] = (await call(api, "GET", "/api/v1/tenant/cve-profile")).gaps;
  expect(gap.resumed_at).toBeTruthy();
  const at = gap.started_at;
  await deliver("b200", at);
  await deliver("b200", at);
  await page.goto("/devsecops/vulnerabilities/prepare");
  const panel = page.getByTestId("cve-profile");
  await panel.getByText("Confronta fonti e ricevute", { exact: true }).last().click();
  await panel.getByLabel(/Conservazione presso la fonte/).fill("30");
  await scegli(panel.getByRole("combobox", { name: /Tipo di recupero/ }), "Reinvio manuale");
  await panel.getByLabel(/ID attesi dalla fonte/).fill("non-arrivato");
  await panel.getByLabel("Riferimento alla verifica esterna").fill("R-2034");
  const save = panel.getByRole("button", { name: "Registra riconciliazione" });
  await expect(save).toBeDisabled();
  await panel.getByLabel(/ID attesi dalla fonte/).fill("b200");
  await save.click();
  await expect(save).toHaveCount(0);
  await panel.getByText("Ultime 25 verifiche di recupero").click();
  await panel.getByText("Confronta fonti e ricevute", { exact: true }).last().click();
  await expect(panel).toContainText("R-2034");
  await panel.getByText(/Ricevute uniche/).click();
  await expect(panel).toContainText("2 invii");
});
