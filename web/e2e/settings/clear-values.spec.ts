// I valori cancellati si svuotano davvero: prima un campo svuotato restava com'era, senza dirlo,
// perché il modulo non mandava nulla e il server leggeva il vuoto come «non cambiare». Dove il processo
// chiede il dato per una fase già raggiunta la pagina dice perché non si può togliere e che cosa fare
// (internal/engine/lifecycle/clear.go, components/Blocks.tsx).
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq } from "../fixtures";

test("richiesta: la stima cancellata si svuota; dalla Prioritizzazione la massima si cambia ma non si toglie, e la pagina dice perché", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id, key } = await newRequest(dm.req, uniq("Archivio delle fatture"));
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
    estimate_effort_days: 12,
  });
  const stime = async () =>
    (await call(dm.req, "GET", `/api/v1/elements/${id}`)).demand as {
      estimate_low_cents: number | null;
      estimate_high_cents: number | null;
      estimate_effort_days: number | null;
    };

  await login(page, "dm");
  await page.goto(`/e/${key}?tab=details`);
  const sezione = page.locator('[data-rimedio="estimate"]');
  const form = page.getByRole("form", { name: "Modifica i dati" });
  // In Valutazione nessun controllo ha ancora chiesto la stima: minima e giornate si svuotano.
  await sezione.getByRole("button", { name: "Modifica", exact: true }).click();
  await expect(form.getByTestId("serve-estimate_max")).toHaveCount(0);
  await form.getByLabel("Stima minima (€)").fill("");
  await form.getByLabel("Giorni/persona").fill("");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(sezione.getByTestId("dati-salvati")).toContainText("Salvato");
  expect(await stime()).toMatchObject({
    estimate_low_cents: null,
    estimate_high_cents: 3_000_000,
    estimate_effort_days: null,
  });

  // In Prioritizzazione la stima massima serve al processo: il modulo lo dice sotto il campo, il rifiuto
  // spiega perché e offre «Correggi la fase»; il valore resta.
  await advance(dm.req, id, "Prioritizzazione");
  await page.goto(`/e/${key}?tab=details`);
  await sezione.getByRole("button", { name: "Modifica", exact: true }).click();
  await expect(form.getByTestId("serve-estimate_max")).toContainText(
    "Serve da «Prioritizzazione» in poi: si cambia, non si svuota.",
  );
  await form.getByLabel("Stima massima (€)").fill("");
  await form.getByRole("button", { name: "Salva" }).click();
  const errore = form.getByTestId("serve-errore");
  await expect(errore).toContainText("«Stima massima» non si può svuotare.");
  await expect(errore).toContainText("questo dato serve da «Prioritizzazione» in poi");
  await expect(errore.getByRole("button", { name: /correggi la fase verso «Valutazione»/ })).toBeVisible();
  expect((await stime()).estimate_high_cents).toBe(3_000_000);
  // Cambiarla si può.
  await form.getByLabel("Stima massima (€)").fill("35.000");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(sezione.getByTestId("dati-salvati")).toContainText("Salvato");
  expect((await stime()).estimate_high_cents).toBe(3_500_000);
  await dm.req.dispose();
});

test("contratto del fornitore: preavviso e costo annuo cancellati si svuotano", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call(req, "POST", "/api/v1/ict/providers", { name: uniq("Fornitore dei backup") });
  const ref = uniq("BK");
  const c = await call(req, "POST", `/api/v1/ict/providers/${p.key}/contracts`, {
    reference: ref,
    services: "Backup gestito",
    notice_days: 60,
    annual_cost_cents: 4_800_000,
  });
  const contratto = async () =>
    (await call(req, "GET", "/api/v1/ict/contracts")).items.find((x: { id: string }) => x.id === c.id) as {
      notice_days: number | null;
      annual_cost_cents: number | null;
    };

  await login(page, "admin");
  await page.goto(`/e/${p.key}`);
  await expect(page.getByText("preavviso 60 giorni")).toBeVisible();
  await page.getByRole("button", { name: "modifica", exact: true }).click();
  await page.getByLabel("Preavviso (giorni)").fill("");
  await page.getByLabel("Costo annuo").fill("");
  await page
    .getByLabel("Preavviso (giorni)")
    .locator("xpath=ancestor::form")
    .getByRole("button", { name: /^Salva/ })
    .click();
  // Il modulo si chiude a salvataggio avvenuto: la riga torna, senza più il preavviso.
  await expect(page.getByRole("button", { name: "modifica", exact: true })).toBeVisible();
  await expect(page.getByText("preavviso 60 giorni")).toHaveCount(0);
  await expect.poll(contratto).toMatchObject({ notice_days: null, annual_cost_cents: null });
  await req.dispose();
});
