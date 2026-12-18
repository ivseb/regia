// Un filtro scritto a mano nell'indirizzo che non vale (unità che non c'è, data storta, sprint
// inventato) non deve lasciare la pagina vuota con il solo errore: si toglie e la pagina riparte.
import { test, expect } from "@playwright/test";
import { login } from "../fixtures";

const CASI: [string, RegExp][] = [
  ["/control-room?periodo=xxx", /\/control-room$/],
  ["/control-room?unita=xxx", /\/control-room$/],
  ["/dashboard?unit=xxx", /\/dashboard$/],
  ["/dashboard?driver=xxx", /\/dashboard$/],
  ["/dashboard?from=xxx", /\/dashboard$/],
  ["/time?settimana=xxx", /\/time$/],
  ["/time?persona=xxx", /\/time$/],
];

test("i filtri non validi nell'indirizzo si tolgono e la pagina resta in piedi", async ({ page }) => {
  await login(page, "admin");
  for (const [url, dopo] of CASI) {
    await page.goto(url);
    await expect(page, url).toHaveURL(dopo);
    await expect(page.getByRole("alert"), url).toHaveCount(0);
    await expect(page.locator("main h1").first(), url).toBeVisible();
  }
  // La board tiene il team scelto e lascia cadere solo lo sprint che non esiste.
  await page.goto("/delivery/board?sprint=xxx");
  await expect(page).not.toHaveURL(/sprint=/);
  await expect(page.getByRole("alert")).toHaveCount(0);
});
