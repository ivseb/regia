// /devsecops/metriche: cambiare l'ambito non rompe la pagina. Prima, scelto «Applicazione» (o team,
// asset, servizio) senza un soggetto, il server rispondeva «elemento non trovato» e spariva tutto.
import { test, expect } from "@playwright/test";
import { login, scegli } from "../fixtures";

test("cambiando l'ambito la pagina resta in piedi: apre il primo soggetto o dice che non ce ne sono", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/devsecops/metriche");
  await expect(page.getByRole("heading", { name: "Metriche di consegna" })).toBeVisible();
  const ambito = page.getByRole("combobox", { name: "Ambito", exact: true });
  for (const voce of ["Applicazione", "Team", "Asset", "Servizio"]) {
    await scegli(ambito, voce);
    await expect(page).toHaveURL(/ambito=/);
    await expect(page.getByText(/Errore/)).toHaveCount(0);
    // O ci sono le metriche del primo soggetto, o la pagina dice che l'ambito è vuoto.
    await expect(
      page
        .getByRole("region", { name: "In sintesi" })
        .or(page.getByTestId("metriche-ambito-vuoto"))
        .or(page.getByText(/metriche non sono ancora state calcolate/i))
        .first(),
    ).toBeVisible();
    // E regge al ricaricamento con lo stesso indirizzo.
    await page.reload();
    await expect(page.getByRole("heading", { name: "Metriche di consegna" })).toBeVisible();
    await expect(page.getByText(/Errore/)).toHaveCount(0);
  }
  await scegli(ambito, "Organizzazione");
  await expect(page.getByText(/Errore/)).toHaveCount(0);
});
