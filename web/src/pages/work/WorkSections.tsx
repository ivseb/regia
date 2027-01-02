// Blocchi del work management nella pagina di dettaglio (ElementPage): epic dei team con
// l'avanzamento su richiesta, impatto ed epic; assegnatario, sprint e ore per story, task e
// bug. Ogni blocco si mostra solo per i tipi a cui serve.
import { LAVORO } from "./DeveloperWork";
import { EntitySelect } from "../../components/select";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../api";
import { useCanWrite } from "../../components/fields";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { ProgressBar, TimeLogForm } from "../../components/work-ui";
import { fmtMinutes, workApi } from "../../api/workApi";
import { useT } from "../../i18n/react";
import { useTypeNames, useWorkTypes } from "../../api/typesApi";
import { DueRow, LabelsRow } from "./ManageableWork";
import { loc } from "../../i18n/format";
import { ModuleChip } from "../../components/moduleIcon";
import { InProduction } from "./InProduction";

function Side({
  title,
  aside,
  open = true,
  children,
}: {
  title: string;
  aside?: ReactNode;
  open?: boolean;
  children: ReactNode;
}) {
  return (
    <details open={open} className="group flex flex-col">
      <summary className="flex cursor-pointer list-none items-baseline justify-between border-b-2 border-rule pb-1.5 [&::-webkit-details-marker]:hidden">
        <span className="label m-0">
          <span aria-hidden="true" className="mr-1.5 inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          <ModuleChip module="work" size="sm" className="mr-1.5 align-middle" />
          {title}
        </span>
        {aside}
      </summary>
      <div className="flex flex-col gap-2 pt-2">{children}</div>
    </details>
  );
}

/**
 * Colonna laterale: delivery (epic e avanzamento), lavoro (assegnatario, sprint) e ore.
 * `part` ne mostra una metà sola: nei tipi di lavoro chi lo fa e in quale sprint stanno in cima alla colonna,
 * le ore più sotto.
 */
export function WorkSidebar({
  detail,
  narrow,
  part,
}: {
  detail: ElementDetail;
  narrow: boolean;
  part?: "lavoro" | "ore";
}) {
  const el = detail.element;
  const key = el.key || el.id;
  const workTypes = useWorkTypes();
  const hoursOn = moduleOn(useMe().data, "timesheet");
  // Progetti: sulle attività e sui work package si registrano le ore (gli epic li mostra la scheda «Dettagli»).
  const planItem = el.type === "work_package" || el.type === "plan_activity";
  if (!["business_request", "impact"].includes(el.type) && !workTypes.isWork(el.type) && !planItem) return null;
  return (
    <>
      {part !== "ore" && !planItem && (
        <DeliveryBlock
          refKey={key}
          detail={detail}
          open={!["business_request", "impact"].includes(el.type) && !narrow}
        />
      )}
      {hoursOn && part !== "lavoro" && (workTypes.isWork(el.type) || planItem) && (
        <TimeBlock refKey={key} open={!narrow} listOnly={LAVORO.includes(el.type)} />
      )}
    </>
  );
}

