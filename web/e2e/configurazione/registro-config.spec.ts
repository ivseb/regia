// Registro delle modifiche di configurazione (docs/registro-modifiche.md): il registro dice «Processo
// modificato» e non il codice, si filtra per area, e la pagina di un processo mostra il riquadro «Ultime
// modifiche qui» a chi può modificarlo (il link al registro solo a chi può leggerlo).
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("registro con frasi, filtro per area e riquadro «Ultime modifiche qui»", async ({ page, playwright, baseURL }) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const proc = await call<{ type: string }>(adm.req, "GET", "/api/v1/processes/demand_standard");
  const nome = uniq("Processo registrato");
  const key = nome.toLowerCase().replace(/[^a-z0-9]+/g, "_");
  await call(adm.req, "POST", "/api/v1/processes", { key, name: nome, type: proc.type, copy_from: "demand_standard" });
  const gruppo = uniq("Gruppo del registro");
  await call(adm.req, "POST", "/api/v1/admin/groups", { name: gruppo });
  const lead = await apiAs(playwright, baseURL!, "lead");
  const owners: string[] = [];
  try {
    await call(adm.req, "PATCH", `/api/v1/processes/${key}`, { description: uniq("Descrizione") });

    // Il registro: frase al posto del codice, poi il filtro per area toglie gli eventi di un'altra area.
    await login(page, "admin");
    await page.goto("/configurazione/audit");
    const righe = page.locator("ol > li");
    await expect(righe.filter({ hasText: "Processo modificato" }).first()).toBeVisible();
    await expect(righe.filter({ hasText: "Nuovo gruppo" }).first()).toBeVisible();
    await scegli(page.getByRole("combobox", { name: "Area" }), "Processi");
    await page.getByRole("button", { name: "Filtra" }).click();
    await expect(righe.filter({ hasText: "Processo modificato" }).first()).toBeVisible();
    await expect(righe.filter({ hasText: "Nuovo gruppo" })).toHaveCount(0);
    // Nessuna riga resta con il solo codice: ogni azione del filtro ha la sua frase.
    await expect(righe.filter({ hasText: /^#\d+.*\bprocess\.[a-z_.]+$/ })).toHaveCount(0);

    // Il riquadro nella pagina del processo, per l'amministratore: con il link al registro.
    await page.goto(`/processi/${key}`);
    const riquadro = page.getByTestId("ultime-modifiche");
    await expect(riquadro).toContainText("Ultime modifiche qui");
    await expect(riquadro).toContainText("Processo modificato");
    await expect(riquadro.getByRole("link", { name: "Vedi tutto nel registro" })).toBeVisible();
    await riquadro.getByRole("button", { name: "dettagli" }).first().click();
    await expect(riquadro.locator("pre").first()).toBeVisible();

    // Una modifica nuova compare dopo il ricaricamento.
    await call(adm.req, "PATCH", `/api/v1/processes/${key}`, { description: uniq("Seconda descrizione") });
    await page.reload();
    await expect(page.getByTestId("ultime-modifiche").getByText("Processo modificato")).toHaveCount(2);

    // Il responsabile del processo (senza audit.read) vede il riquadro, senza il link al registro.
    const r = await call<{ id: string }>(adm.req, "POST", "/api/v1/config-owners", {
      area: "processes",
      kind: "process",
      key,
      member_id: (
        await call<{ items: { id: string; display_name: string }[] }>(adm.req, "GET", "/api/v1/admin/members?q=lead")
      ).items[0].id,
    });
    owners.push(r.id);
    await login(page, "lead");
    await page.goto(`/processi/${key}`);
    await expect(page.getByTestId("ultime-modifiche")).toContainText("Processo modificato");
    await expect(
      page.getByTestId("ultime-modifiche").getByRole("link", { name: "Vedi tutto nel registro" }),
    ).toHaveCount(0);

    // Sul telefono niente scorrimento orizzontale.
    await page.setViewportSize({ width: 375, height: 800 });
    await page.reload();
    await expect(page.getByTestId("ultime-modifiche")).toBeVisible();
    await expectNoHorizontalScroll(page);
    await page.setViewportSize({ width: 1400, height: 900 });
  } finally {
    for (const id of owners) await adm.req.delete(`/api/v1/config-owners/${id}`);
    void lead;
  }
});
