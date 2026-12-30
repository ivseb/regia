// Sostituti per assenza (docs/development/substitutes.md): dal Profilo si nomina un sostituto, lo si vede
// nell'elenco, il sostituto è avvisato e vede chi sostituisce; una seconda nomina negli stessi giorni
// si rifiuta con un messaggio chiaro; la revoca di una sostituzione futura la cancella.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli } from "../fixtures";

/** Il giorno fra n giorni, AAAA-MM-GG nell'ora locale (come il campo data). Il browser e il server possono
 * avere fusi diversi: le date partono da dopodomani, così un giorno di scarto non cambia lo stato. */
function day(n: number): string {
  const d = new Date();
  d.setDate(d.getDate() + n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

test("profilo: nomina un sostituto, il sostituto è avvisato, la sovrapposizione si rifiuta, la revoca", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Un nuovo tentativo riparte pulito: niente sostituzioni ancora aperte di Marco.
  const marco = await apiAs(playwright, baseURL!, "dev2");
  const prima = await call<{ absences: { id: string; status: string }[] }>(marco.req, "GET", "/api/v1/me/delegations");
  for (const d of prima.absences.filter((x) => x.status !== "past"))
    await call(marco.req, "DELETE", `/api/v1/me/delegations/${d.id}`);

  await login(page, "dev2");
  await page.goto("/profile");
  const box = page.getByTestId("sostituti");
  await expect(box.getByRole("heading", { name: "Quando sei assente" })).toBeVisible();
  await expect(box.getByTestId("sostituti-assenze")).toHaveCount(0);

  await scegli(box.getByRole("combobox", { name: "Chi ti sostituisce" }), "Anna Moretti", { cerca: "Anna" });
  await box.getByLabel("Dal", { exact: true }).fill(day(2));
  await box.getByLabel("Al (compreso)").fill(day(6));
  // Si sceglie cosa passa: le sole approvazioni (scelta di partenza) o tutti gli incarichi.
  await expect(box.getByRole("radio", { name: /Solo approvazioni/ })).toBeChecked();
  await expect(box.getByRole("radio", { name: /Tutti gli incarichi/ })).not.toBeChecked();
  await expect(box.getByTestId("sostituti-ambito")).toContainText("Mai i poteri d'amministratore");
  await box.getByLabel("Nota (facoltativa)").fill("Ferie");
  await box.getByRole("button", { name: "Nomina il sostituto" }).click();
  await expect(box.getByRole("status")).toContainText("Fatto: Anna Moretti sostituisce");
  const rows = box.getByTestId("sostituti-assenze").getByRole("listitem");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("Sostituto: Anna Moretti");
  await expect(rows.first()).toContainText("in arrivo");
  await expect(rows.first()).toContainText("solo approvazioni");
  await expect(rows.first()).toContainText("«Ferie»");

  // Il sostituto ha l'avviso e vede chi sostituisce.
  const anna = await apiAs(playwright, baseURL!, "dev");
  const notes = await call<{ items: { kind: string; payload: Record<string, string> }[] }>(
    anna.req,
    "GET",
    "/api/v1/notifications",
  );
  expect(
    notes.items.some(
      (n) => n.kind === "delegation" && n.payload.event === "named" && n.payload.member === "Marco Ricci",
    ),
  ).toBeTruthy();
  const mine = await call<{ substituting: { from_name: string }[] }>(anna.req, "GET", "/api/v1/me/delegations");
  expect(mine.substituting.map((d) => d.from_name)).toContain("Marco Ricci");

  // Un secondo sostituto negli stessi giorni: rifiutato, con chi e quando.
  await scegli(box.getByRole("combobox", { name: "Chi ti sostituisce" }), "Paolo Riva", { cerca: "Paolo" });
  await box.getByLabel("Dal", { exact: true }).fill(day(4));
  await box.getByLabel("Al (compreso)").fill(day(9));
  await box.getByRole("button", { name: "Nomina il sostituto" }).click();
  await expect(box.getByRole("alert")).toContainText("Marco Ricci ha già Anna Moretti come sostituto");
  await expect(rows).toHaveCount(1);

  // Revoca: una sostituzione futura si cancella.
  await rows.first().getByRole("button", { name: "Revoca" }).click();
  await rows.first().getByRole("button", { name: "Cancella" }).click();
  await expect(box.getByTestId("sostituti-assenze")).toHaveCount(0);
  const after = await call<{ substituting: { from_name: string }[] }>(anna.req, "GET", "/api/v1/me/delegations");
  expect(after.substituting.map((d) => d.from_name)).not.toContain("Marco Ricci");
});

test("profilo da telefono: la sezione dei sostituti non scorre di lato", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "dev2");
  await page.goto("/profile");
  await expect(page.getByTestId("sostituti").getByRole("button", { name: "Nomina il sostituto" })).toBeVisible();
  await expectNoHorizontalScroll(page);
});