function DeliveryBlock({ refKey, detail, open }: { refKey: string; detail: ElementDetail; open: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const el = detail.element;
  const canWrite = useCanWrite(detail);
  const workTypes = useWorkTypes();
  const del = useQuery({ queryKey: ["work", "delivery", refKey], queryFn: () => workApi.delivery(refKey) });
  const members = useQuery({
    queryKey: ["members"],
    queryFn: api.members,
    staleTime: 300_000,
    enabled: el.type !== "business_request" && el.type !== "impact",
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["work"] });
    qc.invalidateQueries({ queryKey: ["element", refKey] });
    qc.invalidateQueries({ queryKey: ["links", refKey] });
    qc.invalidateQueries({ queryKey: ["activity"] });
  };
  const epic = useSingleSubmission({ mutationFn: () => workApi.createEpic(refKey), onSuccess: refresh });
  const assign = useMutation({ mutationFn: (m: string) => workApi.assign(refKey, m), onSuccess: refresh });
  const reparent = useMutation({ mutationFn: (p: string) => workApi.setParent(refKey, p), onSuccess: refresh });
  const d = del.data;
  if (!d) return del.error ? <ErrorNote error={del.error} /> : null;
  // Nessun epic e nessun modo di crearne uno qui: la sezione non compare.
  if ((d.kind === "request" || d.kind === "impact") && d.epics.length === 0 && !d.can_create_epic) return null;
  const isItem = d.kind === "item" || d.kind === "epic";
  // «Epica» o «Story» se il genitore può essere di un solo tipo, altrimenti «Appartiene a».
  const parentLabel =
    d.parent_types?.length === 1 && d.parent_types[0] === "epic"
      ? t("links.parent.epic")
      : d.parent_types?.length === 1 && d.parent_types[0] === "story"
        ? t("links.parent.story")
        : t("links.parent.any");
  const title =
    d.kind === "request"
      ? t("work.worksections.epicsTeams")
      : d.kind === "impact"
        ? t("work.worksections.epicTeam")
        : t("work.worksections.work");
  return (
    <Side
      title={title}
      open={open}
      aside={
        d.progress ? (
          <span className="font-mono text-[11.5px] text-muted tabular">
            {d.progress.percent.toLocaleString(loc())}%
          </span>
        ) : undefined
      }
    >
      {isItem && (
        <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]">
          <dt className="border-b border-hair py-2 text-muted" data-rimedio="field:assegnatario">
            {t("work.worksections.assignee")}
          </dt>
          <dd className="m-0 border-b border-hair py-1">
            {canWrite ? (
              <EntitySelect
                kind="member"
                noneLabel={t("work.worksections.none")}
                aria-label={t("work.worksections.assignee")}
                className="field py-1"
                value={el.assignee_id ?? ""}
                onChange={(v) => assign.mutate(v)}
              />
            ) : (
              (members.data?.items.find((m) => m.id === el.assignee_id)?.display_name ?? "—")
            )}
          </dd>
          {d.kind === "item" && d.parent_types && d.parent_types.length > 0 && d.space && (canWrite || d.parent) && (
            <>
              <dt className="border-b border-hair py-2 text-muted">{parentLabel}</dt>
              <dd className="m-0 min-w-0 border-b border-hair py-1">
                {canWrite ? (
                  <EntitySelect
                    kind="element"
                    types={d.parent_types}
                    space={d.space.key}
                    noneLabel={t("links.parent.none")}
                    aria-label={parentLabel}
                    className="field py-1"
                    value={el.parent_id ?? ""}
                    hints={
                      el.parent_id && d.parent ? { [el.parent_id]: `${d.parent.key} ${d.parent.title}` } : undefined
                    }
                    onChange={(v) => reparent.mutate(v)}
                  />
                ) : d.parent ? (
                  <Link
                    to="/e/$key"
                    params={{ key: d.parent.key }}
                    className="break-words no-underline hover:underline"
                  >
                    {d.parent.key} {d.parent.title}
                  </Link>
                ) : null}
              </dd>
            </>
          )}
          {d.kind === "item" && (
            <>
              <dt className="border-b border-hair py-2 text-muted">{t("work.worksections.sprint")}</dt>
              <dd className="m-0 border-b border-hair py-2">
                {d.sprint ? (
                  <Link to="/e/$key" params={{ key: d.sprint.key }} className="no-underline hover:underline">
                    {d.sprint.title} <span className="text-[12px] text-muted">· {d.sprint.state}</span>
                  </Link>
                ) : (
                  <span className="text-muted">{t("work.worksections.backlogLower")}</span>
                )}
              </dd>
            </>
          )}
          {d.kind === "item" && <DueRow detail={detail} onDone={refresh} />}
          <LabelsRow detail={detail} />
          {d.space && (
            <>
              <dt className="border-b border-hair py-2 text-muted">{t("work.worksections.space")}</dt>
              <dd className="m-0 flex gap-3 border-b border-hair py-2">
                <Link
                  to="/delivery/board"
                  search={{ space: d.space.key }}
                  className="text-accent no-underline hover:underline"
                >
                  {t("work.worksections.board", { key: d.space.key })}
                </Link>
                <Link
                  to="/delivery/backlog"
                  search={{ space: d.space.key }}
                  className="text-accent no-underline hover:underline"
                >
                  {t("work.worksections.backlog")}
                </Link>
              </dd>
            </>
          )}
        </dl>
      )}
      <ErrorNote error={assign.error} />
      <ErrorNote error={reparent.error} />
      {d.space && canWrite && childTypesOf(el.type, d.kind, workTypes.creatable).length > 0 && (
        <AddChild
          parentKey={refKey}
          spaceKey={d.space.key}
          types={childTypesOf(el.type, d.kind, workTypes.creatable)}
          onDone={refresh}
        />
      )}
      {d.kind === "epic" && d.progress && (
        <div className="flex flex-col gap-1">
          <ProgressBar
            percent={d.progress.percent}
            label={t("work.worksections.progress", { percent: d.progress.percent })}
          />
          <span className="text-[12px] text-muted">
            {t("work.worksections.storiesClosed", { done: d.progress.done, total: d.progress.total })}
          </span>
          <InProduction refKey={refKey} />
        </div>
      )}
      {(d.kind === "request" || d.kind === "impact") && (
        <>
          {d.progress && d.epics.length > 1 && (
            <div className="flex flex-col gap-1">
              <ProgressBar
                percent={d.progress.percent}
                label={t("work.worksections.progressTotal", { percent: d.progress.percent })}
              />
              <span className="text-[12px] text-muted">
                {t("work.worksections.storiesClosedIn", {
                  done: d.progress.done,
                  total: d.progress.total,
                  epics: d.progress.epics,
                })}
              </span>
            </div>
          )}
          {d.epics.length === 0 && (
            <p className="m-0 text-[12.5px] text-muted">
              {d.kind === "request" ? t("work.worksections.noEpicRequest") : t("work.worksections.noEpicImpact")}
            </p>
          )}
          <ul className="m-0 flex list-none flex-col gap-2.5 p-0">
            {d.epics.map((e) => (
              <li key={e.id} className="flex flex-col gap-1">
                <span className="flex min-w-0 items-baseline gap-1.5 text-[13px]">
                  <Link
                    to="/e/$key"
                    params={{ key: e.key }}
                    className={`shrink-0 font-mono text-[12px] no-underline hover:underline ${e.state_category === "done" ? "text-muted line-through" : "text-accent"}`}
                  >
                    {e.key}
                  </Link>
                  <span className="min-w-0 break-words" title={e.title}>
                    {e.team ?? e.space_key}
                    {e.application ? ` · ${e.application}` : ""}
                  </span>
                  <span className="ml-auto shrink-0 text-[11.5px] text-muted">{e.state}</span>
                </span>
                <ProgressBar percent={e.progress.percent} label={`${e.key}: ${e.progress.percent}%`} />
              </li>
            ))}
          </ul>
          {d.can_create_epic && (
            <>
              <button className="btn self-start" disabled={epic.isPending} onClick={() => epic.mutate()}>
                {t("work.worksections.createEpic")}
              </button>
              <ErrorNote error={epic.error} />
            </>
          )}
        </>
      )}
    </Side>
  );
}

