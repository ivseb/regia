// «Correggi la fase»: dalla richiesta, chi amministra i processi riporta una richiesta ritirata per errore
// in una fase già attraversata, leggendo prima in frasi che cosa succede. Il processo non cambia.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, login, newRequest, uniq } from "../fixtures";

test("richiesta ritirata per errore: anteprima in frasi, motivazione obbligatoria, torna in Inviata", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const { id, key } = await newRequest(req, uniq("Ritirata per errore"));
  await advance(req, id, "Ritirata");
  const before = await call<{ versions: unknown[] }>(req, "GET", "/api/v1/processes/demand_standard");

  await login(page, "admin");
  // Il riquadro sta nel percorso intero, che si legge nella Sintesi.
  await page.goto(`/e/${key}?scheda=sintesi`);
  const box = page.getByRole("region", { name: "Correggi la fase" });
  await expect(box).toContainText("È in «Ritirata» per errore?");
  await box.getByRole("button", { name: "Correggi la fase…" }).click();
  await expect(box).toContainText("Si torna solo indietro");
  await box.getByRole("radio", { name: "Inviata" }).check();
  const preview = box.getByTestId("correggi-fase-anteprima");
  await expect(preview).toContainText(`${key} torna in «Inviata».`);
  await expect(preview).toContainText("Non scattano le regole di ingresso");
  const confirm = box.getByRole("button", { name: "Riporta in «Inviata»" });
  await expect(confirm).toBeDisabled();
  await box.getByLabel("Perché la correggi?").fill("Ritirata per errore dal richiedente");
  await expect(preview).toContainText("motivo «Ritirata per errore dal richiedente»");
  await confirm.click();
  await expect(page.getByTestId("correggi-fase-fatto")).toContainText("«Inviata»");

  const d = await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${key}`);
  expect(d.element.state).toBe("Inviata");
  const after = await call<{ versions: unknown[] }>(req, "GET", "/api/v1/processes/demand_standard");
  expect(after.versions).toHaveLength(before.versions.length);
});
