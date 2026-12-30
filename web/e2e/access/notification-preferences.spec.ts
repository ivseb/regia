// Preferenze delle notifiche nel profilo.
import { expect, test } from "@playwright/test";
import { expectNoHorizontalScroll, login } from "../fixtures";

test("the preferences live in the profile, by group and by single kind", async ({ page }) => {
  await login(page, "dev2");
  await page.goto("/notifications");
  await expect(page.getByRole("heading", { name: "Attività", level: 1 })).toBeVisible();
  await expect(page.getByTestId("profile-notifications")).toHaveCount(0);
  await page.getByRole("link", { name: "Preferenze", exact: true }).click();
  const section = page.getByTestId("profile-notifications");
  // Il titolo si legge: non basta che stia nella finestra, la barra fissa in alto potrebbe coprirlo.
  await expect
    .poll(() =>
      section.getByRole("heading", { name: "Notifiche" }).evaluate((h) => {
        const r = h.getBoundingClientRect();
        return h.contains(document.elementFromPoint(r.left + 4, r.top + r.height / 2));
      }),
    )
    .toBe(true);

  // Un tipo solo spento: il gruppo lo dice, e un tocco sul gruppo riaccende tutto.
  const info = section.getByTestId("notify-info");
  const group = info.getByRole("checkbox", { name: "Per conoscenza in Regia" });
  await expect(group).toBeChecked();
  await info.getByRole("button", { name: /^Per conoscenza: / }).click();
  const comments = info.getByRole("checkbox", { name: "Nuovi commenti in Regia" });
  // Un evento dal vivo può far rileggere le preferenze nello stesso momento: conta solo la risposta al salvataggio.
  const saved = () =>
    page.waitForResponse((r) => r.request().method() === "PUT" && r.url().endsWith("/me/notification-prefs") && r.ok());
  let done = saved();
  await comments.click();
  await done;
  await expect(comments).not.toBeChecked();
  await expect(group).toBeChecked({ indeterminate: true });
  await page.reload();
  await expect(group).toBeChecked({ indeterminate: true });
  done = saved();
  await group.click();
  await done;
  await expect(group).toBeChecked();

  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
});

test("a requester chooses only the notices of the portal", async ({ page }) => {
  await login(page, "richiedente");
  await page.goto("/profile#notifications");
  const section = page.getByTestId("profile-notifications");
  await expect(section.getByTestId("notify-waiting")).toBeVisible();
  await expect(section.getByTestId("notify-work")).toHaveCount(0);
});
