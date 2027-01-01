import { useMeetingApi } from "../../api/cabSessionApi";
import { pathOn } from "../../modules";
import { CabEvidence } from "../cab/CabFile";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import type { MeetingDetail } from "../../api";
import { useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { fmtScore } from "../demand/Evaluation";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import type { AgendaItemMore, ConditionInput, MeetingMore } from "../../api/committeesApi";
import { RemoveAgendaItem } from "./RemoveAgendaItem";
import { CorrectDecision, FixHistory, lastRectification } from "./CorrectDecision";
import { ConditionsInput, emptyCondition } from "./ConditionsInput";
import { DoesNotMoveRequest } from "./DoesNotMoveRequest";
import { BudgetDecision } from "../budget/BudgetDecision";
import { ConflictAlert, AgendaItemContext, roleName } from "./AgendaItemContext";
import { ScopeOutcomes, ItemKind, scopeOutcome, purposeOf } from "../cab/AgendaByPurpose";
import { Markdown } from "../../components/markdown";

const OUTCOMES: Record<string, Key> = {
  approved: "work.governance.outcome.approved",
  approved_with_conditions: "work.governance.outcome.approved_with_conditions",
  rejected: "work.governance.outcome.rejected",
  deferred: "work.governance.outcome.deferred",
  informational: "work.governance.outcome.informational",
};

export function AgendaRow({
  m,
  it,
  n,
  onDone,
  conflictCompact = false,
}: {
  m: MeetingMore;
  it: AgendaItemMore;
  n: number;
  onDone: (m: MeetingDetail) => void;
  conflictCompact?: boolean;
}) {
  const t = useT();
  const [mode, setMode] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const [conditions, setConditions] = useState<ConditionInput[]>([emptyCondition()]);
  // Decisa qui senza un passo dell'organo: dopo il clic si ricorda che la richiesta non si è mossa.
  const [noStepDecided, setNoStepDecided] = useState(false);
  // Un membro del comitato ha un ruolo sulla richiesta: prima di registrare si chiede conferma; non blocca.
  const [ask, setAsk] = useState<string | null>(null);
  const conflicts = it.conflicts ?? [];
  const portfolioApi = useMeetingApi();
  const me = useMe();
  const file = it.type === "change" && pathOn(me.data, "/change/cab") && ["cab", "cab_emergency"].includes(m.body_kind);
  const [version, setVersion] = useState<string>();
  const decide = useMutation({
    mutationFn: (decision: string) =>
      portfolioApi.decide(
        m.id,
        it.key,
        decision,
        note,
        decision === "approved_with_conditions" ? conditions : [],
        conflicts.length > 0,
        version,
      ),
    onSuccess: (data) => {
      setMode(null);
      setAsk(null);
      setNoStepDecided(!it.step_active);
      onDone(data);
    },
  });
  const attempt = (decision: string) => (conflicts.length > 0 ? setAsk(decision) : decide.mutate(decision));
  const canDecide = m.can_decide && m.status === "held" && !it.outcome && (!file || !!version);
  // Dopo il verbale vale l'ultima rettifica: il punto del verbale resta com'era.
  const rect = lastRectification(it);
  const outcome = rect?.outcome ?? it.outcome;
  const good = outcome?.startsWith("approved");
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3">
      <div className="flex flex-wrap items-start gap-3">
        <span className="w-6 shrink-0 font-mono text-[15px] font-bold tabular">{n}</span>
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <Link to="/e/$key" params={{ key: it.key }} className="font-semibold text-fg no-underline hover:underline">
            {it.title}
          </Link>
          <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[12px]">
            <span className="font-mono text-accent">{it.key}</span>
            <span className="text-muted">{it.state}</span>
            {it.amount_cents != null && <span className="font-mono tabular">{moneyExact(it.amount_cents)}</span>}
            {it.score != null && (
              <span className="font-mono text-muted tabular">
                {t("work.governance.score", { score: fmtScore(it.score) })}
              </span>
            )}
            {it.is_mandatory && (
              <span className="border border-flag px-1 text-[10.5px] font-semibold text-flag">
                {t("work.governance.mandatory")}
              </span>
            )}
            {it.step_active && !it.outcome && <span className="text-accent">{t("work.governance.waitingBoard")}</span>}
            {it.proposed && <span className="text-muted">{t("work.governance.proposed")}</span>}
            <ItemKind type={it.type} typeName={it.type_name} itemKey={it.key} />
          </span>
          {/* che cosa si chiede di decidere e di che cosa si tratta, senza aprire la richiesta. */}
          {it.ask && (
            <span className="text-[13px] font-semibold" data-testid="punto-domanda">
              {t("committee.item.ask", { ask: it.ask })}
            </span>
          )}
          {it.summary && (
            <span className="text-[12.5px] break-words text-muted" data-testid="punto-sintesi">
              {it.summary}
            </span>
          )}
        </span>
        {outcome ? (
          <span
            className={`shrink-0 border px-1.5 py-0.5 text-[12px] font-semibold ${good ? "border-fg bg-fg text-bg" : outcome === "informational" ? "border-muted text-muted" : "border-danger text-danger"}`}
          >
            {t(scopeOutcome(it.purpose, outcome) ?? OUTCOMES[outcome])}
            {rect && <span className="font-normal"> · {t("committees.fix.amended")}</span>}
          </span>
        ) : (
          m.can_manage && m.status !== "minuted" && <RemoveAgendaItem meetingId={m.id} item={it} onDone={onDone} />
        )}
      </div>
      {file && <CabEvidence reference={it.key} onVersion={setVersion} decided={!!outcome} />}
      <ConflictAlert it={it} compact={conflictCompact} />
      <AgendaItemContext it={it} />
      {it.outcome && (it.conditions || it.note) && (
        <div className="flex flex-col gap-0.5 pl-9 text-[12.5px] text-muted">
          {it.conditions && <span>{t("work.governance.conditionsIs", { conditions: it.conditions }).trim()}</span>}
          {it.note && <Markdown text={it.note} />}
          {it.decided_by && (
            <span>{t("work.governance.recordedBy", { name: it.decided_by }).replace(/^\s*·\s*/, "")}</span>
          )}
        </div>
      )}
      {it.outcome && (
        <div className="flex flex-col gap-1.5 pl-9">
          {noStepDecided && <DoesNotMoveRequest it={it} after />}
          <FixHistory it={it} />
          <CorrectDecision m={m} it={it} onDone={onDone} />
        </div>
      )}
      <BudgetDecision stepId={it.budget?.step_id} historical={!!it.outcome}>
        {canDecide && (
          <div className="flex flex-col gap-2 pl-9">
            <DoesNotMoveRequest it={it} />
            {ask ? (
              <div
                className="flex flex-col gap-2 border border-flag p-2"
                role="alertdialog"
                aria-label={t("governance.sedute.conflict.title")}
                data-testid="conferma-conflitto"
              >
                <p className="m-0 text-[12.5px]">
                  {t("governance.sedute.conflict.confirmText", {
                    names: conflicts.map((c) => `${c.name} (${roleName(c, t)})`).join(", "),
                  })}
                </p>
                <div className="flex gap-2">
                  <button className="btn btn-primary" disabled={decide.isPending} onClick={() => decide.mutate(ask)}>
                    {t("governance.sedute.conflict.confirm")}
                  </button>
                  <button className="btn" onClick={() => setAsk(null)}>
                    {t("governance.sedute.conflict.back")}
                  </button>
                </div>
              </div>
            ) : !mode && purposeOf(it.purpose) !== "decision" ? (
              <ScopeOutcomes
                purpose={purposeOf(it.purpose)}
                quorumReached={m.quorum.reached}
                pending={decide.isPending}
                attempt={attempt}
                setMode={setMode}
              />
            ) : !mode ? (
              <div className="decisioni">
                <button
                  className="btn btn-primary py-1.5"
                  disabled={decide.isPending || !m.quorum.reached}
                  onClick={() => attempt("approved")}
                >
                  {t("work.governance.approve")}
                </button>
                <button
                  className="btn py-1.5"
                  disabled={!m.quorum.reached}
                  onClick={() => setMode("approved_with_conditions")}
                >
                  {t("work.governance.withConditions")}
                </button>
                <button className="btn py-1.5" disabled={!m.quorum.reached} onClick={() => setMode("deferred")}>
                  {t("work.governance.defer")}
                </button>
                <button
                  className="btn btn-danger py-1.5"
                  disabled={!m.quorum.reached}
                  onClick={() => setMode("rejected")}
                >
                  {t("work.governance.reject")}
                </button>
                <button className="btn py-1.5" disabled={decide.isPending} onClick={() => setMode("informational")}>
                  {t("work.governance.acknowledge")}
                </button>
                {!m.quorum.reached && (
                  <span className="self-center text-[12px] text-danger">{t("work.governance.noQuorum")}</span>
                )}
                {/* «Respingi la chiude» è vero solo quando il punto decide un passo dell'iter; altrimenti resta agli atti. */}
                <p className="m-0 basis-full text-[12px] text-muted">
                  {t(it.step_active ? "governance.deferExplain" : "governance.deferExplainMinutes")}
                </p>
              </div>
            ) : (
              <form
                className="flex flex-col gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  attempt(mode);
                }}
              >
                {mode === "approved_with_conditions" && <ConditionsInput value={conditions} onChange={setConditions} />}
                <label className="flex flex-col gap-1">
                  <span className="label">
                    {mode === "rejected" || mode === "deferred"
                      ? t("work.governance.reason")
                      : t("work.governance.notes")}
                  </span>
                  <textarea
                    className="field min-h-14"
                    required={mode === "rejected" || mode === "deferred"}
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                  />
                </label>
                <div className="flex gap-2">
                  <button
                    className={`btn ${mode === "rejected" ? "btn-danger" : "btn-primary"}`}
                    disabled={decide.isPending}
                  >
                    {t("work.governance.record", {
                      outcome: t(
                        scopeOutcome(it.purpose, mode) ?? OUTCOMES[mode] ?? "work.governance.outcome.approved",
                      ),
                    })}
                  </button>
                  <button type="button" className="btn" onClick={() => setMode(null)}>
                    {t("work.governance.cancel")}
                  </button>
                </div>
              </form>
            )}
            <ErrorNote error={decide.error} />
          </div>
        )}
      </BudgetDecision>
    </li>
  );
}
