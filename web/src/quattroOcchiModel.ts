// «Quattro occhi»: tipi e funzioni pure (provate con `pnpm test`, web/test/quattro-occhi.test.ts).
// Le frasi di «Cosa cambia» arrivano dal server come {code, params}; qui diventano righe
// leggibili. Le modifiche delle politiche («Chi approva») riusano le frasi di chiApprova/model.ts.
import { tr } from "./i18n/core.ts";
import { moneyExact } from "./money.ts";
import { diffFields, show, type Change } from "./casa/differenze.ts";
import { changeText, type Fmt } from "./pages/chiApprova/model.ts";
import type { PolicyChange } from "./chiApprovaApi.ts";

export type SensitiveChange = { code: string; params?: Record<string, unknown> };

export type ProposalStatus = "pending" | "approved" | "rejected" | "withdrawn" | "superseded";

export type Proposal = {
  id: string;
  sensitive_kind: string;
  area: string;
  kind: string;
  key: string;
  title: string;
  status: ProposalStatus;
  proposed_by: string | null;
  proposed_by_id: string | null;
  proposed_at: string;
  decided_by: string | null;
  decided_at: string | null;
  decision_note: string | null;
  changes: SensitiveChange[];
  can_approve: boolean;
  can_withdraw: boolean;
  /** L'oggetto è cambiato dopo la proposta (solo nel dettaglio). */
  stale?: boolean;
  /** Il contenuto proposto (solo nel dettaglio). */
  after?: unknown;
};

export type SensitiveItem = { kind: string; area: string; enabled: boolean; default: boolean };
export type SensitiveSettings = { items: SensitiveItem[]; customized: boolean };

/** La risposta di un salvataggio sensibile è una proposta (202) e non la configurazione salvata. */
export function isProposed(r: unknown): boolean {
  return typeof r === "object" && r !== null && (r as { proposed?: unknown }).proposed === true;
}

/** Le voci sensibili, con la chiave del nome nel catalogo. */
export const SENSITIVE_KINDS = [
  "approval_policy",
  "approval_stage_policy",
  "risk_acceptance_policy",
  "risk_matrix",
  "requirement_exception_policy",
  "vuln_exception_policy",
  "gate_approvers",
  "gate_policy",
  "gate_policy_delete",
  "gate_evidence_map",
  "requirement_applicability",
  "control_applicability",
  "process_publish",
] as const;

/** Il nome della voce nella lingua corrente (la chiave se è una voce nuova senza testo). */
export function kindName(kind: string): string {
  return tr(`configurazione.quattroOcchi.kind.${kind}` as never) as string;
}

const RISK_KINDS = new Set(["risk_acceptance_policy", "requirement_exception_policy", "vuln_exception_policy"]);

const money = (cents: number) => moneyExact(cents);

/** Una riga di «Cosa cambia»: le frasi intere hanno prima e dopo vuoti. */
function sentence(text: string): Change {
  return { label: text, before: "", after: "" };
}

/**
 * Il perimetro di una decisione di applicabilità come lo legge l'approvatore: chiave e nome
 * («ARC-3 · Gestione ordini»), «tutta l'organizzazione», e per le proposte di prima dell'introduzione dei nomi
 * (senza nome) il tipo e l'identificativo.
 */
export function scopeText(p: Record<string, unknown>): string {
  const s = (v: unknown) => (typeof v === "string" ? v : "");
  if (s(p.scope) === "tenant" || (!s(p.scope) && !s(p.target))) return tr("configurazione.quattroOcchi.change.whole");
  const name = s(p.name);
  const ref = s(p.ref);
  if (name) return ref ? `${ref} · ${name}` : name;
  return `${s(p.scope)} ${s(p.target)}`.trim();
}

/** Il nome leggibile di un campo: la traduzione se c'è, altrimenti il nome stesso. */
export function fieldName(field: string): string {
  const k = `configurazione.quattroOcchi.field.${field}`;
  const v = tr(k as never) as string;
  return v === k ? field.replace(/_/g, " ") : v;
}

