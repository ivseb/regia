import type { ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { collab } from "../../api";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import type { TodoItem } from "../../api/todoApi";
import { testingApi } from "../../api/testingApi";
import { useRefreshTodo, type DoneMsg } from "./TodoParts";
import { SupplierDecide } from "../projects/WaitingAcceptance";
import { announceRemedy } from "../../components/Remedy";
import { StepAction } from "./StepAction";
import { RemindApproval } from "../approvals/WithdrawApproval";
import { MoneyTodoActions } from "./MoneyTodo";
import { CloseAskedActions, MeetingProposalActions } from "./TodoClosing";
import { useMe } from "../../shell";
import { Target } from "./TodoTarget";

/** Sul telefono le azioni secondarie passano sotto «Altro» per non allungare ogni voce. */
function SecondaryAction({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <>
      <span className="max-md:hidden">{children}</span>
      <details className="md:hidden">
        <summary className="btn btn-quiet touch-44 cursor-pointer list-none">{t("todo.s.altro")}</summary>
        <div className="mt-1.5 flex flex-col items-start gap-1.5">{children}</div>
      </details>
    </>
  );
}

/** Il budget ricevuto: si divide tra i reparti oppure si lascia intero, e la voce se ne va. */
function AreaBudgetActions({ it }: { it: TodoItem }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const leave = useMutation({ mutationFn: () => collab.markRead(it.id), onSuccess: refresh });
  return (
    <div className="flex flex-wrap gap-2">
      <Link to="/budget" search={{ period: it.context_id }} className="btn btn-primary touch-44 no-underline">
        {t("budgetAreas.todo.divide")}
        <span className="sr-only"> «{it.title}»</span>
      </Link>
      <button type="button" className="btn touch-44" disabled={leave.isPending} onClick={() => leave.mutate()}>
        {t("budgetAreas.todo.leave")}
      </button>
      <ErrorNote error={leave.error} />
    </div>
  );
}

export function TodoItemActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  // Accanto a un'azione principale «Apri» è discreto; da solo è un pulsante.
  const open = (label: Key, quiet = false) => (
    <Target it={it} className={`btn touch-44 self-start no-underline ${quiet ? "btn-quiet" : ""}`}>
      {t(label)}
      {/* il pulsante dice su cosa agisce anche a chi legge con lo screen reader. */}
      {it.title && <span className="sr-only"> «{it.title}»</span>}
    </Target>
  );
  switch (it.kind) {
    case "take":
    case "approval":
    case "start":
    case "wp":
    case "project_step":
      return <StepAction it={it} onDone={onDone} secondary={open("todo.s.open", true)} />;
    case "resubmit":
      // Prima si corregge: «Apri e correggi» è il pulsante principale, il rinvio è accanto.
      return <StepAction it={it} onDone={onDone} primaryLink={open("todo.s.openFix")} />;
    case "claim":
    case "deliverable":
      return (
        <div className="flex flex-col gap-2">
          <SupplierDecide kind={it.kind} id={it.id} itemKey={it.key ?? it.title} onDone={onDone} />
          {it.parent_key && (
            <Link to="/e/$key" params={{ key: it.parent_key }} className="self-start text-[12.5px] text-accent">
              {t("todo.s.openWp")}
            </Link>
          )}
        </div>
      );
    case "test":
      return <RunTest it={it} />;
    case "test_cycle":
      return open("todo.s.openCycle");
    case "vuln":
    case "vuln_team":
      return open("todo.s.openVuln");
    case "notification":
      return open("todo.s.openIncident");
    case "breach":
      return open("todo.s.openBreaches");
    case "audit":
      return open("todo.s.answer");
    case "evidence":
      return open("todo.s.validate");
    case "document":
      return open("todo.s.review");
    case "bia":
      return open("todo.s.approveBia");
    case "coverage":
      return open("whoDoesWhat.todo.open");
    case "waiver":
      return open("waivers.todo.open");
    case "reading":
      return open("todo.s.read");
    case "area_budget":
      return <AreaBudgetActions it={it} />;
    case "installment_due":
      return open("projectMoney.todo.open");
    case "budget":
      // La richiesta aspetta il budget: si scrive nella sua pagina.
      return (
        <Link
          to="/e/$key"
          params={{ key: it.key ?? "" }}
          search={{ tab: "details" }}
          className="btn btn-primary touch-44 no-underline"
          onClick={() => announceRemedy({ kind: "budget" })}
        >
          {t("todo.s.prepareBudget")}
        </Link>
      );
    case "project_setup":
    case "project_follow":
      // L'avvio e il lavoro successivo si gestiscono sul progetto. La richiesta resta raggiungibile da «Altro».
      return (
        <div className="flex flex-wrap gap-2">
          {it.context_key && (
            <Link to="/e/$key" params={{ key: it.context_key }} className="btn btn-primary touch-44 no-underline">
              {t(it.kind === "project_setup" ? "todo.tasks.setup.go" : "todo.tasks.follow.go", { key: it.context_key })}
            </Link>
          )}
          <SecondaryAction>{open("todo.tasks.setup.openRequest", true)}</SecondaryAction>
        </div>
      );
    case "question_answer":
      return open("todo.tasks.questions.answer");
    case "estimate_verify":
      return open("todo.tasks.estimate.verify");
    case "estimate_decide":
      return open("todo.tasks.estimate.decide");
    case "return_decide":
    case "close_decide":
      // Si decide nella pagina del portale, che ha l'esito, le alternative e le tre strade.
      return (
        <Link
          to="/portal/requests/$key"
          params={{ key: it.key ?? it.id }}
          className="btn btn-primary touch-44 self-start no-underline"
        >
          {t("todo.tasks.return.decide")}
          {it.title && <span className="sr-only"> «{it.title}»</span>}
        </Link>
      );
    case "project_cancelled":
      // Il progetto è annullato: la richiesta si chiude o si rimette in portafoglio dalla sua scheda.
      return open("todo.tasks.cancelled.decide");
    case "money_ask":
    case "money_held":
    case "plan_days":
      return <MoneyTodoActions it={it} onDone={onDone} />;
    case "update_asked":
      return open("todo.tasks.update.write");
    case "close_asked":
      return <CloseAskedActions it={it} onDone={onDone} open={open("todo.s.open", true)} />;
    case "meeting_proposal":
      return <MeetingProposalActions it={it} onDone={onDone} />;
    case "risk_assess":
      return open("todo.tasks.risk.assess");
    case "risk_treat":
      return open("todo.tasks.risk.treat");
    case "risk_treatment_late":
      return open("todo.tasks.risk.treatmentLate");
    case "risk_review":
      return open("todo.tasks.risk.review");
    case "meeting_agenda":
      return open("todo.tasks.meeting.agenda");
    case "meeting_convene":
      return open("todo.tasks.meeting.convene");
    case "meeting_record":
      return open("todo.tasks.meeting.record");
    case "meeting_minutes":
      return open("todo.tasks.meeting.minutes");
    case "meeting_approve":
      return open("todo.tasks.meeting.approve");
    case "audit_watch":
      return open("todo.tasks.audit.open");
    case "waiting_approval":
      return <WaitingActions it={it} onDone={onDone} />;
  }
}

