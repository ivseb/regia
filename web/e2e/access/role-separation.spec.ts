// Separazione dei compiti sui ruoli d'organizzazione: con il blocco attivo l'assegnazione di due ruoli
// incompatibili alla stessa persona si ferma; chi amministra passa d'ufficio, con un motivo che resta nel registro.
import { test, expect } from "@playwright/test";
import { call, login, scegli, uniq } from "../fixtures";

test("an administrator assigns an incompatible role as administrator, with a reason", async ({ page }) => {
  const me = await login(page, "admin");
  const role = (name: string) =>
    call<{ id: string }>(page.request, "POST", "/api/v1/admin/roles", {
      name: uniq(name),
      description: "",
      permissions: ["element.read"],
    });
  const [request, approve] = [await role("Richiede spese"), await role("Approva spese")];
  await call(page.request, "PUT", `/api/v1/admin/roles/${approve.id}/incompatible`, { role_ids: [request.id] });
  const { items } = await call<{ items: { id: string; display_name: string }[] }>(
    page.request,
    "GET",
    "/api/v1/members",
  );
  const person = items.find((m) => m.id !== me.active_tenant!.member_id)!;
  await call(page.request, "POST", `/api/v1/admin/roles/${request.id}/assignments`, { member_id: person.id });
  const before = await call<{ mode: string }>(page.request, "GET", "/api/v1/admin/role-separation");
  await call(page.request, "PUT", "/api/v1/admin/role-separation", { mode: "block" });
  try {
    await page.goto(`/settings/people?tab=roles&sel=${approve.id}`);
    await scegli(page.getByRole("combobox", { name: "Persona o gruppo" }), person.display_name, {
      cerca: person.display_name,
    });
    await page.getByRole("button", { name: "Assegna", exact: true }).click();
    const override = page.getByTestId("separazione-eccezione");
    await expect(override).toBeVisible();
    await override.getByLabel("Motivo dell'eccezione").fill("Unico referente fino a gennaio");
    await override.getByRole("button", { name: "Assegna d'ufficio" }).click();
    await expect(override).toHaveCount(0);
    await expect(page.getByRole("listitem").filter({ hasText: person.display_name }).first()).toBeVisible();
  } finally {
    await call(page.request, "PUT", "/api/v1/admin/role-separation", { mode: before.mode });
  }
});
