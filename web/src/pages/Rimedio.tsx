// Il rimedio di un controllo bloccante (verifica di usabilità, G4; internal/engine/rimedio.go): accanto a
// «serve uno sponsor…», «prima compila…», «impatti ancora da stimare» un pulsante porta dove si rimedia.
//
// Per i rimedi sulla stessa pagina (stima, campi, ruoli) il pulsante manda l'evento «regia:rimedio» con
// { kind, target } e porta in vista l'elemento marcato data-rimedio="<kind>" (o "<kind>:<target>"): chi
// mostra la stima, i campi o le persone lo ascolta e apre il suo editor. Un campo sta nella colonna di
// destra della scheda, in ogni scheda: «Compila il campo» non cambia scheda, porta in vista il campo e ne
// apre l'editor (ElementPage, useFieldRemedy).
//
// Il budget si prepara nella finanza: chi la apre (finance.read) ci va; chi non la apre chiede il budget
// a chi lo prepara («Chiedi il budget alla finanza», internal/api/dafare_budget.go).
import { useNavigate } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { call } from "../api";
import { lookup } from "../i18n/core";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { ErrorNote } from "../ui";
import { roleName } from "./ElementSections";

export type Remedy = { kind: string; target?: string; label?: string };
/** Ancora del modulo «Valuta e tratta» del rischio (RiskDetail): l'indirizzo lo apre anche a scheda caricata tardi. */
export const RISK_FORM_HASH = "valuta-e-tratta";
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
    case "risk_assessment":
      return t("ondata2.a.rimedio.riskAssessment");
    default:
      return t("rimedio.open");
  }
}

/** Scheda in cui si rimedia (per i rimedi della pagina della richiesta). I campi stanno nella colonna di destra: nessuna. */
export function remedyTab(r: Remedy | undefined | null, _gateKey?: string): string | undefined {
  if (r?.kind === "tab") return r.target;
  if (r?.kind === "estimate") return "dettagli";
  // Il modulo «Valuta e tratta» del rischio sta nella scheda Dettagli (RiskDetail, data-rimedio).
  if (r?.kind === "risk_assessment") return "dettagli";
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

/** L'elemento della pagina che rimedia: quello marcato per il bersaglio, poi per il tipo. */
export function remedyTarget(r: Remedy): Element | null {
  return (
    document.querySelector(`[data-rimedio="${r.kind}:${CSS.escape(r.target ?? "")}"]`) ??
    // Un campo senza bersaglio (campi obbligatori mancanti): il primo che manca.
    (r.kind === "field" ? document.querySelector('[data-rimedio^="field:"][data-mancante]') : null) ??
    document.querySelector(`[data-rimedio="${r.kind}"]`) ??
    (r.kind === "roles" || r.kind === "field" ? document.querySelector("aside") : null)
  );
}

/** Porta in vista l'elemento della pagina che sa rimediare e gli dice di aprire il suo editor. */
export function announceRemedy(r: Remedy) {
  pending = { r, at: Date.now() };
  window.dispatchEvent(new CustomEvent(REMEDY_EVENT, { detail: r }));
  // Dopo il disegno della scheda nuova.
  window.setTimeout(() => remedyTarget(r)?.scrollIntoView({ block: "center", behavior: "auto" }), 60);
}

/** La persona apre la finanza (finance.read, o tutti i permessi). */
export function useFinanceReader(): boolean {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("finance.read");
}

/** La scheda dell'elemento è aperta con la colonna dei campi (non la vista breve): il campo è già qui. */
function fieldsHere(elementKey: string): boolean {
  return window.location.pathname.endsWith(`/e/${encodeURIComponent(elementKey)}`) && !!document.querySelector('aside [data-rimedio^="field:"]');
}

export function RemedyButton({ remedy, elementKey, gateKey, className }: { remedy?: Remedy | null; elementKey: string; gateKey?: string; className?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const finance = useFinanceReader();
  const r: Remedy | null = remedy ?? (gateKey === "campi" || gateKey === "campi_esito" ? { kind: "field" } : null);
  if (!r) return null;
  // Il budget: chi non apre la finanza lo chiede a chi lo prepara.
  if (r.kind === "budget" && !finance) return <AskBudget elementKey={elementKey} className={className} />;
  const go = () => {
    if (r.kind === "budget") {
      void navigate({ to: "/finanza", search: { tab: "budget", richiesta: elementKey } });
      return;
    }
    if (r.kind === "link" && r.target?.startsWith("/")) {
      void navigate({ to: r.target as never });
      return;
    }
    // Un campo: sulla scheda resta dov'è; da un'altra pagina (o dalla vista breve) si apre la scheda.
    const tab = r.kind === "field" ? (fieldsHere(elementKey) ? undefined : "dettagli") : remedyTab(r, gateKey);
    if (tab)
      void navigate({ to: "/e/$key", params: { key: elementKey }, search: { scheda: tab as never }, hash: r.kind === "risk_assessment" ? RISK_FORM_HASH : undefined });
    announceRemedy(r);
  };
  return (
    <button type="button" className={className ?? "text-[12.5px] font-semibold text-accent underline"} onClick={go}>
      {remedyLabel(r, t)}
    </button>
  );
}

/** «Chiedi il budget alla finanza»: avvisa chi prepara i budget e gli mette la voce in «Da fare». */
export function AskBudget({ elementKey, className }: { elementKey: string; className?: string }) {
  const t = useT();
  const ask = useMutation({
    mutationFn: () => call<{ sent: number; already: boolean }>("POST", `/elements/${encodeURIComponent(elementKey)}/budget-ask`),
  });
  const done = ask.data;
  return (
    <span className="inline-flex flex-col items-start gap-1" data-testid="chiedi-budget">
      <button
        type="button"
        className={className ?? "text-[12.5px] font-semibold text-accent underline"}
        disabled={ask.isPending || !!done}
        onClick={() => ask.mutate()}
      >
        {t("rimedio.askBudget")}
      </button>
      {done && (
        <span role="status" className="text-[12.5px] text-muted">
          {done.already ? t("rimedio.askBudget.already") : done.sent > 0 ? t("rimedio.askBudget.sent", { count: done.sent }) : t("rimedio.askBudget.nobody")}
        </span>
      )}
      <ErrorNote error={ask.error} />
    </span>
  );
}
