import type { ElementDetail } from "../../api/elementTypes";
import type { TabKey } from "./ElementPage";

/** I tipi con i dati in una scheda propria: è quella che si apre per prima. */
const DETAILS_FIRST = [
  "risk",
  "incident",
  "ict_provider",
  "control",
  "evidence",
  "bia",
  "resilience_test",
  "test_case",
  "logical_asset",
  "capability",
  "change",
  "security_test",
];

/** I tipi del piano: senza sintesi, la sostanza è nei dettagli. */
export const PLAN_ITEM_TYPES = ["work_package", "plan_activity", "milestone"];

const ASKED_ONLY = ["requester", "business_owner"];
const REVIEWS = ["reviewer", "review_lead", "review_owner", "review_compiler", "compliance"];

type Opened = Pick<ElementDetail, "my_roles" | "demand"> & {
  element: Pick<ElementDetail["element"], "type">;
};

/**
 * La scheda con cui si apre il dettaglio quando il link non ne indica una: la decisione in attesa per chi deve decidere;
 * poi «Dettagli» per i tipi che hanno lì la sostanza; poi la scheda utile per i ruoli che chi guarda ha sull'elemento,
 * compresi quelli avuti da un gruppo; altrimenti la sintesi (richiesta e applicazione) o l'attività (con i commenti).
 * Un link a #commenti (notifiche, menzioni) apre l'attività, dove stanno i commenti.
 */
export function openingTab(d: Opened, tabs: { key: TabKey }[], decides: boolean, hash = ""): TabKey {
  const has = (k: TabKey) => tabs.some((t) => t.key === k);
  if (hash === "#commenti") return "activity";
  if (decides && has("approvals")) return "approvals";
  // Rischio, incidente, controllo, BIA, prova…: la sostanza sta in «Dettagli», non nei commenti.
  if (DETAILS_FIRST.includes(d.element.type) && has("details")) return "details";
  // Chi ha solo chiesto segue l'andamento con gli status report, ma solo quando ce n'è uno da leggere: prima la scheda è
  // vuota, e mandarcelo mentre la richiesta cambia fase gli toglierebbe da sotto gli occhi ciò che sta leggendo.
  const mine = d.my_roles;
  const askedOnly = mine.length > 0 && mine.every((r) => ASKED_ONLY.includes(r));
  if (d.element.type === "business_request" && askedOnly && d.demand?.reported && has("status")) return "status";
  if (mine.includes("compliance") && has("gate")) return "gate";
  if (REVIEWS.some((r) => mine.includes(r)) && has("requirements")) return "requirements";
  if (has("overview")) return "overview";
  if (PLAN_ITEM_TYPES.includes(d.element.type) && has("details")) return "details";
  return has("summary") ? "summary" : "activity";
}
