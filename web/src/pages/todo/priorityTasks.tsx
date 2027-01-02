// Che cosa fare per primo fra le cose da fare: l'ordine è lo stesso in «Da fare» e nella pagina iniziale.
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import type { Todo } from "../../api/todoApi";
import type { MyItem } from "../../api/workApi";
import { isoDay } from "../../api/tempoApi";
import { Target } from "./TodoSections";
import { SECTION_ID } from "./TodoParts";
import { lookup, tr as t } from "../../i18n/core";
import { workImpact } from "./workImpact";

type Task = {
  key: string;
  title: string;
  why: string;
  due?: string | null;
  late?: boolean;
  impact?: number;
  critical?: boolean;
  go: ReactNode;
};
/** La voce con il suo peso e, se è urgente, la parola che lo dice. */
export type RankedTask = Task & { score: number; badge: string };

/** Come si presenta il collegamento di ogni voce; onTodo: la pagina è già «Da fare». */
type Look = { button: string; open: string; onTodo?: boolean };

/** Le cose da fare dalla più urgente: critiche, scadute, di oggi, poi per importanza. Ogni voce compare una volta. */
export function rankTasks(data: Todo, work: MyItem[], { button, open, onTodo }: Look): RankedTask[] {
  const today = isoDay(new Date());
  const tasks: Task[] = [];
  for (const d of data.decisions) {
    tasks.push({
      key: d.element_key || d.step_id,
      title: d.title,
      why: t("todo.focus.approve") + (d.mandatory ? " · " + t("todo.focus.required") : ""),
      impact: d.mandatory ? 40 : 32,
      go: onTodo ? (
        <a href={"#" + SECTION_ID.decisions} className={button}>
          {open}
        </a>
      ) : (
        <Link to="/todo" hash={SECTION_ID.decisions} className={button}>
          {open}
        </Link>
      ),
    });
  }
  for (const v of data.reviews) {
    tasks.push({
      key: v.key,
      title: v.title,
      why: t("todo.focus.review") + (v.mandatory ? " · " + t("todo.focus.required") : ""),
      impact: v.mandatory ? 35 : 10,
      due: v.due_on,
      late: v.late_days > 0,
      go: (
        <Link to="/assessments/$key" params={{ key: v.key }} className={button}>
          {open}
        </Link>
      ),
    });
  }
  for (const group of [
    data.deadlines,
    data.projects,
    data.tests,
    data.requests,
    data.risks,
    data.meetings,
    data.security,
    data.audit,
    data.checks,
    data.readings,
  ]) {
    for (const it of group ?? []) {
      if (
        it.step?.blocked?.length ||
        it.kind === "waiting_approval" ||
        (!it.key && !it.context_id && !it.parent_key && !["reading", "document", "waiver"].includes(it.kind))
      )
        continue;
      const why =
        it.step?.label ||
        lookup(`todo.s.kind.${it.kind}`) ||
        lookup(`todo.tasks.kind.${it.kind}`) ||
        t("todo.focus.assigned");
      tasks.push({
        key: it.key || it.id,
        title: it.title,
        why,
        due: it.due?.slice(0, 10),
        late: it.late,
        critical: it.severity === "critical",
        impact: it.severity === "high" ? 30 : it.step ? 16 : 6,
        go: (
          <Target it={it} className={button}>
            {open}
          </Target>
        ),
      });
    }
  }
  for (const it of work)
    tasks.push({
      key: it.key,
      title: it.title,
      why: t("todo.focus.assigned"),
      due: it.due,
      impact: workImpact(it.priority_urgency),
      go: (
        <Link to="/e/$key" params={{ key: it.key }} className={button}>
          {open}
        </Link>
      ),
    });
  const ranked = tasks
    .map((x) => {
      const late = x.late || (!!x.due && x.due < today);
      const weight = x.critical ? 400 : late ? 300 : x.due === today ? 200 : 0;
      return {
        ...x,
        score: weight + (x.impact ?? 0),
        badge: x.critical
          ? t("todo.focus.critical")
          : late
            ? t("todo.focus.overdue")
            : x.due === today
              ? t("todo.focus.today")
              : "",
      };
    })
    .sort((a, b) => b.score - a.score || (a.due || "9999").localeCompare(b.due || "9999"));
  return ranked.filter((x, i) => ranked.findIndex((y) => y.key === x.key) === i);
}

/** Il lavoro assegnato ancora aperto, dalla scadenza più vicina. */
export function openAssigned(items: MyItem[]): MyItem[] {
  return items
    .filter((i) => i.category !== "done" && i.category !== "cancelled")
    .sort((a, b) => (a.due ?? "9999").localeCompare(b.due ?? "9999") || a.key.localeCompare(b.key));
}
