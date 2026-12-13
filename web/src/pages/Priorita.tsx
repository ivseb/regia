import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import type { Todo } from "../dafareApi";
import type { MyItem } from "../workApi";
import { isoDay } from "../tempoApi";
import { Target } from "./DaFareSezioni";
import { SECTION_ID } from "./DaFareParti";
import { lookup, tr as t } from "../i18n/core";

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
export function Focus({ data, work }: { data: Todo; work: MyItem[] }) {
  const today = isoDay(new Date());
  const button =
    "touch-44 inline-flex shrink-0 items-center font-semibold text-accent underline";
  const tasks: Task[] = [];
  const open = t("dafare.focus.go") + " →";
  for (const d of data.decisions) {
    tasks.push({
      key: d.element_key || d.step_id,
      title: d.title,
      why:
        t("dafare.focus.approve") +
        (d.mandatory ? " · " + t("dafare.focus.required") : ""),
      impact: d.mandatory ? 40 : 32,
      go: (
        <a href={"#" + SECTION_ID.decisions} className={button}>
          {open}
        </a>
      ),
    });
  }
  for (const v of data.reviews) {
    tasks.push({
      key: v.key,
      title: v.title,
      why:
        t("dafare.focus.review") +
        (v.mandatory ? " · " + t("dafare.focus.required") : ""),
      impact: v.mandatory ? 35 : 10,
      due: v.due_on,
      late: v.late_days > 0,
      go: (
        <Link to="/valutazioni/$key" params={{ key: v.key }} className={button}>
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
        (!it.key &&
          !it.context_id &&
          !it.parent_key &&
          !["reading", "document", "waiver"].includes(it.kind))
      )
        continue;
      const why =
        it.step?.label ||
        lookup(`dafare.s.kind.${it.kind}`) ||
        lookup(`ondata.compiti.kind.${it.kind}`) ||
        t("dafare.focus.assigned");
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
      why: t("dafare.focus.assigned"),
      due: it.due,
      impact: it.priority === "high" ? 20 : 8,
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
          ? t("dafare.focus.critical")
          : late
            ? t("dafare.focus.overdue")
            : x.due === today
              ? t("dafare.focus.today")
              : "",
      };
    })
    .sort(
      (a, b) =>
        b.score - a.score || (a.due || "9999").localeCompare(b.due || "9999"),
    );
  const selected = ranked
    .filter((x, i) => ranked.findIndex((y) => y.key === x.key) === i)
    .slice(0, 3);
  if (!selected.length) return null;
  return (
    <aside
      className="min-w-0 rounded-lg border border-hair bg-sel/30 px-4 py-3"
      aria-label={t("dafare.focus.top")}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="m-0 text-base font-bold">{t("dafare.focus.top")}</h2>
        <details className="text-[13px] text-muted">
          <summary className="cursor-pointer text-accent">
            {t("dafare.focus.explain")}
          </summary>
          <p className="max-w-xl">{t("dafare.focus.method")}</p>
        </details>
      </div>
      <ol className="m-0 mt-2 grid list-none gap-2 p-0 lg:grid-cols-3">
        {selected.map((x, i) => (
          <li
            className="flex min-w-0 flex-col gap-1 rounded-md border border-hair bg-bg px-3 py-2"
            key={x.key}
          >
            <div className="flex flex-wrap items-baseline gap-1 text-[12px]">
              <b className="text-accent">0{i + 1}</b>
              <span className="text-muted">{x.why}</span>
            </div>
            <strong
              className="line-clamp-2 text-sm [overflow-wrap:anywhere]"
              title={x.title}
            >
              {x.title}
            </strong>
            <div className="mt-auto flex flex-wrap items-center justify-between gap-1 text-[13px]">
              <span
                className={
                  x.score >= 300 ? "font-semibold text-danger" : "text-muted"
                }
              >
                {x.badge}{" "}
                {x.due || (!x.badge && x.key.length < 24 ? x.key : "")}
              </span>
              {x.go}
            </div>
          </li>
        ))}
      </ol>
    </aside>
  );
}
