// Le motivazioni di una richiesta sono dell'organizzazione: si rinominano, si tolgono e si aggiungono fra i campi, e chi
// apre una richiesta sceglie fra quelle.
import { test, expect } from "@playwright/test";
import { apiAs, call, login } from "../fixtures";

const PATH = "/api/v1/demand/drivers";

test("motivazioni: rinominata, tolta e aggiunta, si ritrovano aprendo una richiesta", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const start = await call<{ items: { key: string }[] }>(admin.req, "GET", PATH);
  try {
    await login(page, "admin");
    await page.goto("/settings/fields");
    const box = page.getByTestId("motivazioni-richiesta");
    await expect(box.getByRole("textbox")).toHaveCount(start.items.length);
    await box.getByRole("textbox", { name: "Motivazione 2" }).fill("Adeguamento di legge");
    await box.getByRole("button", { name: "Aggiungi una motivazione" }).click();
    await expect(box.getByRole("button", { name: "Salva" })).toBeDisabled();
    await box.getByRole("textbox", { name: `Motivazione ${start.items.length + 1}` }).fill("Continuità del servizio");
    await box.getByRole("button", { name: "Togli Efficienza" }).click();
    await box.getByRole("button", { name: "Salva" }).click();
    await expect(box.getByRole("button", { name: "Salva" })).toHaveCount(0);

    await page.goto("/requests/new");
    const choice = page.getByRole("combobox", { name: /Motivazione/ });
    await choice.click();
    await expect(page.getByRole("option", { name: "Adeguamento di legge" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Continuità del servizio" })).toBeVisible();
    await expect(page.getByRole("option", { name: "Efficienza", exact: true })).toHaveCount(0);
  } finally {
    await call(admin.req, "PUT", PATH, { items: start.items.map((d) => ({ key: d.key })) });
    await admin.req.dispose();
  }
});
