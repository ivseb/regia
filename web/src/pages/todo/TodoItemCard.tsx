import { Link } from "@tanstack/react-router";
import { useStateName } from "../../lib/stateLabels";
import { useT } from "../../i18n/react";
import { lookup, type Key } from "../../i18n/core";
import type { TodoItem } from "../../api/todoApi";
import { Card, CardRow, type DoneMsg } from "./TodoParts";
import { dutyName } from "../../lib/whoDoesWhat";
import { isMoneyTodo, MoneyTodoKind, MoneyTodoNote } from "./MoneyTodo";
import { Context, Chips } from "./TodoItemDetails";
import { TodoItemActions } from "./TodoItemActions";
import { Target } from "./TodoTarget";

// Ogni scheda ha una voce principale. Solo le notifiche dello stesso incidente possono condividerla.
export type TodoItemGroup = [TodoItem, ...TodoItem[]];

export function TodoItemCard({ items, onDone }: { items: TodoItemGroup; onDone: (msg: DoneMsg) => void }) {
  const it = items[0];
  const grouped = items.length > 1;
  const t = useT();
  const name = it.kind === "coverage" ? t("whoDoesWhat.tab") : (it.key ?? it.title);
  return (
    <Card label={name}>
      <CardRow
        main={
          <div className="flex flex-col gap-0.5" data-testid={grouped ? undefined : `dafare-${it.kind}`}>
            {/* Chiave e titolo nella stessa riga di testo: sul telefono il titolo è alto 44 px senza allargare la riga. */}
            <span className="block [&>*]:mr-2.5">
              {it.key && it.kind !== "test" && it.kind !== "test_cycle" && (
                <Target
                  it={it}
                  className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
                >
                  {it.key}
                </Target>
              )}
              <Target
                it={it}
                className="text-[15px] font-semibold text-fg no-underline hover:underline max-md:py-[13px]"
              >
                {grouped ? it.title : itemTitle(it, t)}
              </Target>
              {grouped && (
                <span className="text-[12px] font-semibold text-muted">{lookup(`todo.s.kind.${it.kind}`)}</span>
              )}
            </span>
            {grouped ? <IncidentNotifications items={items} /> : <ItemDetails it={it} />}
          </div>
        }
        actions={<TodoItemActions it={it} onDone={onDone} />}
      />
    </Card>
  );
}

function itemTitle(it: TodoItem, t: ReturnType<typeof useT>) {
  switch (it.kind) {
    case "coverage":
      return t("whoDoesWhat.todo.title", { count: Number(it.note ?? 0) });
    case "area_budget":
      return t("budgetAreas.todo.title", { area: it.title });
    case "installment_due":
      return t("projectMoney.todo.title", { project: it.title });
    default:
      return it.title || it.key;
  }
}

function IncidentNotifications({ items }: { items: TodoItem[] }) {
  const stateName = useStateName();
  return (
    <ul className="m-0 flex list-none flex-col gap-1 p-0">
      {items.map((x) => (
        <li key={x.id} className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5" data-testid={`dafare-${x.kind}`}>
          <Context it={x} first />
          <Chips it={x} stateName={stateName} />
        </li>
      ))}
    </ul>
  );
}

function ItemDetails({ it }: { it: TodoItem }) {
  const t = useT();
  const stateName = useStateName();
  return (
    <>
      {/* Seconda riga, in piccolo: che cosa chiede · da quanto aspetta · fase. */}
      <span className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
        <span>
          <span className="text-[12px] font-semibold text-muted">
            <ItemKind it={it} />
          </span>
          <Context it={it} />
        </span>
        <Chips it={it} stateName={stateName} />
      </span>
      {it.kind === "resubmit" && it.by && (
        <p className="m-0 text-[12.5px] break-words">
          {it.note ? t("todo.s.sentBack", { by: it.by, note: it.note }) : t("todo.s.sentBackNoNote", { by: it.by })}
        </p>
      )}
      {isMoneyTodo(it) && <MoneyTodoNote it={it} />}
      {it.kind === "breach" && <p className="m-0 text-[12.5px] text-muted">{t("todo.s.breach72")}</p>}
      {it.kind === "coverage" && <p className="m-0 text-[12.5px] text-muted">{t("whoDoesWhat.todo.hint")}</p>}
      {/* Nessuno ha il ruolo: la voce arriva all'amministratore, che lo assegna o decide d'ufficio. */}
      {it.fallback && (
        <p className="m-0 text-[12.5px]" data-testid="dafare-ripiego">
          {t("whoDoesWhat.todo.fallback", { duty: dutyName(it.fallback) })}{" "}
          <Link to="/settings/people" search={{ tab: "duties" }}>
            {t("whoDoesWhat.todo.assign")}
          </Link>
        </p>
      )}
      {(it.kind === "claim" ||
        it.kind === "deliverable" ||
        it.kind === "update_asked" ||
        it.kind === "close_asked" ||
        it.kind === "estimate_decide" ||
        it.kind === "return_decide" ||
        it.kind === "close_decide" ||
        it.kind === "meeting_proposal") &&
        it.note && <p className="m-0 text-[12.5px] break-words text-muted">«{it.note}»</p>}
      {it.questions && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]" data-testid="dafare-domande">
          {it.questions.map((x) => (
            <li key={x.question} className="break-words">
              «{x.question}»{x.by && <span className="text-muted"> · {t("todo.s.askedBy", { name: x.by })}</span>}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function ItemKind({ it }: { it: TodoItem }) {
  const t = useT();
  // Si esplicita subito il blocco, anche per le voci che avrebbero un'etichetta dedicata.
  if (it.step && it.step.blocked.length > 0) return t("todo.s.blockedTitle", { label: it.step.label || it.step.to });
  switch (it.kind) {
    case "close_asked":
      return t("requesterWithdrawal.todo.kind");
    case "meeting_proposal":
      return t("committee.todo.kind");
    case "area_budget":
      return t("budgetAreas.todo.from", { period: it.context ?? "" });
    case "installment_due":
      return t(it.amount_cents ? "projectMoney.todo.outside" : "projectMoney.todo.from", { year: it.context ?? "" });
  }
  if (isMoneyTodo(it)) return <MoneyTodoKind it={it} />;
  return lookup(`todo.s.kind.${it.kind}`) ?? t(`todo.tasks.kind.${it.kind}` as Key);
}
