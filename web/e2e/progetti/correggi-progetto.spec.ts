// Tornare indietro (seconda ondata di correzioni di usabilità, G3 e F9): «Avvia l'esecuzione» di un
// progetto chiede conferma e dice cosa succede; se l'avvio è stato un errore, «Correggi la fase» (dal menu
// «Altro») riporta il progetto In pianificazione, con la motivazione e l'anteprima in frasi. Sospeso,
// «Riprendi» dice dove torna: alla fase da cui era stato sospeso.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("progetto avviato per errore: conferma dell'avvio, correzione da «Altro», ripresa dalla fase giusta", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const prj = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Avviato per errore"),
    template: "mixed",
  });

  await login(page, "admin");
  await page.goto(`/e/${prj.key}`);
  await page.getByRole("button", { name: "Avvia l'esecuzione" }).click();
  const conferma = page.getByTestId("conferma-passaggio");
  await expect(conferma).toContainText("il lavoro parte");
  await expect(conferma).toContainText("Correggi la fase");
  await conferma.getByRole("button", { name: "Annulla" }).click();
  await expect(conferma).toHaveCount(0);
  await expect(page.getByText("Stato del progetto: In pianificazione")).toBeVisible();
  await page.getByRole("button", { name: "Avvia l'esecuzione" }).click();
  await page.getByRole("button", { name: "Conferma «Avvia l'esecuzione»" }).click();
  await expect(page.getByText("Stato del progetto: In esecuzione")).toBeVisible();

  // L'avvio era un errore: «Altro» → «Correggi la fase…».
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByRole("menuitem", { name: "Correggi la fase…" }).click();
  const box = page.getByRole("region", { name: "Correggi la fase" });
  await expect(box).toContainText("un avvio fatto troppo presto");
  await expect(box.getByRole("radio", { name: "In pianificazione" })).toBeChecked();
  const preview = box.getByTestId("correggi-fase-anteprima");
  await expect(preview).toContainText(`${prj.key} torna in «In pianificazione».`);
  await expect(preview).toContainText("Il lavoro fatto nel frattempo resta");
  const riporta = box.getByRole("button", { name: "Riporta in «In pianificazione»" });
  await expect(riporta).toBeDisabled();
  await box.getByLabel("Perché la correggi?").fill("Avviato prima che il budget fosse approvato");
  await riporta.click();
  await expect(page.getByTestId("correggi-fase-fatto")).toContainText("«In pianificazione»");
  await expect(page.getByText("Stato del progetto: In pianificazione")).toBeVisible();
  const d = await call<{ element: { state: string } }>(req, "GET", `/api/v1/elements/${prj.key}`);
  expect(d.element.state).toBe("In pianificazione");

  // Sospeso da In pianificazione, «Riprendi» torna lì (non In esecuzione) e lo dice sul pulsante.
  // «Sospendi» sta in «Altro»: non è un pulsante in testata.
  await expect(page.getByRole("button", { name: "Sospendi" })).toHaveCount(0);
  await page.getByLabel("Altro: altre azioni").click();
  await page.getByRole("menuitem", { name: /^Sospendi/ }).click();
  await page.getByLabel("Motivazione per «Sospendi»").fill("In attesa del budget");
  await page.getByRole("button", { name: "Conferma", exact: true }).click();
  await expect(page.getByText("Stato del progetto: Sospeso")).toBeVisible();
  await expect(page.getByRole("button", { name: "Riprendi il lavoro · In pianificazione" })).toBeVisible();
  await req.dispose();
});
