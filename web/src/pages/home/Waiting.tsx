// «Aspettano te»: le tre cose più urgenti fra quelle da fare, nell'ordine di «Da fare».
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { todoApi } from "../../api/todoApi";
import { workApi } from "../../api/workApi";
import { ErrorNote, Loading } from "../../components/ui";
import { fmt, today } from "../../lib/calendar";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { openAssigned, rankTasks, type RankedTask } from "../todo/priorityTasks";

const SHOWN = 3;

export function Waiting() {
  const t = useT();
  const me = useMe().data;
  const todo = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo });
  const work = useQuery({ queryKey: ["work", "me"], queryFn: workApi.mine, enabled: moduleOn(me, "work") });
  const tasks = todo.data
    ? rankTasks(todo.data, openAssigned(work.data?.items ?? []), {
        button: "btn shrink-0 justify-center no-underline sm:min-w-24", // i18n-ok: classi CSS
        open: t("home.waitingOpen"),
      })
    : [];
  const shown = tasks.slice(0, SHOWN);
  const total = todo.data?.counts.total ?? 0;
  return (
    <section aria-labelledby="home-waiting" data-testid="home-waiting">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 pb-1">
        <h2 id="home-waiting" className="m-0 text-[17px] font-bold">
          {t("home.waiting")}
        </h2>
        <Link to="/todo" className="touch-44 inline-flex items-center text-[14px] font-semibold text-accent">
          {shown.length > 0 && total > shown.length && !todo.data?.counts.more
            ? t("home.waitingAll", { count: total })
            : t("home.toTodo")}
        </Link>
      </div>
      <ErrorNote error={todo.error} />
      {todo.isPending && <Loading rows={3} />}
      {todo.data && shown.length === 0 && (
        <p className="m-0 text-muted">{total > 0 ? t("home.waitingOther", { count: total }) : t("home.waitingNone")}</p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {shown.map((x) => (
          <li
            key={x.key}
            className="flex min-w-0 flex-wrap items-center gap-x-5 gap-y-1.5 border-b border-hair py-2 last:border-b-0"
          >
            <span className="flex min-w-0 flex-[1_1_16rem] flex-wrap items-baseline gap-x-3 [overflow-wrap:anywhere]">
              <strong className="font-semibold">{x.title}</strong>
              <span className="text-muted">{x.why}</span>
            </span>
            <Due x={x} />
            {x.go}
          </li>
        ))}
      </ul>
    </section>
  );
}

function Due({ x }: { x: RankedTask }) {
  const t = useT();
  if (!x.due) return x.badge ? <span className="text-[14px] font-semibold text-danger">{x.badge}</span> : null;
  const day = x.due.slice(0, 10);
  const date = fmtDate(day, { day: "numeric", month: "long" });
  if (day > fmt(today()) && !x.late) return <span className="text-[14px]">{t("home.waitingDue", { date })}</span>;
  return (
    <span className="text-[14px] font-semibold text-danger">
      {day === fmt(today()) ? t("home.waitingToday") : t("home.waitingLate", { date })}
    </span>
  );
}