/**
 * I tipi che si aggiungono come figli dalla scheda: sotto l'epica story, bug e i tipi nuovi (il task sta sotto una story o
 * un bug); sotto una story o un bug il task. Sono gli stessi vincoli del server (parentTypesOf).
 */
function childTypesOf(type: string, kind: string, creatable: string[]): string[] {
  if (kind === "epic") return creatable.filter((k) => k !== "epic" && k !== "task");
  if (kind === "item" && (type === "story" || type === "bug")) return creatable.filter((k) => k === "task");
  return [];
}

/**
 * «Aggiungi story» (o bug, o task) sulla scheda: il lavoro nasce qui, nello spazio del genitore, senza dover
 * sapere in che spazio andare. Con più tipi possibili si sceglie il tipo.
 */
function AddChild({
  parentKey,
  spaceKey,
  types,
  onDone,
}: {
  parentKey: string;
  spaceKey: string;
  types: string[];
  onDone: () => void;
}) {
  const t = useT();
  const tn = useTypeNames();
  const [title, setTitle] = useState("");
  const [type, setType] = useState(types[0]);
  const kind = types.includes(type) ? type : types[0];
  const name = tn.lower(kind);
  const add = useSingleSubmission({
    mutationFn: () => workApi.createItem(spaceKey, { type: kind, title: title.trim(), parent: parentKey }),
    onSuccess: () => {
      setTitle("");
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-1.5"
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim()) add.mutate();
      }}
    >
      {types.length > 1 && (
        <div role="group" aria-label={t("work.gestibile.addChildType")} className="flex flex-wrap gap-1.5">
          {types.map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={k === kind}
              className={`btn touch-44 py-1 text-[12.5px] ${k === kind ? "bg-sel font-semibold" : ""}`}
              onClick={() => setType(k)}
            >
              {tn.name(k)}
            </button>
          ))}
        </div>
      )}
      <label className="flex flex-col gap-1">
        <span className="text-[12.5px] text-muted">{t("work.gestibile.addChild", { type: name })}</span>
        <input
          className="field py-1"
          value={title}
          placeholder={t("work.gestibile.addChildPlaceholder", { type: name })}
          onChange={(e) => setTitle(e.target.value)}
        />
      </label>
      <button className="btn touch-44 self-start py-1 text-[12.5px]" disabled={!title.trim() || add.isPending}>
        {t("work.gestibile.addChildButton", { type: name })}
      </button>
      <ErrorNote error={add.error} />
    </form>
  );
}

