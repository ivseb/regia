// Revisione degli accessi: campagna su un gruppo di Regia (revoca applicata, conferma da «Le mie
// revisioni», chiusura con l'evidenza), conti di un'applicazione importati da CSV e campagna
// dell'owner, scadenza dell'accesso dalla scheda del membro.
import { expect, test } from "@playwright/test";
import { call, login, scegli } from "../fixtures";

async function newMember(page: import("@playwright/test").Page, tag: string, name: string) {
  const r = await call<{ member_id: string }>(page.request, "POST", "/api/v1/admin/members", {
    email: `${name.toLowerCase()}-${tag}@demo.test`,
    display_name: `${name} ${tag}`,
    mode: "create",
  });
  return r.member_id;
}

test("campagna su Regia: revoca, conferma dalle mie revisioni, chiusura con l'evidenza", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const me = await call<{ active_tenant: { member_id: string } }>(page.request, "GET", "/api/v1/me");
  const g = await call<{ id: string }>(page.request, "POST", "/api/v1/admin/groups", {
    name: `Consulenti ${tag}`,
    parent_id: null,
  });
  const a = await newMember(page, tag, "Primo");
  const b = await newMember(page, tag, "Secondo");
  for (const m of [a, b]) await call(page.request, "POST", `/api/v1/admin/groups/${g.id}/members`, { member_id: m });
  const c = await call<{ number: number }>(page.request, "POST", "/api/v1/access-reviews", {
    kind: "regia",
    title: `Gruppo consulenti ${tag}`,
    default_reviewer_id: me.active_tenant.member_id,
    scope: { parts: ["groups"], groups: [g.id] },
  });

  await page.goto(`/configurazione/revisioni-accessi/${c.number}`);
  await expect(page.getByRole("heading", { name: `Gruppo consulenti ${tag}`, level: 1 })).toBeVisible();
  await expect(page.getByText("Bozza", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Lancia la campagna" }).click();
  await page.getByRole("button", { name: "Lancia: fotografa le voci e avvisa i revisori" }).click();
  await expect(page.getByText("Aperta", { exact: true })).toBeVisible();

  // Revoca con il motivo: chi ha i permessi la applica subito.
  const primo = page.getByRole("listitem").filter({ hasText: `Primo ${tag}` });
  await primo.getByRole("button", { name: "Revoca" }).click();
  await primo.getByLabel("Perché revochi").fill("non lavora più con noi");
  await primo.getByRole("button", { name: "Revoca" }).click();
  await scegli(page.getByLabel("Decisione"), "Tutte le decisioni");
  await expect(
    page
      .getByRole("listitem")
      .filter({ hasText: `Primo ${tag}` })
      .getByText("Tolto in Regia"),
  ).toBeVisible();
  const groups = await call<{ items: { id: string; members: { id: string }[] }[] }>(
    page.request,
    "GET",
    "/api/v1/admin/groups",
  );
  expect(groups.items.find((x) => x.id === g.id)?.members.map((m) => m.id)).toEqual([b]);

  // Il revisore conferma l'altra voce da «Le mie revisioni».
  await page.goto("/revisioni-accessi");
  await expect(page.getByRole("heading", { name: "Le mie revisioni", level: 1 })).toBeVisible();
  const secondo = page.getByRole("listitem").filter({ hasText: `Secondo ${tag}` });
  await secondo.getByRole("button", { name: "Conferma" }).click();
  await expect(page.getByRole("listitem").filter({ hasText: `Secondo ${tag}` })).toHaveCount(0);

  // Chiusura: l'evidenza va alla conformità; l'esportazione è lo storico per l'auditor.
  await page.goto(`/configurazione/revisioni-accessi/${c.number}`);
  await page.getByRole("button", { name: "Chiudi la campagna" }).click();
  await page.getByRole("button", { name: "Chiudi e registra l'evidenza" }).click();
  await expect(page.getByText("Chiusa", { exact: true }).first()).toBeVisible();
  const closed = await call<{ evidence: { key: string }[]; evidence_note: string }>(
    page.request,
    "GET",
    `/api/v1/access-reviews/${c.number}`,
  );
  expect(closed.evidence.length + (closed.evidence_note ? 1 : 0)).toBeGreaterThan(0);
  await expect(page.getByRole("link", { name: "Esporta CSV" })).toBeVisible();
  const csv = await page.request.get(`/api/v1/access-reviews/${c.number}/export.csv`);
  expect(await csv.text()).toContain("non lavora più con noi");
});

test("accessi a un'applicazione: import da CSV e campagna dell'owner", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const code = `REV${tag}`.toUpperCase();
  await call(page.request, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome\n${code};Portale fornitori ${tag}\n`,
  });
  const apps = await call<{ items: { key: string; code: string }[] }>(
    page.request,
    "GET",
    "/api/v1/access/applications",
  );
  const app = apps.items.find((x) => x.code === code)!;

  await page.goto(`/configurazione/revisioni-accessi/applicazioni/${app.key}`);
  await expect(page.getByRole("heading", { name: `Portale fornitori ${tag}`, level: 1 })).toBeVisible();
  const csv =
    "utente;email;nome;ruoli;privilegiato\n" +
    `anna;dev@demo.test;Anna Moretti;operatore|amministratore;sì\n` +
    `ext-${tag};esterno-${tag}@altrove.test;Esterno ${tag};lettore;\n`;
  await page
    .getByLabel("File CSV")
    .setInputFiles({ name: "conti.csv", mimeType: "text/csv", buffer: Buffer.from(csv) });
  await page.getByRole("button", { name: "Importa", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "2 aggiunti" })).toBeVisible();
  await expect(
    page
      .getByRole("listitem")
      .filter({ hasText: `Esterno ${tag}` })
      .getByText("nessuna persona di Regia con questa email"),
  ).toBeVisible();

  // Nuova campagna dall'interfaccia, sull'applicazione appena importata.
  await page.goto("/configurazione/revisioni-accessi");
  await page.getByRole("button", { name: "Nuova campagna" }).click();
  await page.getByLabel(/Accessi alle applicazioni/).check();
  await page.getByLabel("Titolo").fill(`Conti portale ${tag}`);
  await page.getByLabel(new RegExp(`Portale fornitori ${tag}`)).check();
  await scegli(page.getByLabel("Alla chiusura, le voci non decise"), "Si revocano");
  await page.getByRole("button", { name: "Crea la bozza" }).click();
  await expect(page.getByRole("heading", { name: `Conti portale ${tag}`, level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Lancia la campagna" }).click();
  await page.getByRole("button", { name: "Lancia: fotografa le voci e avvisa i revisori" }).click();
  const admin = page.getByRole("listitem").filter({ hasText: `Portale fornitori ${tag} · amministratore` });
  await admin.getByRole("button", { name: "Revoca" }).click();
  await admin.getByLabel("Perché revochi").fill("basta il profilo operatore");
  await admin.getByRole("button", { name: "Revoca" }).click();
  await page.getByRole("button", { name: "Chiudi la campagna" }).click();
  await page.getByRole("button", { name: /Chiudi: le 2 voci non decise si revocano/ }).click();
  await expect(page.getByText("Chiusa", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Richiesto all'applicazione").first()).toBeVisible();

  // Storico per l'auditor: le revoche richieste.
  await page.goto(`/configurazione/revisioni-accessi/applicazioni/${app.key}`);
  await page.getByRole("button", { name: "Storico" }).click();
  await expect(page.getByText("revoca richiesta").first()).toBeVisible();
});

test("scadenza dell'accesso dalla scheda del membro", async ({ page }) => {
  await login(page, "admin");
  const tag = Date.now().toString(36);
  const id = await newMember(page, tag, "Consulente");
  await page.goto(`/configurazione/persone?tab=membri&sel=${id}`);
  await expect(page.getByText("Nessuna scadenza.")).toBeVisible();
  const d = new Date(Date.now() + 10 * 86_400_000);
  const day = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  await page.getByLabel("Data di scadenza").fill(day);
  await page.getByRole("button", { name: "Imposta", exact: true }).click();
  await expect(page.getByText(/Accesso fino al/)).toBeVisible();
  await page.goto("/configurazione/revisioni-accessi?tab=scadenze");
  await expect(page.getByRole("link", { name: `Consulente ${tag}` })).toBeVisible();
});
