// Un'organizzazione nuova con un catalogo piccolo e completo: due asset logici, un'applicazione in comune, una senza
// asset, collegamenti, una tecnologia scaduta e un servizio esterno. Serve alla mappa, agli elenchi e alla pagina
// dell'applicazione.
import type { PlaywrightWorkerArgs } from "@playwright/test";
import { apiAs, call, createTenant } from "../fixtures";

export type Seeded = { tenant: string; ids: Record<string, string>; keys: Record<string, string> };

export async function seedCatalog(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string,
  prefix: string,
  name: string,
): Promise<Seeded> {
  const ids: Record<string, string> = {};
  const keys: Record<string, string> = {};
  const { req: platform } = await apiAs(playwright, baseURL, "admin");
  const tenant = `${prefix}-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(platform, name + " " + tenant, tenant);
  await platform.dispose();
  const { req } = await apiAs(playwright, baseURL, "admin", tenant);
  await call(req, "PUT", "/api/v1/tenant/modules", { modules: { architecture: true, devsecops: true } });
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv:
      "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
      "GS;Gestore sinistri;critica;si;personal;Sinistri;Sinistri\n" +
      "PER;Portale dei periti;media;no;personal;Sinistri;Sinistri\n" +
      "WEB;Portale web clienti;alta;no;personal;Canali;Canali digitali\n" +
      "APP;App per i clienti;alta;no;personal;Canali;Canali digitali\n" +
      "DOC;Archivio dei documenti;alta;no;personal;;Sinistri\n" +
      "DWH;Reportistica direzionale;bassa;no;none;Dati;\n",
  });
  const apps = await call<{ items: { id: string; key: string; code: string }[] }>(
    req,
    "GET",
    "/api/v1/architecture/applications",
  );
  for (const a of apps.items) [ids[a.code], keys[a.code]] = [a.id, a.key];
  const assets = await call<{ items: { id: string; key: string; name: string }[] }>(
    req,
    "GET",
    "/api/v1/architecture/assets",
  );
  const digital = assets.items.find((a) => a.name === "Canali digitali")!;
  keys.CANALI = digital.key;
  await call(req, "POST", `/api/v1/architecture/assets/${digital.id}/components`, {
    application_id: ids.DOC,
    relation: "composed_of",
  });
  await call(req, "PATCH", `/api/v1/architecture/applications/${ids.GS}`, {
    description: "Apre, segue e chiude le pratiche di sinistro. La usano i liquidatori e le agenzie.",
  });
  const java = await call<{ id: string }>(req, "POST", "/api/v1/architecture/technologies", {
    name: "Java",
    version: "8",
    end_of_support: "2025-11-30",
  });
  await call(req, "PUT", `/api/v1/architecture/applications/${ids.GS}/technologies`, { technology_ids: [java.id] });
  for (const [source, target] of [
    ["WEB", "GS"],
    ["APP", "WEB"],
    ["GS", "DOC"],
    ["DWH", "GS"],
  ])
    await call(req, "POST", "/api/v1/architecture/relations", {
      type: "calls_api",
      source: ids[source],
      target: ids[target],
      attrs: target === "GS" ? { criticality: "medium", classification: "personal" } : {},
    });
  const sms = await call<{ id: string }>(req, "POST", "/api/v1/external-services", {
    name: "Invio degli SMS",
    way: "call",
  });
  await call(req, "PUT", `/api/v1/external-services/${sms.id}/uses/${ids.WEB}`);
  await req.dispose();
  return { tenant, ids, keys };
}
