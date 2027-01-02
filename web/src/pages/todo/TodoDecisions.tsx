import { RaceLine } from "./RaceLine";
import { Link } from "@tanstack/react-router";
import { ago, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtNumber } from "../../i18n/format";
import { type TodoDecision } from "../../api/todoApi";
import { Card, Chip, Section, SECTION_ID, type DoneMsg } from "./TodoParts";
import { waitingFor } from "./TodoSections";
import { BudgetDecision } from "../budget/BudgetDecision";
import { CampaignToDecide } from "../campaigns/CampaignToDecide";
import { DecisionDetails } from "./DecisionDetails";
import { DecisionForm } from "./DecisionForm";

export function Decisions({ items, onDone }: { items: TodoDecision[]; onDone: (m: DoneMsg) => void }) {
  const t = useT();
  const cases = new Set(items.map((d) => d.element_id || d.step_id)).size;
  return (
    <Section
      id={SECTION_ID.decisions}
      title={t("todo.sec.decisions")}
      count={items.length}
      hint={cases < items.length ? t("todo.unique", { steps: items.length, cases }) : t("todo.hint.decisions")}
    >
      {items.map((d) => (
        <DecisionCard key={d.step_id} d={d} onDone={onDone} />
      ))}
    </Section>
  );
}

/**
 * Dove si legge (e si decide) ciò che si approva: la scheda dell'elemento o, per un trasferimento tra due aree, il
 * budget. I test si leggono nel loro riepilogo: la pagina di un'applicazione o di una richiesta non mostra il ciclo.
 * Una campagna si legge tutta qui: chi la decide può non avere la sua pagina.
 */
const decisionLink = (d: Pick<TodoDecision, "element_key" | "approval_subject" | "step_id">) =>
  d.approval_subject === "test_acceptance"
    ? ({ to: "/portal/signature/$step", params: { step: d.step_id } } as const)
    : d.element_key
      ? ({ to: "/e/$key", params: { key: d.element_key }, search: { tab: "approvals" } } as const)
      : ({ to: "/budget" } as const);

