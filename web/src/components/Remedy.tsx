// Il rimedio di un controllo bloccante (internal/engine/core/remedy.go): accanto a
// «serve uno sponsor…», «prima compila…», «impatti ancora da stimare» un pulsante porta dove si rimedia.
//
// Per i rimedi sulla stessa pagina (stima, campi, ruoli) il pulsante manda l'evento «regia:rimedio» con
// { kind, target } e porta in vista l'elemento marcato data-rimedio="<kind>" (o "<kind>:<target>"): chi
// mostra la stima, i campi o le persone lo ascolta e apre il suo editor. Un campo sta nella colonna di
// destra della scheda, in ogni scheda: «Compila il campo» non cambia scheda, porta in vista il campo e ne
// apre l'editor (ElementPage, useFieldRemedy).
//
// Il budget si scrive nella pagina della richiesta: chi può farlo ci va; gli altri lo chiedono
// a chi lo prepara («Chiedi il budget alla finanza», internal/api/todo_budget.go).
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { call } from "../api";
import { budgetSheetApi } from "../api/budgetSheetApi";
import { projectKeys, projectsApi } from "../api/projectsApi";
import { lookup } from "../i18n/core";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { ErrorNote } from "./ui";
import { roleName } from "../pages/elements/ElementSections";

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
      return t("remedy.estimate");
    case "roles":
      return t("remedy.roles", { role: r.target ? roleName(r.target) : "" }).trim();
    case "field":
      return t("remedy.field");
    case "tab":
      return t("remedy.tab", { tab: (r.target && lookup(`remedy.tabName.${r.target}`)) || r.target || "" });
    case "budget":
      return t("remedy.budget");
    case "risk_assessment":
      return t("remedy.page.riskAssessment");
    case "incident_postmortem":
      return t("risks.norme.remedy.postmortem");
    case "incident_notifications":
      return t("risks.norme.remedy.notifiche");
    default:
      return t("remedy.open");
  }
}

/** Scheda in cui si rimedia (per i rimedi della pagina della richiesta). I campi stanno nella colonna di destra: nessuna. */
export function remedyTab(r: Remedy | undefined | null, _gateKey?: string): string | undefined {
  if (r?.kind === "tab") return r.target;
  if (r?.kind === "estimate" || r?.kind === "budget") return "details";
  // Il modulo «Valuta e tratta» del rischio sta nella scheda Dettagli (RiskDetail, data-rimedio).
  if (r?.kind === "risk_assessment" || r?.kind === "incident_postmortem" || r?.kind === "incident_notifications")
    return "details";
  return undefined;
}

// Il rimedio annunciato mentre la scheda giusta non è ancora disegnata: chi compare dopo lo raccoglie
// (takeRemedy) entro 15 secondi, perché con una rete lenta la scheda ci mette un po’ ad arrivare.
let pending: { r: Remedy; at: number } | null = null;

/** Il rimedio in attesa di questo tipo, se annunciato da poco; lo consuma. */
export function takeRemedy(kind: string): Remedy | null {
  if (!pending || pending.r.kind !== kind || Date.now() - pending.at > 15_000) return null;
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
  return (
    window.location.pathname.endsWith(`/e/${encodeURIComponent(elementKey)}`) &&
    !!document.querySelector('aside [data-rimedio^="field:"]')
  );
}

export function RemedyButton({
  remedy,
  elementKey,
  gateKey,
  className,
}: {
  remedy?: Remedy | null;
  elementKey: string;
  gateKey?: string;
  className?: string;
}) {
  const t = useT();
  const navigate = useNavigate();
  const r: Remedy | null =
    remedy ?? (gateKey === "required_fields" || gateKey === "outcome_fields" ? { kind: "field" } : null);
  const sheet = useQuery({
    queryKey: ["finance", "sheet", elementKey, ""],
    queryFn: () => budgetSheetApi.get(elementKey),
    enabled: r?.kind === "budget",
    retry: false,
  });
  if (!r) return null;
  // Il budget: chi non lo può scrivere lo chiede a chi lo prepara.
  if (r.kind === "budget" && !sheet.data?.can_edit)
    return sheet.isLoading ? null : <AskBudget elementKey={elementKey} className={className} />;
  // Il progetto nato dalla richiesta: non c'è niente da compilare qui, si va a vedere a che punto è.
  if (r.kind === "project") return <OpenProject elementKey={elementKey} className={className} />;
  // Le stime degli impatti: chi deve darle, con il sollecito (l'analisi è la scheda dove spesso si è già).
  if (r.kind === "impacts") return <EstimatesAwaited elementKey={elementKey} />;
  const go = () => {
    if (r.kind === "link" && r.target?.startsWith("/")) {
      void navigate({ to: r.target as never });
      return;
    }
    // Un campo: sulla scheda resta dov'è; da un'altra pagina (o dalla vista breve) si apre la scheda.
    const tab = r.kind === "field" ? (fieldsHere(elementKey) ? undefined : "details") : remedyTab(r, gateKey);
    if (tab)
      void navigate({
        to: "/e/$key",
        params: { key: elementKey },
        search: { tab: tab as never },
        hash: r.kind === "risk_assessment" ? RISK_FORM_HASH : undefined,
      });
    announceRemedy(r);
  };
  return (
    <button type="button" className={className ?? "text-[12.5px] font-semibold text-accent underline"} onClick={go}>
      {remedyLabel(r, t)}
    </button>
  );
}

