import type { Todo } from "../../api/todoApi";
import type { MyItem } from "../../api/workApi";
import { tr as t } from "../../i18n/core";
import { rankTasks } from "./priorityTasks";

export function Focus({ data, work }: { data: Todo; work: MyItem[] }) {
  const selected = rankTasks(data, work, {
    button: "touch-44 inline-flex shrink-0 items-center font-semibold text-accent underline",
    open: t("todo.focus.go") + " →",
    onTodo: true,
  }).slice(0, 3);
  if (!selected.length) return null;
  return (
    <aside className="min-w-0 rounded-lg border border-hair bg-sel/30 px-4 py-3" aria-label={t("todo.focus.top")}>
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="m-0 text-base font-bold">{t("todo.focus.top")}</h2>
        <details className="text-[13px] text-muted">
          <summary className="cursor-pointer text-accent">{t("todo.focus.explain")}</summary>
          <p className="max-w-xl">{t("todo.focus.method")}</p>
        </details>
      </div>
      <ol className="m-0 mt-2 grid list-none gap-2 p-0 lg:grid-cols-3">
        {selected.map((x, i) => (
          <li className="flex min-w-0 flex-col gap-1 rounded-md border border-hair bg-bg px-3 py-2" key={x.key}>
            <div className="flex flex-wrap items-baseline gap-1 text-[12px]">
              <b className="text-accent">0{i + 1}</b>
              <span className="text-muted">{x.why}</span>
            </div>
            <strong className="line-clamp-2 text-sm [overflow-wrap:anywhere]" title={x.title}>
              {x.title}
            </strong>
            <div className="mt-auto flex flex-wrap items-center justify-between gap-1 text-[13px]">
              <span className={x.score >= 300 ? "font-semibold text-danger" : "text-muted"}>
                {x.badge} {x.due || (!x.badge && x.key.length < 24 ? x.key : "")}
              </span>
              {x.go}
            </div>
          </li>
        ))}
      </ol>
    </aside>
  );
}