function DecisionCard({ d, onDone }: { d: TodoDecision; onDone: (m: DoneMsg) => void }) {
  const t = useT();
  const cum = d.cumulative_cents;
  const what = decisionWhat(t, d);
  // Una campagna non ha fasi, e le sue cifre stanno nell'elenco delle richieste.
  const campaign = d.approval_subject === "campaign";
  return (
    <Card label={d.element_key || d.title}>
      <div className="flex flex-col gap-0.5">
        {what && (
          <span className="text-[12px] font-semibold text-muted" data-testid="decisione-cosa">
            {what}
          </span>
        )}
        <span className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
          {d.element_key && (
            <Link
              to="/e/$key"
              params={{ key: d.element_key }}
              search={{ tab: "approvals" }}
              className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
            >
              {d.element_key}
            </Link>
          )}
          {/* Un trasferimento tra due aree non riguarda nessuna richiesta: si apre nel budget per area. */}
          {campaign ? (
            <span className="text-[15px] font-semibold">{d.title}</span>
          ) : (
            <Link
              {...decisionLink(d)}
              className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
            >
              {d.title}
            </Link>
          )}
        </span>
        {/* In cima la risposta che serve allo sponsor: entra nel budget dell'anno, sì o no. */}
        {d.race && d.approval_subject !== "budget" && <RaceLine race={d.race} />}
        {!d.race && d.funded != null && cum != null && d.budget_cents != null && (
          <span
            className={`text-[14px] font-semibold ${d.funded ? "text-ok" : "text-danger"}`}
            data-testid="decisione-budget-anno"
          >
            {d.funded
              ? d.budget_cents === 0
                ? t("todo.decision.fundedZero")
                : t("todo.decision.inBudgetYes", { cum: euro(cum), budget: euro(d.budget_cents) })
              : d.budget_cents === 0
                ? t("todo.decision.inBudgetNoZero")
                : t("todo.decision.inBudgetNo", { cum: euro(cum), budget: euro(d.budget_cents) })}
          </span>
        )}
        {d.summary && (
          <span className="max-w-2xl text-[13px] [overflow-wrap:anywhere]" data-testid="decisione-sommario">
            {d.summary}
            {d.summary.length >= 240 ? "…" : ""}
          </span>
        )}
        <span className="text-[12.5px] text-muted">
          {[
            !campaign && t("todo.decision.stage", { stage: d.stage }),
            d.body && t("todo.decision.body", { body: d.body }),
          ]
            .filter(Boolean)
            .map((x) => `${x} · `)}
          {waitingFor(d.requested_at)
            ? t("todo.decision.waiting", { ago: waitingFor(d.requested_at)! })
            : ago(d.requested_at)}
        </span>
      </div>
      <div className="flex flex-wrap gap-1.5">
        {d.on_behalf_of && <Chip tone="flag">{t("substitutes.decide.onBehalf", { name: d.on_behalf_of })}</Chip>}
        {d.by_admin && <Chip tone="flag">{t("separation.dafare")}</Chip>}
        {/* Un cancello di fase non ha importo: niente «Importo 0 €». */}
        {/* L'importo detto per nome: il budget da approvare non è quello della richiesta, che vale la stima finché non ha un budget. */}
        {d.amount_cents != null && d.amount_cents > 0 && !campaign && (
          <Chip>
            {t(
              d.approval_subject === "budget"
                ? "todo.decision.amountBudget"
                : d.approval_subject === "budget_transfer"
                  ? "separation.transfer.importo"
                  : "todo.decision.amount",
              { amount: euro(d.amount_cents) },
            )}
          </Chip>
        )}
        {d.mandatory && <Chip tone="flag">{t("todo.decision.mandatory")}</Chip>}
        {d.reviews_mandatory_open > 0 && (
          <Chip tone="flag">{t("todo.decision.reviewsOpen", { count: d.reviews_mandatory_open })}</Chip>
        )}
        {d.requirements_to_accept > 0 && (
          <Chip tone="flag">{t("todo.decision.requirementsOpen", { count: d.requirements_to_accept })}</Chip>
        )}
      </div>
      {/* Il dettaglio del punteggio resta consultabile senza occupare spazio tra l'importo e la firma. */}
      {(d.score != null || d.position != null) && (
        <details className="text-[13px]" data-testid="decisione-graduatoria">
          <summary className="cursor-pointer text-accent max-md:py-2.5">{t("todo.decision.whyRank")}</summary>
          <ul className="m-0 mt-1 flex list-none flex-col gap-0.5 p-0">
            {d.score != null && (
              <li>{t("todo.decision.scoreExplained", { score: fmtNumber(d.score, { maximumFractionDigits: 1 }) })}</li>
            )}
            {d.position != null && (
              <li>{t("todo.decision.positionExplained", { pos: d.position, total: d.rank_total })}</li>
            )}
            {d.race || d.funded == null ? null : (
              <>
                {cum != null && d.budget_cents != null && d.budget_cents > 0 && (
                  <li>{t("todo.decision.cumExplained", { cum: euro(cum), budget: euro(d.budget_cents) })}</li>
                )}
                <li className="text-muted">{t("todo.decision.cutExplained")}</li>
              </>
            )}
          </ul>
        </details>
      )}
      <DecisionDetails d={d} />
      {campaign && <CampaignToDecide stepId={d.step_id} />}
      {/* Chi decide un budget ne vede le righe e il confronto con la versione precedente. */}
      <BudgetDecision stepId={d.approval_subject === "budget" ? d.step_id : undefined}>
        {d.inline_decision ? (
          <DecisionForm d={d} onDone={onDone} />
        ) : (
          <div className="flex flex-col items-start gap-1.5">
            <p className="m-0 text-[12.5px] text-muted">{t("todo.decision.packageFirst")}</p>
            <Link {...decisionLink(d)} className="btn btn-primary no-underline">
              {t("todo.decision.openPackage")}
            </Link>
          </div>
        )}
      </BudgetDecision>
    </Card>
  );
}

/**
 * Che cosa si decide: la stessa richiesta può aspettare due decisioni, il budget e
 * il passaggio di fase, quindi la fase da sola non basta a distinguerle.
 */
function decisionWhat(
  t: ReturnType<typeof useT>,
  d: Pick<TodoDecision, "approval_subject" | "stage" | "is_request">,
): string | null {
  switch (d.approval_subject) {
    case "budget": {
      const m = /(\d{4})\D.*?\bv(\d+)/.exec(d.stage);
      return m ? t("todo.tasks.decision.budget", { year: m[1], version: m[2] }) : t("todo.tasks.decision.budgetPlain");
    }
    case "budget_transfer":
      return t("todo.tasks.decision.transfer");
    case "campaign":
      return t("todo.tasks.decision.campaign");
    case "change_request":
      return t("todo.tasks.decision.change");
    case "stage_gate":
      return d.is_request ? t("todo.tasks.decision.request") : null;
    default:
      return null;
  }
}
