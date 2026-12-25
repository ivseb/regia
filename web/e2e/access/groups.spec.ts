// Gruppi: ruoli spiegati e proposti, persone che arrivano da un reparto, importazione da file, prova dei gruppi
// dell'accesso aziendale.
import { expect, test, type Page } from "@playwright/test";
import { call, login } from "../fixtures";

const groups = async (page: Page) =>
  (
    await call<{
      items: {
        id: string;
        name: string;
        members: { name: string }[];
        roles: { name: string; assignment_id: string }[];
      }[];
    }>(page.request, "GET", "/api/v1/admin/groups")
  ).items;

test("i ruoli del gruppo si leggono dove si scelgono, e quelli proposti si aggiungono uno per uno", async ({
  page,
}) => {
  await login(page, "admin");
  const known = (await groups(page)).find((g) => g.name === "Risk management");
  const id =
    known?.id ??
    (await call<{ id: string }>(page.request, "POST", "/api/v1/admin/groups", { name: "Risk management" })).id;
  // Si riparte da un gruppo senza ruoli anche quando la prova si ripete sulla stessa istanza.
  for (const r of known?.roles ?? [])
    await call(page.request, "DELETE", `/api/v1/admin/role-assignments/${r.assignment_id}`);
  await page.goto(`/settings/people?tab=groups&sel=${id}`);
  const can = page.getByRole("region", { name: "Che cosa può fare chi è nel gruppo" });
  await expect(can.getByText("Il gruppo non ha ruoli: chi ci entra non riceve nessun permesso.")).toBeVisible();
  await expect(can.getByText("Valuta e tratta i rischi", { exact: false })).toBeVisible();
  await can.getByRole("button", { name: "Aggiungi il ruolo «Risk manager»" }).click();
  await expect(can.getByRole("button", { name: "Togli il ruolo «Risk manager»" })).toBeVisible();
  await expect(can.getByRole("button", { name: "Aggiungi il ruolo «Lettore»" })).toBeVisible();
  await expect(can.getByText("Il gruppo non ha ruoli", { exact: false })).toHaveCount(0);
  await can.getByRole("button", { name: "Altro ruolo" }).click();
  await expect(can.getByRole("combobox", { name: "Ruolo" })).toBeVisible();
});

test("un gruppo può prendere le persone da un reparto, vedendo prima chi entra e chi esce", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const people = (
    await call<{ items: { id: string; display_name: string; status: string; member_type: string }[] }>(
      page.request,
      "GET",
      "/api/v1/admin/members",
    )
  ).items.filter((m) => m.status === "active" && m.member_type === "standard");
  const [inUnit, byHand] = people;
  const unit = await call<{ id: string }>(page.request, "POST", "/api/v1/org/units", {
    name: `Reparto prove ${tag}`,
    kind: "department",
  });
  await call(page.request, "PUT", `/api/v1/org/units/${unit.id}/members/${inUnit.id}`, { role: "member" });
  const name = `Chi prova ${tag}`;
  const group = await call<{ id: string }>(page.request, "POST", "/api/v1/admin/groups", { name });
  await call(page.request, "POST", `/api/v1/admin/groups/${group.id}/members`, { member_id: byHand.id });

  await page.goto(`/settings/people?tab=groups&sel=${group.id}`);
  const from = page.getByRole("region", { name: "Da dove arrivano le persone" });
  await from.getByRole("radio", { name: "Sono le persone di un reparto" }).check();
  await from.getByRole("combobox", { name: "Reparto" }).click();
  await page.keyboard.type(tag);
  await page
    .getByRole("option", { name: `Reparto prove ${tag}`, exact: false })
    .first()
    .click();
  await expect(from.getByText(`Entrano: ${inUnit.display_name}.`)).toBeVisible();
  await expect(from.getByText(`Escono: ${byHand.display_name}.`)).toBeVisible();
  await from.getByRole("button", { name: "Usa questo reparto" }).click();
  await expect(from.getByText(`Chi è nel reparto «Reparto prove ${tag}» è anche qui.`, { exact: false })).toBeVisible();
  await expect(from.getByRole("listitem")).toHaveText([inUnit.display_name]);
  await expect(from.getByRole("button", { name: "togli" })).toHaveCount(0);
  const row = page.getByRole("listitem").filter({ hasText: name });
  await expect(row.getByText(`Dal reparto Reparto prove ${tag}`)).toBeVisible();
  await expect(row.getByText("Nessun ruolo")).toBeVisible();

  await from.getByRole("button", { name: "Scollega" }).click();
  await expect(from.getByRole("radio", { name: "Le scelgo a mano" })).toBeChecked();
  await expect(from.getByRole("listitem")).toHaveText([new RegExp(inUnit.display_name)]);
});

