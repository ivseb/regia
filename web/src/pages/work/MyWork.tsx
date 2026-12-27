// Il mio lavoro: gli elementi assegnati a me in tutti gli spazi (story, task, bug, ma anche
// impatti e valutazioni), raggruppati per fase: prima in corso, poi da fare, poi i chiusi
// degli ultimi sette giorni. In fondo le voci di piano dei progetti in cui la persona lavora
// (work package e attività dei suoi team), su cui registra le ore.
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { moduleOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ElementTitle, ErrorNote, date } from "../../components/ui";
import { COLOR_DOT } from "../../components/fields";
import { TimeLogForm, TypeMark, Dialog } from "../../components/work-ui";
import { BulkBar, SelectBox, useSelection } from "../../components/BulkBar";
import { fmtPoints, workApi, type MyItem } from "../../api/workApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { useTypeNames, useWorkTypes } from "../../api/typesApi";
import { useStateName } from "../../lib/stateLabels";
import { TagChips } from "../../components/tags";

const CATEGORY: Record<string, Key> = {
  in_progress: "work.mywork.cat.in_progress",
  todo: "work.mywork.cat.todo",
  done: "work.mywork.cat.done",
  cancelled: "work.mywork.cat.cancelled",
};
const ORDER = ["in_progress", "todo", "done", "cancelled", ""];
// Voci di piano dei progetti: non sono lavoro dei team, ma le ore si registrano anche lì.
const PLAN = new Set(["work_package", "plan_activity"]);

