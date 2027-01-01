// Una parte approvata che chi guida il progetto vuole togliere resta nel piano, segnata, finché chi firma non decide; chi
// firma dal portale legge per nome che cosa esce.
import { expect, test } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

const SHOTS = process.env.DISCOVERY_EVIDENCE;

test("togliere una parte approvata aspetta il sì di chi firma", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const project = await call(admin.req, "POST", "/api/v1/projects", { title: uniq("Sportello"), template: "mixed" });
  await call(admin.req, "PUT", `/api/v1/elements/${project.key}/stakeholders/sponsor`, {
    member_id: await memberId(admin.req, "Luca Neri"),
    reason: "Rappresenta il business",
  });
  const part = await call(admin.req, "POST", `/api/v1/projects/${project.key}/items`, {
    kind: "work_package",
    title: "Invio delle foto",
    delivery_mode: "waterfall",
  });
  await call(admin.req, "POST", `/api/v1/projects/${project.key}/baselines`, { note: "Approvato" });

  await login(page, "admin");
  await page.goto(`/e/${part.key}?tab=details`);
  const remove = page.getByRole("button", { name: "Elimina dal piano" });
  await remove.click();
  await expect(page.getByText("resta finché non arriva il sì")).toBeVisible();
  await page.getByRole("button", { name: "Sì, elimina" }).click();
  await expect(page.getByTestId("voce-da-togliere")).toContainText("chiede di togliere questa voce");
  await expect(remove).toHaveCount(0);
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/togli-voce.png` });
  await page.goto(`/e/${project.key}?tab=plan`);
  await expect(page.getByTestId("voce-da-togliere").first()).toContainText("Da togliere, aspetta CR-");
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/togli-piano.png` });

  await login(page, "richiedente");
  await page.goto("/portal");
  await page.getByRole("link", { name: `Apri e decidi: ${project.title}` }).click();
  const scope = page.getByTestId("cr-perimetro");
  await expect(scope).toContainText("Esce dal progetto:");
  await expect(scope).toContainText("Invio delle foto");
  await expect(scope).toContainText("con il no resta com'è");
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/togli-firma.png`, fullPage: true });
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  if (SHOTS) await page.screenshot({ path: `${SHOTS}/togli-firma-375.png`, fullPage: true });
});