/** «In attesa di altri»: il «Sollecita» di sempre (RemindApproval) e il collegamento alla pagina. La scadenza è già nei chip. */
function WaitingActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const admin = !!useMe().data?.active_tenant?.permissions.some((p) => p === "tenant.admin" || p === "*");
  const refresh = useRefreshTodo();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <RemindApproval
        request={{
          id: it.id,
          stage: it.context ?? "",
          status: "pending",
          amount_cents: null,
          requested_at: it.since ?? "",
          steps: [],
          can_remind: true,
          due_at: null,
          reminded_at: it.reminded_at ?? null,
        }}
        onDone={() => {
          refresh();
          onDone("");
        }}
      />
      <Target it={it} className="btn btn-quiet touch-44 no-underline">
        {/* Chi amministra non aspetta per forza: nella pagina trova i pulsanti per decidere d'ufficio. */}
        {admin ? t("separation.decide") : t("signature.voce.open")}
      </Target>
    </div>
  );
}

/** «Esegui» o «Riprendi»: apre l'esecuzione del caso assegnato (come nella pagina dei cicli). */
function RunTest({ it }: { it: TodoItem }) {
  const t = useT();
  const nav = useNavigate();
  const start = useMutation({
    mutationFn: () => testingApi.startRun(it.id),
    onSuccess: (r) => void nav({ to: "/test/runs/$id", params: { id: r.id } }),
  });
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={start.isPending}
          onClick={() => start.mutate()}
        >
          {t(it.resume ? "todo.s.resume" : "todo.s.run")}
        </button>
        {it.context_id && (
          <Link to="/test/cycles/$id" params={{ id: it.context_id }} className="btn btn-quiet touch-44 no-underline">
            {t("todo.s.open")}
          </Link>
        )}
      </div>
      <ErrorNote error={start.error} />
    </div>
  );
}
