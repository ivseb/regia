// Installazione di Regia come applicazione.
import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

test("the browser finds the manifest and the profile offers the installation", async ({ page }) => {
  await login(page, "dev2");
  await page.goto("/profile");
  const href = await page.locator('link[rel="manifest"]').getAttribute("href");
  const manifest = await page.request.get(href!);
  expect(manifest.headers()["content-type"]).toBe("application/manifest+json");
  expect((await manifest.json()).start_url).toBe("/");

  // L'offerta vera dipende dal browser: qui la si simula, con la richiesta che la persona vedrebbe.
  await page.evaluate(() => {
    const offer = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
      prompt: () => {
        document.body.dataset.installAsked = "yes";
        return Promise.resolve();
      },
    });
    window.dispatchEvent(offer);
  });
  await page.getByTestId("profile-install").getByRole("button", { name: "Installa Regia" }).click();
  await expect(page.locator("body")).toHaveAttribute("data-install-asked", "yes");
  await expect(page.getByTestId("profile-install")).toHaveCount(0);
});
