// Blocchi per fase dei campi (internal/engine/fields_blocchi.go, pages/Blocchi.tsx): nel processo di
// partenza, dall'Approvazione in poi la stima della richiesta è bloccata per tutti. La scheda la mostra
// con il lucchetto e il motivo; il pulsante apre «Correggi la fase» già su «Prioritizzazione»; dopo la
// correzione la stima si cambia di nuovo. La configurazione per tipo sta nella scheda del processo.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq, valoreScelto } from "./fixtures";
import { budgetApprovato } from "./budget";

test("stima bloccata dall'Approvazione: motivo, «Correggi la fase» e sblocco", async ({ page, playwright, baseURL }) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id, key } = await newRequest(dm.req, uniq("Archiviazione delle email"));
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, { estimate_low_cents: 2_000_000, estimate_high_cents: 3_000_000 });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, { version: el.element.version, fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" } });
  await advance(dm.req, id, "Approvazione");

  // Il server rifiuta, con il rimedio.
  const res = await dm.req.patch(`/api/v1/demand/requests/${id}`, { data: { estimate_high_cents: 4_000_000, reason: "x" } });
  expect(res.status()).toBe(422);
  const body = await res.json();
  expect(body.code).toBe("validation.field_locked");
  expect(body.params).toMatchObject({ remedy: "correct_phase", until: "Prioritizzazione", phase: "Approvazione" });
  await dm.req.dispose();

  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=dettagli`);
  const dati = page.locator('[data-rimedio="estimate"]');
  await expect(dati.getByText(`Bloccato: ${key} è in «Approvazione» e questo dato si modifica fino a «Prioritizzazione».`).first()).toBeVisible();
  // Nel modulo la stima non si scrive.
  await dati.getByRole("button", { name: "Modifica i dati" }).click();
  await expect(dati.getByLabel("Massimo k€")).toBeDisabled();
  await expect(dati.getByLabel("Data desiderata")).toBeEnabled();
  await dati.getByRole("button", { name: "Annulla" }).click();

  // Il rimedio apre «Correggi la fase» già sulla fase giusta.
  await dati.getByRole("button", { name: "Correggi la fase verso «Prioritizzazione»…" }).first().click();
  const box = page.getByTestId("correggi-fase");
  await expect(box.getByRole("radio", { name: "Prioritizzazione" })).toBeChecked();
  await expect(box).toContainText("Per cambiare un dato bloccato in «Approvazione»");
  await box.getByLabel("Che cosa cambi e perché?").fill("La stima va rifatta con il fornitore");
  await box.getByRole("button", { name: "Riporta in «Prioritizzazione»" }).click();
  await expect(page.getByTestId("correggi-fase-fatto")).toContainText("«Prioritizzazione»");

  // Sbloccata: la stima si cambia; poi la richiesta ripassa dall'approvazione.
  await page.goto(`/e/${key}?scheda=dettagli`);
  await expect(dati.getByRole("button", { name: "Modifica i dati" })).toBeVisible();
  await expect(dati.getByText(/^Bloccato:/)).toHaveCount(0);
  await dati.getByRole("button", { name: "Modifica i dati" }).click();
  await dati.getByLabel("Massimo k€").fill("40");
  await dati.getByLabel(/Perché cambi i dati/).fill("Preventivo aggiornato del fornitore");
  await dati.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(dati.getByText("20–40 k€")).toBeVisible();
});

test("la scheda del processo mostra «Modificabile fino a» dei dati della richiesta", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/processi/demand_standard");
  const blocchi = page.getByTestId("blocchi-tipo");
  await expect(blocchi.getByRole("heading", { name: /Modificabile fino a/ })).toBeVisible();
  await expect(blocchi.getByLabel("Stima massima")).toHaveAttribute("data-value", "Prioritizzazione");
  expect(await valoreScelto(blocchi.getByLabel("Data desiderata"))).toBe("");
});
