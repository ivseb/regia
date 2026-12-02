// Il rimedio di un controllo bloccante (verifica di usabilità, G4; internal/engine/rimedio.go): accanto a
// «serve uno sponsor…», «prima compila…», «impatti ancora da stimare» un pulsante porta dove si rimedia.
//
// Per i rimedi sulla stessa pagina (stima, campi, ruoli) il pulsante manda l'evento «regia:rimedio» con
// { kind, target } e porta in vista l'elemento marcato data-rimedio="<kind>" (o "<kind>:<target>"): chi
// mostra la stima, i campi o le persone lo ascolta e apre il suo editor.
import { useNavigate } from "@tanstack/react-router";
import { lookup } from "../i18n/core";
import { useT } from "../i18n/react";
import { roleName } from "./ElementSections";

export type Remedy = { kind: string; target?: string; label?: string };
export type RemedyEvent = CustomEvent<Remedy>;
export const REMEDY_EVENT = "regia:rimedio";

/** Testo del pulsante: quello del processo, o uno predefinito per tipo di rimedio. */
export function remedyLabel(r: Remedy, t: ReturnType<typeof useT>): string {
  if (r.label) return r.label;
  switch (r.kind) {
    case "estimate":
      return t("rimedio.estimate");
    case "roles":
      return t("rimedio.roles", { role: r.target ? roleName(r.target) : "" }).trim();
    case "field":
      return t("rimedio.field");
    case "tab":
      return t("rimedio.tab", { tab: (r.target && lookup(`rimedio.tabName.${r.target}`)) || r.target || "" });
    case "budget":
      return t("rimedio.budget");
    default:
      return t("rimedio.open");
  }
}

/** Scheda in cui si rimedia (per i rimedi della pagina della richiesta). */
export function remedyTab(r: Remedy | undefined | null, gateKey?: string): string | undefined {
  if (r?.kind === "tab") return r.target;
  if (r?.kind === "estimate" || r?.kind === "field") return "dettagli";
  if (!r && (gateKey === "campi" || gateKey === "campi_esito")) return "dettagli";
  return undefined;
}

// Il rimedio annunciato mentre la scheda giusta non è ancora disegnata: chi compare dopo lo raccoglie
// (takeRemedy) entro pochi secondi.
let pending: { r: Remedy; at: number } | null = null;

/** Il rimedio in attesa di questo tipo, se annunciato da poco; lo consuma. */
export function takeRemedy(kind: string): Remedy | null {
  if (!pending || pending.r.kind !== kind || Date.now() - pending.at > 3000) return null;
  const r = pending.r;
  pending = null;
  return r;
}

/** Porta in vista l'elemento della pagina che sa rimediare e gli dice di aprire il suo editor. */
export function announceRemedy(r: Remedy) {
  pending = { r, at: Date.now() };
  window.dispatchEvent(new CustomEvent(REMEDY_EVENT, { detail: r }));
  // Dopo il disegno della scheda nuova.
  window.setTimeout(() => {
    const el =
      document.querySelector(`[data-rimedio="${r.kind}:${CSS.escape(r.target ?? "")}"]`) ??
      document.querySelector(`[data-rimedio="${r.kind}"]`) ??
      (r.kind === "roles" || r.kind === "field" ? document.querySelector("aside") : null);
    el?.scrollIntoView({ block: "center", behavior: "auto" });
  }, 60);
}

export function RemedyButton({ remedy, elementKey, gateKey, className }: { remedy?: Remedy | null; elementKey: string; gateKey?: string; className?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const r: Remedy | null = remedy ?? (gateKey === "campi" || gateKey === "campi_esito" ? { kind: "field" } : null);
  if (!r) return null;
  const go = () => {
    if (r.kind === "budget") {
      void navigate({ to: "/finanza", search: { tab: "budget", richiesta: elementKey } });
      return;
    }
    if (r.kind === "link" && r.target?.startsWith("/")) {
      void navigate({ to: r.target as never });
      return;
    }
    const tab = remedyTab(r, gateKey);
    if (tab) void navigate({ to: "/e/$key", params: { key: elementKey }, search: { scheda: tab as never } });
    announceRemedy(r);
  };
  return (
    <button type="button" className={className ?? "text-[12.5px] font-semibold text-accent underline"} onClick={go}>
      {remedyLabel(r, t)}
    </button>
  );
}
