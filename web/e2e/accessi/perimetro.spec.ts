import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("dal lavoro alla versione e al consolidamento", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const version = "web-" + Date.now();
  const { plan } = await call<{ plan: { id: string } }>(
    admin.req,
    "POST",
    "/api/v1/devsecops/release-plans",
    { version, space: "WEB" },
  );
  const { key } = await call<{ key: string }>(
    admin.req,
    "POST",
    "/api/v1/work/spaces/WEB/items",
    { type: "story", title: uniq("Flusso di rinnovo"), release_plan: plan.id },
  );
  await admin.req.dispose();
  await login(page, "admin");
  await page.goto("/e/" + key);
  const link = page.getByRole("link", { name: new RegExp(version) });
  await expect(link.first()).toBeVisible();
  await link.first().click();
  await expect(page.getByText(key, { exact: true }).first()).toBeVisible();
  await page
    .getByRole("button", { name: "Modifica perimetro", exact: true })
    .click();
  await page
    .getByRole("button", { name: "Consolida perimetro", exact: true })
    .click();
  await expect(page.getByText(/Consolidato/).first()).toBeVisible();
  await page.goto("/rilasci");
  await page
    .getByRole("link", { name: "Pianificazione", exact: true })
    .click();
  await expect(page).toHaveURL(/vista=pianificazione/);
  await page
    .getByRole("searchbox", { name: "Cerca versione, nome o applicazione" })
    .fill(version);
  await expect(
    page.getByRole("article").filter({ hasText: version }),
  ).toContainText("Consolidato");
});
