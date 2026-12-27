// Blocchi per fase dei campi (internal/engine/fields/fields_blocks.go, components/Blocks.tsx): nel processo di
// partenza, dall'Approvazione in poi la stima della richiesta è bloccata per tutti. La scheda la mostra
// con il lucchetto e il motivo; il pulsante apre «Correggi la fase» già su «Prioritizzazione»; dopo la
// correzione la stima si cambia di nuovo. La configurazione per tipo sta nella scheda del processo.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq, chosenValue } from "../fixtures";
import { budgetApprovato } from "../budget";

test("stima bloccata dall'Approvazione: motivo, «Correggi la fase» e sblocco", async ({
  page,
  playwright,
  baseURL,
}) => {
  const dm = await apiAs(playwright, baseURL!, "dm");
  const { id, key } = await newRequest(dm.req, uniq("Archiviazione delle email"));
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await advance(dm.req, id, "Approvazione");

  // Il server rifiuta: con l'approvazione in attesa la richiesta è in sola lettura (si ritira prima la richiesta di approvazione).
  const res = await dm.req.patch(`/api/v1/demand/requests/${id}`, {
    data: { estimate_high_cents: 4_000_000, reason: "x" },
  });
  expect(res.status()).toBe(422);
  const body = await res.json();
  expect(body.code).toBe("validation.element.in_approval");
  await dm.req.dispose();

  await login(page, "dm");
  await page.goto(`/e/${key}?tab=details`);
  const dati = page.locator('[data-rimedio="estimate"]');
  // La scheda lo dice una volta sola, in testata, e non offre nessun «Modifica».
  await expect(page.getByTestId("in-approvazione-sola-lettura")).toContainText("ritira la richiesta di approvazione");
  await expect(dati.getByRole("button", { name: "Modifica" })).toHaveCount(0);

  // «Correggi la fase», da «Altro»: l'amministratore riporta la richiesta in «Prioritizzazione».
  await page.locator("summary", { hasText: "Altro" }).click();
  await page.getByRole("menuitem", { name: /Correggi la fase/ }).click();
  const box = page.getByTestId("correggi-fase");
  await box.getByRole("radio", { name: "Prioritizzazione" }).check();
  await box.locator("textarea").fill("La stima va rifatta con il fornitore");
  await box.getByRole("button", { name: "Riporta in «Prioritizzazione»" }).click();
  await expect(page.getByTestId("correggi-fase-fatto")).toContainText("«Prioritizzazione»");

  // Sbloccata: la stima si cambia; poi la richiesta ripassa dall'approvazione.
  await page.goto(`/e/${key}?tab=details`);
  await expect(dati.getByRole("button", { name: "Modifica" })).toBeVisible();
  await expect(dati.getByText(/^Bloccato:/)).toHaveCount(0);
  await dati.getByRole("button", { name: "Modifica" }).click();
  await dati.getByLabel("Stima massima (€)").fill("40.000");
  await dati.getByLabel(/Perché cambi i dati/).fill("Preventivo aggiornato del fornitore");
  await dati.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(dati.getByText("20–40 k€")).toBeVisible();
});

test("la scheda del processo mostra «Modificabile fino a» dei dati della richiesta", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/processes/demand_standard");
  const blocchi = page.getByTestId("blocchi-tipo");
  await expect(blocchi.getByRole("heading", { name: /Modificabile fino a/ })).toBeVisible();
  await expect(blocchi.getByLabel("Stima massima")).toHaveAttribute("data-value", "Prioritizzazione");
  expect(await chosenValue(blocchi.getByLabel("Data desiderata"))).toBe("");
});