/** «Apri il progetto PRJ-3»: il progetto nato dalla richiesta. Senza progetto (o senza diritto di leggerlo) non c'è pulsante. */
function OpenProject({ elementKey, className }: { elementKey: string; className?: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: projectKeys.ofRequest(elementKey),
    queryFn: () => projectsApi.ofRequest(elementKey),
    retry: false,
  });
  const key = q.data?.project?.key;
  if (!key) return null;
  return (
    <Link
      to="/e/$key"
      params={{ key }}
      className={className ?? "text-[12.5px] font-semibold text-accent underline"}
      data-testid="rimedio-progetto"
    >
      {t("remedy.project", { key })}
    </Link>
  );
}

type AwaitedEstimate = {
  key: string;
  application: string;
  team: string;
  who: string;
  nudged: boolean;
  can_nudge: boolean;
};

/**
 * «Stima di Modulo pagamenti attesa dal team Payments (Davide Costa)» con «Sollecita», per ogni impatto
 * ancora da stimare (internal/api/expected_estimates.go): il referente riceve un avviso, una volta al giorno.
 */
export function EstimatesAwaited({ elementKey }: { elementKey: string }) {
  const t = useT();
  const path = `/elements/${encodeURIComponent(elementKey)}/estimates-awaited`;
  const q = useQuery({
    queryKey: ["element", elementKey, "stime-attese"],
    queryFn: () => call<{ items: AwaitedEstimate[] }>("GET", path),
    retry: false,
  });
  const [sent, setSent] = useState<Record<string, "sent" | "already">>({});
  const nudge = useMutation({
    mutationFn: (key: string) =>
      call<{ sent: number; already: boolean }>("POST", `${path}/${encodeURIComponent(key)}/nudge`),
    onSuccess: (r, key) => setSent((s) => ({ ...s, [key]: r.already ? "already" : "sent" })),
  });
  if (!q.data) return null;
  const items = q.data.items;
  if (items.length === 0) return <span className="text-[12.5px] text-muted">{t("remedy.estimates.none")}</span>;
  return (
    <span className="mt-1 flex flex-col gap-1.5 text-[12.5px] text-fg" data-testid="stime-attese">
      {items.map((it) => {
        const done = sent[it.key] ?? (it.nudged ? "already" : undefined);
        return (
          <span key={it.key} className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="min-w-0">
              <Link
                to="/e/$key"
                params={{ key: it.key }}
                className="font-mono text-[12px] text-accent no-underline hover:underline"
              >
                {it.key}
              </Link>{" "}
              {!it.team
                ? t("remedy.estimates.noTeam", { application: it.application })
                : it.who
                  ? t("remedy.estimates.waitWho", { application: it.application, team: it.team, who: it.who })
                  : t("remedy.estimates.waitTeam", { application: it.application, team: it.team })}
            </span>
            {it.can_nudge && !done && (
              <button
                type="button"
                className="btn touch-44 py-1 text-[12.5px]"
                aria-label={t("remedy.estimates.nudgeAria", { application: it.application, who: it.who })}
                disabled={nudge.isPending}
                onClick={() => nudge.mutate(it.key)}
              >
                {t("remedy.estimates.nudge")}
              </button>
            )}
            {done && (
              <span role="status" className="text-muted">
                {done === "sent" ? t("remedy.estimates.sent", { who: it.who }) : t("remedy.estimates.already")}
              </span>
            )}
          </span>
        );
      })}
      <span className="text-muted">{t("remedy.estimates.where")}</span>
      <ErrorNote error={nudge.error} />
    </span>
  );
}

/** «Chiedi il budget alla finanza»: avvisa chi prepara i budget e gli mette la voce in «Da fare». */
export function AskBudget({ elementKey, className }: { elementKey: string; className?: string }) {
  const t = useT();
  const ask = useMutation({
    mutationFn: () =>
      call<{ sent: number; already: boolean }>("POST", `/elements/${encodeURIComponent(elementKey)}/budget-ask`),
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
        {t("remedy.askBudget")}
      </button>
      {done && (
        <span role="status" className="text-[12.5px] text-muted">
          {done.already
            ? t("remedy.askBudget.already")
            : done.sent > 0
              ? t("remedy.askBudget.sent", { count: done.sent })
              : t("remedy.askBudget.nobody")}
        </span>
      )}
      <ErrorNote error={ask.error} />
    </span>
  );
}
