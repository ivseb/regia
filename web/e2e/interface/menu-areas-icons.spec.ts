// Menu di sinistra: aree chiuse per chi non le usa (ricordate per persona) e menu a sole icone.
// Nessuna voce sparisce: cambia solo come si mostrano.
import { expect, test } from "@playwright/test";
import { login } from "../fixtures";

const NAV = "Navigazione principale";

test("le aree che non riguardano i ruoli partono chiuse, si aprono con un clic e la scelta resta", async ({ page }) => {
  await login(page, "rischi");
  const profilo = await page.request.get("/api/v1/me/profile").then((r) => r.json());
  expect(profilo.profiles).not.toContain("demand_manager");
  await page.goto("/risks");
  const nav = page.getByRole("navigation", { name: NAV });
  const demand = nav.getByRole("button", { name: "Demand", exact: true });
  await expect(demand).toHaveAttribute("aria-expanded", "false");
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toBeHidden();
  // L'area della pagina aperta resta aperta, e «Personale» riguarda tutti.
  await expect(nav.getByRole("link", { name: "Rischi e conformità", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(
    nav.locator("#menu-sezione-budget-star").getByRole("link", { name: "Da fare", exact: true }),
  ).toBeVisible();

  await demand.click();
  await expect(demand).toHaveAttribute("aria-expanded", "true");
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toBeVisible();
  await page.reload();
  await expect(nav.getByRole("button", { name: "Demand", exact: true })).toHaveAttribute("aria-expanded", "true");

  // Un'area chiusa a mano tiene in vista i contatori delle sue voci.
  await page.goto("/control-room");
  const personale = nav.getByRole("button", { name: "Personale", exact: true });
  const conti = await nav.locator("#menu-sezione-budget-star .nav-conta").allInnerTexts();
  await personale.click();
  await expect(personale).toHaveAttribute("aria-expanded", "false");
  if (conti.length) await expect(nav.getByTestId("menu-conti-area").first()).toContainText(conti[0].trim());
});

test("il menu a sole icone tiene tutte le aree, con il nome al passaggio e da tastiera, e si ricorda", async ({
  page,
}) => {
  await login(page, "admin");
  await page.goto("/todo");
  const nav = page.getByRole("navigation", { name: NAV });
  // Un'area aperta con un collegamento suo (DevSecOps) ha sia la testata sia l'elenco: si contano le icone, una per area.
  await expect(nav.getByRole("link", { name: "Configurazione", exact: true })).toBeVisible();
  const prima = await nav.locator(".ichip").count();
  expect(prima).toBeGreaterThan(5);
  await nav.getByTestId("menu-solo-icone").click();
  await expect(nav).toHaveAttribute("data-compatto", "true");
  expect((await nav.boundingBox())!.width).toBeLessThanOrEqual(64);
  // Ogni area è un'icona con il suo nome.
  for (const name of ["Personale", "Demand", "Delivery", "Progetti", "Configurazione"]) {
    await expect(
      nav.getByRole(name === "Personale" || name === "Demand" || name === "Delivery" ? "button" : "link", {
        name,
        exact: true,
      }),
    ).toBeVisible();
  }
  expect(await nav.locator(".nav-icona .ichip").count()).toBeGreaterThanOrEqual(prima);

  // Al passaggio del mouse il pannello mostra il nome dell'area e le sue voci.
  await nav.getByRole("button", { name: "Demand", exact: true }).hover();
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toBeVisible();
  await page.mouse.move(800, 400);
  await expect(nav.getByRole("link", { name: "Richieste", exact: true })).toHaveCount(0);

  // Da tastiera: il fuoco sull'icona apre il pannello, Tab entra nelle voci, Esc lo chiude.
  const delivery = nav.getByRole("button", { name: "Delivery", exact: true });
  await delivery.focus();
  await expect(delivery).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Tab");
  await expect(page.locator(":focus")).toHaveText(/Board dei team/);
  await page.keyboard.press("Escape");
  await expect(delivery).toBeFocused();
  await expect(delivery).toHaveAttribute("aria-expanded", "false");

  // Dal pannello si naviga.
  await nav.getByRole("button", { name: "Demand", exact: true }).hover();
  await nav.getByRole("link", { name: "Portafoglio", exact: true }).click();
  await expect(page).toHaveURL(/\/control-room/);

  // La scelta si ricorda; sul telefono il menu resta quello di sempre.
  await page.reload();
  await expect(nav).toHaveAttribute("data-compatto", "true");
  const menu = page.locator("#menu-principale");
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(menu).not.toHaveAttribute("data-compatto", "true");
  await page.getByRole("button", { name: "Menu", exact: true }).click();
  await expect(
    menu.locator("#menu-sezione-budget-star").getByRole("link", { name: "Da fare", exact: true }),
  ).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(menu).toHaveAttribute("data-compatto", "true");
  await page.getByTestId("menu-mostra-nomi").click();
  await expect(menu).not.toHaveAttribute("data-compatto", "true");
  await expect(
    menu.locator("#menu-sezione-budget-star").getByRole("link", { name: "Da fare", exact: true }),
  ).toBeVisible();
});
