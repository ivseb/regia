// «Da fare», i soldi dei lavori approvati: quelli chiesti in più da mandare alla firma (chi gestisce i budget), quelli rimasti
// sulla richiesta di un progetto annullato (chi la cura) e i giorni in più da mettere nel piano (chi guida il progetto).
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { moneyAskApi } from "../../api/moneyAskApi";
import { returnApi } from "../../api/sendbackApi";
import type { TodoItem } from "../../api/todoApi";
import { announceRemedy } from "../../components/Remedy";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { blockedText } from "../budget/MoneyAsks";
import { useRefreshTodo, type DoneMsg } from "./TodoParts";

const KINDS: TodoItem["kind"][] = ["money_ask", "money_held", "plan_days"];
export const isMoneyTodo = (it: TodoItem) => KINDS.includes(it.kind);

/** Che cosa chiede la voce. */
export function MoneyTodoKind({ it }: { it: TodoItem }) {
  const t = useT();
  if (it.kind === "money_ask") return <>{t("moneyAsk.todo.ask")}</>;
  if (it.kind === "money_held") return <>{t("moneyAsk.todo.held")}</>;
  return <>{t("moneyAsk.todo.days", { count: it.days ?? 0 })}</>;
}

/** Il motivo di chi ha chiesto e, se la voce è ferma, perché. */
export function MoneyTodoNote({ it }: { it: TodoItem }) {
  const t = useT();
  return (
    <>
      {it.note && <p className="m-0 text-[12.5px] break-words text-muted">«{it.note}»</p>}
      {it.blocked && (
        <p className="m-0 text-[12.5px]" data-testid="dafare-soldi-fermi">
          {t("moneyAsk.stuckWhy", { why: blockedText(it.blocked) })}
        </p>
      )}
    </>
  );
}

export function MoneyTodoActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  if (it.kind === "money_ask") return <AskActions it={it} onDone={onDone} />;
  if (it.kind === "plan_days") return <DaysActions it={it} onDone={onDone} />;
  return <HeldAction it={it} />;
}

function HeldAction({ it }: { it: TodoItem }) {
  const t = useT();
  return (
    <Link to="/e/$key" params={{ key: it.context_key ?? "" }} className="btn touch-44 self-start no-underline">
      {t("moneyAsk.todo.free")}
      <span className="sr-only"> «{it.title}»</span>
    </Link>
  );
}

function DaysActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const done = useMutation({
    mutationFn: () => returnApi.planUpdated(it.id),
    onSuccess: () => {
      onDone(t("moneyAsk.todo.planDoneMsg", { key: it.key ?? it.title }));
      refresh();
    },
  });
  return (
    <div className="flex flex-wrap gap-2">
      <Link
        to="/e/$key"
        params={{ key: it.key ?? "" }}
        search={{ tab: "plan" }}
        className="btn btn-primary touch-44 no-underline"
      >
        {t("moneyAsk.todo.openPlan")}
      </Link>
      <button type="button" className="btn touch-44" disabled={done.isPending} onClick={() => done.mutate()}>
        {t("moneyAsk.todo.planDone")}
      </button>
      <ErrorNote error={done.error} />
    </div>
  );
}

type Closing = "" | "refuse" | "included";

function AskActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [closing, setClosing] = useState<Closing>("");
  const key = it.key ?? it.title;
  const send = useMutation({
    mutationFn: () => moneyAskApi.send(it.id),
    // Se non può ancora partire la voce resta qui, con il motivo di adesso.
    onSuccess: (r) => {
      if (r.status === "submitted") onDone(t("moneyAsk.todo.sent", { key }));
      refresh();
    },
  });
  const still = send.data?.status === "to_send" ? send.data.blocked : null;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={send.isPending}
          onClick={() => send.mutate()}
          data-testid="soldi-manda"
        >
          {t("moneyAsk.todo.send")}
        </button>
        <Link
          to="/e/$key"
          params={{ key: it.key ?? "" }}
          search={{ tab: "details" }}
          className="btn touch-44 no-underline"
          onClick={() => announceRemedy({ kind: "budget" })}
        >
          {t("moneyAsk.todo.openBudget")}
        </Link>
        <button type="button" className="btn btn-quiet touch-44" onClick={() => setClosing("included")}>
          {t("moneyAsk.todo.included")}
        </button>
        <button
          type="button"
          className="btn btn-quiet touch-44"
          onClick={() => setClosing("refuse")}
          data-testid="soldi-rifiuta"
        >
          {t("moneyAsk.todo.refuse")}
        </button>
      </div>
      {still && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {blockedText(still)}
        </p>
      )}
      <ErrorNote error={send.error} />
      {closing && (
        <CloseAsk
          key={closing}
          id={it.id}
          included={closing === "included"}
          onCancel={() => setClosing("")}
          onClosed={() => {
            onDone(t("moneyAsk.todo.closed", { key }));
            refresh();
          }}
        />
      )}
    </div>
  );
}

function CloseAsk({
  id,
  included,
  onCancel,
  onClosed,
}: {
  id: string;
  included: boolean;
  onCancel: () => void;
  onClosed: () => void;
}) {
  const t = useT();
  const [note, setNote] = useState("");
  const close = useMutation({ mutationFn: () => moneyAskApi.close(id, note.trim(), included), onSuccess: onClosed });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (note.trim() && !close.isPending) close.mutate();
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-2 border-l-[3px] border-flag pl-3">
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label text-muted">{t("moneyAsk.todo.note")}</span>
        <input
          autoFocus
          className="field"
          required
          maxLength={2000}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          data-testid="soldi-nota"
        />
        <span className="text-[12.5px] text-muted">{t("moneyAsk.todo.noteHint")}</span>
      </label>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={!note.trim() || close.isPending}>
          {t(included ? "moneyAsk.todo.confirmIncluded" : "moneyAsk.todo.confirmRefuse")}
        </button>
        <button type="button" className="btn btn-quiet touch-44" onClick={onCancel}>
          {t("moneyAsk.todo.cancel")}
        </button>
      </div>
      <ErrorNote error={close.error} />
    </form>
  );
}
