// Chi non può muovere una richiesta legge in testata il passaggio che la porta avanti e chi lo fa; gli altri si aprono.
import { test, expect } from "@playwright/test";
import { apiAs, login, newRequest, uniq } from "../fixtures";

test("chi non può muovere la richiesta legge solo il passaggio in avanti e chi lo fa", async ({
  page,
  playwright,
  baseURL,
}) => {
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { key } = await newRequest(rq.req, uniq("Archivio delle deleghe"));
  await rq.req.dispose();

  await login(page, "dev");
  await page.goto(`/e/${key}`);
  const reserved = page.getByTestId("passaggi-riservati");
  await expect(reserved.getByRole("listitem")).toHaveCount(1);
  await expect(reserved.getByRole("listitem")).toContainText("Prendi in carico: spetta a");
  await reserved.locator("summary").click();
  expect(await reserved.getByRole("listitem").count()).toBeGreaterThan(1);
  await expect(reserved).toContainText(/spetta a .*spetta a /s);
});
