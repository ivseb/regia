import type { Browser, Page } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { call, createTenant, login } from "../fixtures";
import { addPerson } from "../sdlc-regulated-helpers";

/** Una Discovery vuota di `dm`, con `lead` che modifica e `pmo` che legge. */
export async function newNotebook(page: Page, title = "Come deve evolvere Regia") {
  const api = page.request;
  const slug = "quaderno-" + randomUUID().slice(0, 8);
  await login(page, "admin");
  await createTenant(api, "Assicurazioni · Quaderno", slug);
  const tenant = (await login(page, "admin", slug)).active_tenant!.tenant_id;
  await call(api, "PUT", "/api/v1/tenant/modules", { modules: { discovery: true } });
  const members: Record<string, string> = {};
  for (const [who, name, role] of [
    ["dm", "Anna Neri", "editor"],
    ["lead", "Bruno Galli", "editor"],
    ["pmo", "Carla Riva", "viewer"],
  ])
    members[who] = await addPerson(api, `${who}@demo.test`, name, [role]);
  await login(page, "dm", slug);
  const text = "Decidere entro aprile che cosa chiedere per Regia.";
  const { id } = await call(api, "POST", "/api/v1/discovery", { action: "create", tenant, title, text });
  const send = (action: string, body: object) =>
    call(api, "POST", "/api/v1/discovery/" + id, { action, tenant, ...body });
  await send("invite", { rev: 1, member: members.lead, access: "edit", reason: "Raccoglie i requisiti" });
  await send("invite", { rev: 2, member: members.pmo, access: "read", reason: "Segue i lavori" });
  return { id: id as string, slug, tenant, members, send, path: "/discovery?id=" + id };
}

/** Una seconda persona, con la sua sessione, sulla stessa Discovery. */
export async function openAs(browser: Browser, who: string, slug: string, path: string) {
  const context = await browser.newContext({
    locale: "it-IT",
    timezoneId: "Europe/Rome",
    viewport: { width: 1400, height: 900 },
  });
  const page = await context.newPage();
  await login(page, who, slug);
  await page.goto(path);
  return page;
}

/** Accende il fornitore AI simulato per l'organizzazione e torna alla sessione di `dm`. */
export async function turnOnAi(page: Page, slug: string) {
  const api = page.request;
  await login(page, "admin", slug);
  const provider = await call(api, "POST", "/api/v1/ai/providers", { kind: "fake", name: "Modello di prova" });
  await call(api, "PUT", "/api/v1/ai/settings", {
    enabled: true,
    deep: { provider_id: provider.id, model: "fake-deep" },
  });
  await login(page, "dm", slug);
}

export async function turnOffAi(page: Page, slug: string) {
  await login(page, "admin", slug);
  await call(page.request, "PUT", "/api/v1/ai/settings", { enabled: false });
  await login(page, "dm", slug);
}