/**
 * Le righe di «Cosa cambia» di una proposta. `kind` è la voce sensibile (serve a leggere le soglie
 * delle politiche come importi o come livelli di rischio).
 */
export function proposalChanges(kind: string, changes: SensitiveChange[]): Change[] {
  const out: Change[] = [];
  const fmt: Fmt = {
    say: (k, p) => tr(k as never, p as never) as string,
    money,
    kind: RISK_KINDS.has(kind) ? "risk" : "amount",
  };
  for (const c of changes) {
    const p = c.params ?? {};
    const str = (v: unknown) => (typeof v === "string" ? v : String(v ?? ""));
    if (c.code.startsWith("policy.")) {
      out.push(sentence(changeText({ code: c.code.slice(7), params: p } as PolicyChange, fmt)));
      continue;
    }
    switch (c.code) {
      case "field":
        out.push(...diffFields([{ label: fieldName(str(p.field)), before: p.before, after: p.after, format: show }]));
        break;
      case "item_added":
        out.push({ label: fieldName(str(p.field)), before: tr("casa.bozza.absent"), after: str(p.name) });
        break;
      case "item_removed":
        out.push({ label: fieldName(str(p.field)), before: str(p.name), after: tr("casa.bozza.removed") });
        break;
      case "item_changed":
        out.push(
          sentence(
            tr("configurazione.quattroOcchi.change.item_changed", {
              field: fieldName(str(p.field)),
              name: str(p.name),
              detail: str(p.detail),
            }),
          ),
        );
        break;
      case "policy_created":
        out.push(sentence(tr("configurazione.quattroOcchi.change.policy_created")));
        break;
      case "matrix_created":
        out.push(sentence(tr("configurazione.quattroOcchi.change.matrix_created", { name: str(p.name) })));
        break;
      case "gate_policy_deleted":
        out.push(
          sentence(tr("configurazione.quattroOcchi.change.gate_policy_deleted", { environment: str(p.environment) })),
        );
        break;
      case "decisions_replaced":
        out.push(
          sentence(
            tr("configurazione.quattroOcchi.change.decisions_replaced", {
              before: Number(p.before ?? 0),
              after: Number(p.after ?? 0),
            }),
          ),
        );
        break;
      case "decision": {
        const text = tr(
          `configurazione.quattroOcchi.change.decision.${str(p.status)}` as never,
          { target: scopeText(p) } as never,
        ) as string;
        const why = str(p.justification).trim();
        out.push(
          sentence(why ? `${text} ${tr("configurazione.quattroOcchi.change.justification", { text: why })}` : text),
        );
        break;
      }
      case "decision_removed":
        out.push(sentence(tr("configurazione.quattroOcchi.change.decision_removed", { target: scopeText(p) })));
        break;
      case "process_publish":
        out.push(
          sentence(
            tr("configurazione.quattroOcchi.change.process_publish", {
              version: Number(p.version ?? 0),
              in_force: Number(p.in_force ?? 0),
            }),
          ),
        );
        break;
      case "process_approval":
        out.push(
          sentence(
            tr("configurazione.quattroOcchi.change.process_approval", { to: str(p.to), approval: str(p.approval) }),
          ),
        );
        break;
      default:
        out.push(sentence(c.code));
    }
  }
  return out;
}

/** Il testo dell'esito di una proposta decisa, per la riga di stato. */
export function statusKey(s: ProposalStatus) {
  return `configurazione.quattroOcchi.status.${s}` as const;
}

/** Il titolo di una proposta: il tipo di modifica e l'oggetto («Chi approva (un iter): Budget»). */
export function proposalTitle(p: Pick<Proposal, "sensitive_kind" | "title">): string {
  const k = kindName(p.sensitive_kind);
  return p.title && p.title !== k ? `${k}: ${p.title}` : k;
}