test("i gruppi si importano da un file: anteprima, errori spiegati, conferma", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  await page.goto("/settings/people?tab=groups");
  await page.getByRole("link", { name: "Importa da un file" }).click();
  await expect(page).toHaveURL(/what=groups/);
  const pick = (text: string) =>
    page
      .getByLabel("File CSV dei gruppi")
      .setInputFiles({ name: "gruppi.csv", mimeType: "text/csv", buffer: Buffer.from(text) });
  const head = "gruppo;ruoli;gruppo aziendale;reparto\n";
  await pick(`${head}Prove ${tag};Astronauta;;\n`);
  await expect(page.getByText("Non c'è un ruolo che si chiama «Astronauta».")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Importa / })).toHaveCount(0);

  await pick(`${head}Prove ${tag};Editor, Tester;regia-prove-${tag};\nLettura ${tag};Lettore;;\n`);
  await expect(page.getByText("Questa è un'anteprima: non è ancora cambiato niente.")).toBeVisible();
  await expect(page.getByText(`Ruoli: Editor, Tester · Dal gruppo aziendale regia-prove-${tag}`)).toBeVisible();
  expect((await groups(page)).some((g) => g.name.includes(tag))).toBe(false);
  await page.getByRole("button", { name: "Importa 2 gruppi" }).click();
  await expect(page.getByText("Gruppi importati.")).toBeVisible();
  await page.getByRole("link", { name: "Apri i gruppi" }).click();
  const row = page.getByRole("listitem").filter({ hasText: `Prove ${tag}` });
  await expect(row.getByText("(in attesa)")).toBeVisible();
});

test("la prova dell'accesso aziendale propone il campo giusto", async ({ page }) => {
  await login(page, "admin");
  // L'istanza di prova non ha un accesso aziendale: la risposta della prova si finge, il resto è vero.
  const real = await call<{ settings: object }>(page.request, "GET", "/api/v1/admin/idp");
  await page.route("**/api/v1/admin/idp", (route) =>
    route.fulfill({ json: { ...real, oidc: { enabled: true, name: "Rubrica" }, scim_active: false } }),
  );
  await page.route("**/api/v1/admin/idp/test", (route) =>
    route.fulfill({
      json: {
        test: {
          at: new Date().toISOString(),
          problem: "",
          account: "anna@demo.test",
          claim: "groups",
          separator: "",
          status: "unreadable",
          groups: [],
          candidates: [
            { path: "groups[].id", separator: "", values: ["7", "9"] },
            { path: "groups[].name", separator: "", values: ["regia-pmo", "regia-rischi"] },
          ],
        },
      },
    }),
  );
  await page.goto("/settings/access?tab=identity");
  const trial = page.getByTestId("identity-trial");
  await expect(trial.getByText("Regia non riesce a leggerlo come elenco di gruppi", { exact: false })).toBeVisible();
  await trial.getByRole("button", { name: "Usa il campo groups[].name" }).click();
  await expect(page.getByLabel("Campo dei gruppi")).toHaveValue("groups[].name");
  await expect(trial.getByText("scelto: ora premi Salva")).toBeVisible();
  const saved = page.waitForRequest((r) => r.method() === "PUT" && r.url().endsWith("/admin/idp/settings"));
  await page.route("**/api/v1/admin/idp/settings", (route) => route.fulfill({ status: 204 }));
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  expect((await saved).postDataJSON()).toMatchObject({ groups_claim: "groups[].name", groups_separator: "" });
});
