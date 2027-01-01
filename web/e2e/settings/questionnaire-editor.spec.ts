// L'editor di un questionario si apre sulle sue domande, e una regola che parte da un questionario lo chiama per nome.
import { test, expect } from "@playwright/test";
import { apiAs, call, login } from "../fixtures";
import { newOrganization } from "../sdlc-regulated-helpers";

test("questionario: la scheda delle domande non è vuota", async ({ page, playwright, baseURL }) => {
  const base = await apiAs(playwright, baseURL!, "admin");
  const org = await newOrganization(base.req);
  const { req } = await apiAs(playwright, baseURL!, "admin", org.slug);
  await call(req, "POST", "/api/v1/setup/models/regulated_sdlc");

  await login(page, "admin", org.slug);
  await page.goto("/settings/assessments?tab=models&model=q_size");
  await expect(page.getByText("Il progetto dura più di sei mesi?").first()).toBeVisible();
  await expect(page.getByLabel("Nome del modello")).toHaveValue("Dimensione del progetto");

  await page.goto("/processes/project_standard?rule=reg_security");
  await expect(page.getByTestId("regola-frase-elenco").getByText("«Sicurezza del progetto»").first()).toContainText(
    "si conclude la valutazione «Dimensione del progetto»",
  );
  await req.dispose();
  await base.req.dispose();
});