export function MyWork() {
  const t = useT();
  const tn = useTypeNames();
  const workTypes = useWorkTypes();
  const stateName = useStateName();
  const mine = useQuery({ queryKey: ["work", "me"], queryFn: workApi.mine });
  const hoursOn = moduleOn(useMe().data, "timesheet");
  const [logFor, setLogFor] = useState<{ key: string } | null>(null);
  const [showDone, setShowDone] = useState(false);
  const [filter, setFilter] = useState("");
  const term = filter.trim().toLocaleLowerCase();
  const visible = useMemo(
    () =>
      (mine.data?.items ?? []).filter(
        (it) =>
          (showDone || (it.category !== "done" && it.category !== "cancelled")) &&
          [it.key, it.title, it.state, it.space, it.sprint].join(" ").toLocaleLowerCase().includes(term),
      ),
    [mine.data, term, showDone],
  );
  const workIds = useMemo(() => visible.filter((i) => workTypes.isWork(i.type)).map((i) => i.id), [visible, workTypes]);
  const selection = useSelection(workIds);
  const groups = useMemo(() => {
    const byCat = new Map<string, Map<string, MyItem[]>>();
    for (const it of visible) {
      const cat = ORDER.includes(it.category) ? it.category : "";
      let states = byCat.get(cat);
      if (!states) byCat.set(cat, (states = new Map()));
      states.set(it.state, [...(states.get(it.state) ?? []), it]);
    }
    return ORDER.filter((c) => byCat.has(c)).map((c) => ({ cat: c, states: [...byCat.get(c)!.entries()] }));
  }, [visible]);
  const open = (mine.data?.items ?? []).filter((i) => i.category !== "done" && i.category !== "cancelled").length;
  const plan = useMemo(() => {
    const have = new Set((mine.data?.items ?? []).map((i) => i.id));
    return (mine.data?.plan ?? []).filter(
      (p) =>
        !have.has(p.id) &&
        [p.key, p.title, p.project, p.project_title, p.state].join(" ").toLocaleLowerCase().includes(term),
    );
  }, [mine.data, term]);
  return (
    <>
      <PageHeader path={t("work.mywork.path")} title={t("work.mywork.title")} />
      <div className="flex max-w-5xl flex-col gap-6 px-4 pb-10 md:px-7">
        <p className="m-0 flex flex-wrap items-center gap-x-4 gap-y-1 text-muted">
          <span>{mine.isPending ? t("work.mywork.loading") : t("work.mywork.openCount", { count: open })}</span>
          <label className="flex items-center gap-1.5 text-[12.5px]">
            <input type="checkbox" checked={showDone} onChange={(e) => setShowDone(e.target.checked)} />
            {t("work.mywork.showDone")}
          </label>
          {workIds.length > 0 && <span className="text-[12.5px] text-muted">{t("work.mywork.selectHint")}</span>}
        </p>
        <ErrorNote error={mine.error} />
        {(filter || visible.length > 1 || plan.length > 1) && (
          <input
            type="search"
            className="field max-w-xl"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            aria-label={t("ux.findTask")}
            placeholder={t("ux.findTask")}
          />
        )}
        {term && !visible.length && !plan.length && (
          <p role="status" className="text-muted">
            {t("ux.none")}
          </p>
        )}
        {groups.map((g) => (
          <section
            key={g.cat || "altro"}
            aria-label={t(CATEGORY[g.cat] ?? "work.mywork.cat.other")}
            className="flex flex-col gap-3"
          >
            <h2 className="m-0 border-b-2 border-rule pb-1.5 text-[15px] font-bold">
              {t(CATEGORY[g.cat] ?? "work.mywork.cat.noStage")}
            </h2>
            {g.states.map(([state, items]) => (
              <div key={state} className="flex flex-col">
                <h3 className="label m-0 flex items-baseline gap-2 pb-1 text-muted">
                  {state ? stateName(state) : "—"} <span className="font-mono tabular">{items.length}</span>
                </h3>
                <ul className="m-0 flex list-none flex-col p-0">
                  {items.map((it) => (
                    <li
                      key={it.id}
                      className={`flex min-h-[44px] flex-wrap items-center gap-x-2.5 gap-y-0.5 border-b border-hair py-1.5 ${selection.sel.has(it.id) ? "bg-sel" : ""}`}
                    >
                      {workTypes.isWork(it.type) ? (
                        <SelectBox
                          id={it.id}
                          checked={selection.sel.has(it.id)}
                          label={t("work.mywork.select", { key: it.key })}
                          onToggle={selection.toggle}
                        />
                      ) : (
                        <span className="size-4 shrink-0" aria-hidden="true" />
                      )}
                      <TypeMark type={it.type} />
                      <Link
                        to="/e/$key"
                        params={{ key: it.key }}
                        className="shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
                      >
                        {it.key}
                      </Link>
                      {/* Il titolo apre l'elemento, come la chiave. */}
                      <Link
                        to="/e/$key"
                        params={{ key: it.key }}
                        className="min-w-0 flex-[1_1_240px] break-words text-fg no-underline hover:underline"
                      >
                        <ElementTitle type={it.type} title={it.title} />
                      </Link>
                      {it.tags && it.tags.length > 0 && <TagChips tags={it.tags} />}
                      <span className="flex shrink-0 items-center gap-2.5 text-[12px] text-muted">
                        {it.priority && (
                          <span className="inline-flex items-center gap-1">
                            <span
                              className={`size-2 ${COLOR_DOT[it.priority_color ?? ""] ?? "bg-hair"}`}
                              aria-hidden="true"
                            />
                            {it.priority}
                          </span>
                        )}
                        {it.points != null && (
                          <span className="tinta m-work px-1 font-mono text-fg tabular">
                            {t("work.mywork.points", { points: fmtPoints(it.points) })}
                          </span>
                        )}
                        {it.sprint && (
                          <Link
                            to="/e/$key"
                            params={{ key: it.sprint }}
                            className="font-mono text-muted no-underline hover:text-fg"
                            title="Sprint" /* i18n-ok: termine uguale in inglese */
                          >
                            {t("work.mywork.sprintLink", { key: it.sprint })}
                          </Link>
                        )}
                        {it.due && <span className="tabular">{t("work.mywork.dueBy", { date: date(it.due) })}</span>}
                        <span>{tn.name(it.type, it.type_name)}</span>
                        {hoursOn && (workTypes.isWork(it.type) || PLAN.has(it.type)) && it.category !== "done" && (
                          <button
                            className="touch-44 inline-flex min-h-6 min-w-6 items-center justify-center px-1 text-accent underline"
                            onClick={() => setLogFor(it)}
                          >
                            {t("work.mywork.hours")}
                          </button>
                        )}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </section>
        ))}
        {mine.data && !term && open === 0 && plan.length === 0 && (
          <p className="m-0 text-muted">{t("work.mywork.noOpen")}</p>
        )}
        {/* la prima parte è vuota ma il lavoro c'è, nei progetti: lo dice e porta lì. */}
        {mine.data && open === 0 && plan.length > 0 && (
          <p className="m-0 text-muted" data-testid="mywork-solo-progetti">
            {t("work.mywork.noOpenPlan", { count: plan.length })}{" "}
            <button
              type="button"
              className="text-accent underline"
              onClick={() =>
                document.getElementById("mywork-dai-progetti")?.scrollIntoView({ behavior: "smooth", block: "start" })
              }
            >
              {t("work.mywork.goToProjects")}
            </button>
          </p>
        )}
        {plan.length > 0 && (
          <section
            id="mywork-dai-progetti"
            aria-label={t("work.mywork.fromProjects")}
            className="flex scroll-mt-16 flex-col gap-2"
          >
            <h2 className="m-0 border-b-2 border-rule pb-1.5 text-[15px] font-bold">{t("work.mywork.fromProjects")}</h2>
            <p className="m-0 text-[12.5px] text-muted">
              {t("work.mywork.fromProjectsHint")}
              {hoursOn && <> {t("work.mywork.fromProjectsHours")}</>}
            </p>
            <ul className="m-0 flex list-none flex-col p-0">
              {plan.map((it) => (
                <li
                  key={it.id}
                  className="flex min-h-[44px] flex-wrap items-center gap-x-2.5 gap-y-0.5 border-b border-hair py-1.5"
                >
                  <TypeMark type={it.type} />
                  <Link
                    to="/e/$key"
                    params={{ key: it.key }}
                    className="shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
                  >
                    {it.key}
                  </Link>
                  <span className="min-w-0 flex-[1_1_240px] break-words">{it.title}</span>
                  <span className="flex shrink-0 items-center gap-2.5 text-[12px] text-muted">
                    <Link to="/e/$key" params={{ key: it.project }} className="no-underline hover:text-fg">
                      {it.project_title}
                    </Link>
                    <span>{it.state ? stateName(it.state) : "—"}</span>
                    {hoursOn && (
                      <button
                        className="touch-44 inline-flex min-h-6 min-w-6 items-center justify-center px-1 text-accent underline"
                        onClick={() => setLogFor({ key: it.key })}
                      >
                        {t("work.mywork.hours")}
                      </button>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
      <BulkBar ids={[...selection.sel]} onClear={selection.clear} />
      {logFor && (
        <Dialog title={t("work.mywork.hoursOn", { key: logFor.key })} onClose={() => setLogFor(null)}>
          <TimeLogForm refKey={logFor.key} compact />
        </Dialog>
      )}
    </>
  );
}