/** listOnly: totale e «Registra ore» stanno già in alto (RecordHours), qui resta l'elenco di chi ha registrato. */
function TimeBlock({ refKey, open, listOnly }: { refKey: string; open: boolean; listOnly: boolean }) {
  const tr = useT();
  const qc = useQueryClient();
  const t = useQuery({ queryKey: ["work", "time", refKey], queryFn: () => workApi.time(refKey) });
  const [adding, setAdding] = useState(false);
  const [all, setAll] = useState(false);
  const remove = useMutation({
    mutationFn: (id: string) => workApi.deleteTime(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["work", "time", refKey] }),
  });
  const d = t.data;
  if (!d) return t.error ? <ErrorNote error={t.error} /> : null;
  if (d.entries.length === 0 && (listOnly || (d.total_minutes === 0 && !d.can_log))) return null;
  return (
    <Side
      title={tr("work.worksections.hoursWorked")}
      open={open}
      aside={<span className="font-mono text-[11.5px] text-muted tabular">{fmtMinutes(d.total_minutes)}</span>}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {tr("work.worksections.here")} <span className="font-mono text-fg tabular">{fmtMinutes(d.minutes)}</span>
        {d.total_minutes > d.minutes && (
          <>
            {" "}
            · {tr("work.worksections.withChildren")}{" "}
            <span className="font-mono text-fg tabular">{fmtMinutes(d.total_minutes)}</span>
          </>
        )}
        {d.estimate != null && (
          <>
            {" "}
            · {tr("work.worksections.estimate")}{" "}
            <span className="font-mono text-fg tabular">{fmtMinutes(d.estimate)}</span>
          </>
        )}
      </p>
      {d.entries.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0 text-[12.5px]">
          {(all ? d.entries : d.entries.slice(0, 8)).map((e) => (
            <li key={e.id} className="flex items-baseline gap-2 border-b border-hair py-1">
              <span className="w-[72px] shrink-0 text-muted tabular">
                {new Date(e.date + "T00:00:00").toLocaleDateString(loc(), { day: "numeric", month: "short" })}
              </span>
              <span className="min-w-0 flex-1 break-words" title={e.text ?? undefined}>
                {e.member}
                {e.text ? <span className="text-muted"> · {e.text}</span> : null}
              </span>
              <span className="font-mono tabular">{fmtMinutes(e.minutes)}</span>
              {e.mine && (
                <button
                  className="text-muted hover:text-danger"
                  aria-label={tr("work.worksections.deleteEntry", { time: fmtMinutes(e.minutes), date: e.date })}
                  onClick={() => remove.mutate(e.id)}
                >
                  ×
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {!all && d.entries.length > 8 && (
        <button className="self-start text-[12.5px] text-accent underline" onClick={() => setAll(true)}>
          {tr("work.worksections.showAllHours", { count: d.entries.length })}
        </button>
      )}
      {d.partial && <p className="m-0 text-[12.5px] text-muted">{tr("work.worksections.hoursPartial")}</p>}
      <ErrorNote error={remove.error} />
      {d.can_log &&
        !listOnly &&
        (adding ? (
          <TimeLogForm refKey={refKey} compact onDone={() => setAdding(false)} />
        ) : (
          <button className="btn self-start py-1" onClick={() => setAdding(true)}>
            {tr("work.worksections.logHours")}
          </button>
        ))}
    </Side>
  );
}
