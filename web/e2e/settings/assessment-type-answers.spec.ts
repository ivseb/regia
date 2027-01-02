// Un tipo di valutazione si crea dal nome, lo compila anche un ruolo creato dall'organizzazione, e una risposta sì o no
// diventa un dato dell'elemento senza scrivere valori a mano.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, scegli } from "../fixtures";

test.setTimeout(45_000);

test("una risposta sì o no diventa un dato del progetto", async ({ page, playwright, baseURL }) => {
  const { req: admin } = await apiAs(playwright, baseURL!, "admin");
  const sfx = Math.random().toString(36).slice(2, 7);
  const field = async (key: string, name: string, extra: object) => {
    await call(admin, "POST", "/api/v1/fields", { key, name, ...extra });
    await call(admin, "PUT", `/api/v1/fields/${key}/types/project`, {});
  };
  await field(`study_${sfx}`, `Serve lo studio ${sfx}`, { data_type: "boolean" });
  await field(`depth_${sfx}`, `Profondità ${sfx}`, {
    data_type: "enum",
    options: [{ name: "Completa" }, { name: "Ridotta" }],
  });
  const role = `Coordinatore ${sfx}`;
  await call(admin, "POST", "/api/v1/admin/stakeholder-roles", { key: `coord_${sfx}`, name: role });
  const team = `Studi ${sfx}`;
  await call(admin, "POST", "/api/v1/org/units", { name: team, kind: "department" });

  await login(page, "admin");
  // Il questionario nuovo nasce dal nome, senza inventare una chiave.
  await page.goto("/settings/assessments?tab=models");
  await page.getByLabel("Nome del nuovo questionario").fill(`Studio ${sfx}`);
  await page.getByRole("link", { name: "Crea", exact: true }).click();
  await expect(page.getByLabel("Nome del modello")).toHaveValue(`Studio ${sfx}`);
  const tpl = `studio_${sfx}`;
  await call(admin, "PUT", `/api/v1/review-config/templates/${tpl}/draft`, {
    definition: {
      name: `Studio ${sfx}`,
      sections: [
        {
          key: "g",
          title: "Generale",
          questions: [
            { key: "large", label: "Riguarda molte persone?", type: "yes_no", required: true },
            { key: "needed", label: "Serve lo studio?", type: "yes_no", required: true },
          ],
        },
      ],
    },
  });
  await call(admin, "POST", `/api/v1/review-config/templates/${tpl}/publish`, {});

  await page.goto("/settings/assessments?tab=types");
  await page.getByRole("button", { name: "Nuovo tipo di valutazione" }).click();
  const form = page.locator("form").last();
  await expect(form.getByLabel("Chiave")).toHaveCount(0);
  await form.getByLabel("Nome", { exact: true }).fill(`Studio ${sfx}`);
  await scegli(form.getByRole("combobox", { name: /Chi valuta/ }), team, { cerca: team });
  await scegli(form.getByRole("combobox", { name: "Ambito" }), "Intero progetto");
  await scegli(form.getByRole("combobox", { name: "Modello di questionario" }), new RegExp(`Studio ${sfx}`));
  await form.getByRole("button", { name: "+ Aggiungi un ruolo" }).click();
  await scegli(form.getByRole("combobox", { name: "Ruolo 1" }), role);

  // Il dato sì/no prende la risposta così com'è; la scelta ha una riga per ogni risposta possibile.
  const add = form.getByRole("button", { name: "Aggiungi un campo da scrivere" });
  await add.click();
  await scegli(form.getByRole("combobox", { name: "Campo da scrivere (voce 1)" }), `Serve lo studio ${sfx}`);
  await scegli(form.getByRole("combobox", { name: "Che cosa scrivere (voce 1)" }), /Serve lo studio\?/);
  await add.click();
  await scegli(form.getByRole("combobox", { name: "Campo da scrivere (voce 2)" }), `Profondità ${sfx}`);
  await scegli(form.getByRole("combobox", { name: "Che cosa scrivere (voce 2)" }), /Riguarda molte persone\?/);
  const second = form.getByTestId("uscite");
  await expect(second).toContainText("Se la risposta è «Sì», scrivi");
  await scegli(second.getByRole("combobox", { name: /Sì/ }), "Completa");
  await scegli(second.getByRole("combobox", { name: /No$/ }), "Ridotta");
  await form.getByRole("button", { name: "Salva" }).click();
  await expect(page.locator(`#review-type-studio_${sfx}`)).toContainText(`compilano: ${role}`);

  const saved = (await call(admin, "GET", "/api/v1/review-config")).types.find(
    (x: { key: string }) => x.key === `studio_${sfx}`,
  );
  expect(saved.owner_roles).toEqual([`coord_${sfx}`]);
  expect(saved.output_fields).toEqual([
    { source: "answer:needed", field: `study_${sfx}` },
    { source: "answer:large", field: `depth_${sfx}`, map: { true: "Completa", false: "Ridotta" } },
  ]);
  await admin.dispose();
});
