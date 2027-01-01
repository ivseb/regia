// Il contesto di un punto all'ordine del giorno per chi decide:
// le decisioni già prese nei passi precedenti, il budget in decisione con quanto resta nell'area e gli avvisi di
// conflitto d'interesse (internal/modules/governance/context.go).
import { AskInDecision } from "../budget/AskInDecision";
import { BudgetInDecision } from "../budget/BudgetInDecision";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import { moneyExact } from "../../lib/money";
import { Markdown } from "../../components/markdown";
import type { AgendaItemMore, Conflict } from "../../api/committeesApi";

const OUTCOME: Record<string, Key> = {
  approved: "work.governance.outcome.approved",
  approved_with_conditions: "work.governance.outcome.approved_with_conditions",
  rejected: "work.governance.outcome.rejected",
  deferred: "work.governance.outcome.deferred",
};
const ROLE: Record<string, Key> = {
  sponsor: "common.role.sponsor",
  requester: "common.role.requester",
  project_manager: "common.role.project_manager",
};

export function AgendaItemContext({ it }: { it: AgendaItemMore }) {
  const t = useT();
  const prior = it.prior_decisions ?? [];
  const b = it.budget;
  if (prior.length === 0 && !b) return null;
  const exceeds = b?.numbers_known ? b.total_cents - b.available_cents : 0;
  const stepId = (b as { step_id?: string } | undefined)?.step_id;
  return (
    <div className="flex flex-col gap-2 pl-9 text-[12.5px]" data-testid="punto-contesto">
      {b && (
        <div className="flex flex-col gap-0.5 border-l-2 border-accent pl-2" data-testid="punto-budget">
          <span>
            <span className="font-semibold">
              {t("governance.sedute.budget.total", { amount: moneyExact(b.total_cents) })}
            </span>{" "}
            <span className="text-muted">
              {t("governance.sedute.budget.version", { version: b.version, year: b.fiscal_year })}
            </span>
          </span>
          {b.numbers_known ? (
            <>
              <span className="tabular">
                {b.area
                  ? t("governance.sedute.budget.room", {
                      area: b.area,
                      available: moneyExact(b.available_cents),
                      allocated: moneyExact(b.allocated_cents),
                    })
                  : t("governance.sedute.budget.roomNoName", {
                      available: moneyExact(b.available_cents),
                      allocated: moneyExact(b.allocated_cents),
                    })}
              </span>
              {exceeds > 0 && (
                <span className="font-semibold text-danger">
                  {t("governance.sedute.budget.exceeds", { amount: moneyExact(exceeds) })}
                </span>
              )}
            </>
          ) : (
            !b.has_node && <span className="text-muted">{t("governance.sedute.budget.noNode")}</span>
          )}
          {/* Righe del budget e, per chi chiude la catena, l'importo approvato più basso di quello presentato. */}
          {stepId && <AskInDecision stepId={stepId} />}
          {stepId && <BudgetInDecision stepId={stepId} />}
        </div>
      )}
      {prior.length > 0 && (
        <div className="flex flex-col gap-1" data-testid="punto-precedenti">
          <span className="label text-muted">{t("governance.sedute.prior.title")}</span>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {prior.map((p, i) => (
              <li key={i} className="flex flex-col gap-0.5 border-l-2 border-hair pl-2">
                <span className="flex flex-wrap gap-x-2">
                  <span className="font-semibold">{p.approver || p.stage}</span>
                  <span className={p.outcome === "rejected" ? "text-danger" : ""}>
                    {t(OUTCOME[p.outcome] ?? "work.governance.outcome.approved")}
                  </span>
                  {p.decided_by && (
                    <span className="text-muted">{t("governance.sedute.prior.by", { name: p.decided_by })}</span>
                  )}
                  {p.decided_at && (
                    <span className="text-muted">
                      {fmtDate(new Date(p.decided_at), { day: "numeric", month: "short" })}
                    </span>
                  )}
                </span>
                {p.conditions && <span>{t("governance.sedute.prior.conditions", { text: p.conditions })}</span>}
                {p.note && (
                  <span className="text-muted">
                    <Markdown text={t("governance.sedute.prior.note", { text: p.note })} />
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

export function roleName(c: Conflict, t: ReturnType<typeof useT>): string {
  const k = ROLE[c.role];
  return k ? t(k) : c.role_name.toLowerCase();
}

/** I punti della seduta che hanno un possibile conflitto d'interesse. */
export function pointsWithConflict(items: AgendaItemMore[]): number {
  return items.filter((i) => (i.conflicts ?? []).length > 0).length;
}

/**
 * con il conflitto su più punti l'avviso per esteso (titolo, suggerimento, «nessun blocco») sta una volta sola in
 * cima all'ordine del giorno; ogni punto ripete solo chi è coinvolto, in una riga. Con un punto solo resta com'era.
 */
export function ConflictsRecap({ items }: { items: AgendaItemMore[] }) {
  const t = useT();
  const n = pointsWithConflict(items);
  if (n < 2) return null;
  return (
    <div
      role="note"
      className="flex flex-col gap-0.5 border-l-2 border-flag bg-flag/5 py-1 pl-2 pr-2 text-[12.5px]"
      data-testid="riepilogo-conflitti"
    >
      <span className="font-semibold">{t("governance.sedute.conflict.summary", { count: n })}</span>
      <span className="text-muted">{t("governance.sedute.conflict.advice")}</span>
    </div>
  );
}

/** L'avviso visibile a tutti i membri: chi del comitato ha un ruolo sulla richiesta e il suggerimento di astenersi. */
export function ConflictAlert({ it, compact = false }: { it: AgendaItemMore; compact?: boolean }) {
  const t = useT();
  const cs = it.conflicts ?? [];
  if (cs.length === 0) return null;
  if (compact) {
    return (
      <p role="note" className="m-0 ml-9 border-l-2 border-flag pl-2 text-[12.5px]" data-testid="avviso-conflitto">
        <span className="font-semibold">{t("governance.sedute.conflict.title")}:</span>{" "}
        {cs
          .map((c) =>
            t(c.is_chair ? "governance.sedute.conflict.compactChair" : "governance.sedute.conflict.compact", {
              name: c.name,
              role: roleName(c, t),
            }),
          )
          .join(", ")}
      </p>
    );
  }
  return (
    <div
      role="note"
      className="ml-9 flex flex-col gap-0.5 border-l-2 border-flag bg-flag/5 py-1 pl-2 pr-2 text-[12.5px]"
      data-testid="avviso-conflitto"
    >
      <span className="font-semibold">{t("governance.sedute.conflict.title")}</span>
      {cs.map((c) => (
        <span key={`${c.member_id}-${c.role}`}>
          {t(c.is_chair ? "governance.sedute.conflict.chair" : "governance.sedute.conflict.line", {
            name: c.name,
            role: roleName(c, t),
          })}
        </span>
      ))}
      <span className="text-muted">{t("governance.sedute.conflict.advice")}</span>
    </div>
  );
}
