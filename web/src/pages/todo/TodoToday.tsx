import { moduleOn } from "../../modules";
import { useStateName } from "../../lib/stateLabels";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { ElementTitle, ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { SECTION_ID } from "./TodoParts";
import { tempoApi, isoDay, mondayOf, totalText } from "../../api/tempoApi";
import { fmtMinutes, workApi, type MyItem } from "../../api/workApi";
import { useTypeNames } from "../../api/typesApi";

const WORK_TYPES = ["epic", "story", "task", "bug"];

type Timer = { key: string; title: string; startedAt: number };
const timerKey = (member: string) => `regia.timer.${member}`;

function readTimer(member: string): Timer | null {
  try {
    const v = JSON.parse(localStorage.getItem(timerKey(member)) ?? "null");
    return v && typeof v.key === "string" && typeof v.startedAt === "number" ? v : null;
  } catch {
    return null;
  }
}

function writeTimer(member: string, v: Timer | null) {
  try {
    if (v) localStorage.setItem(timerKey(member), JSON.stringify(v));
    else localStorage.removeItem(timerKey(member));
  } catch {
    // Archiviazione non disponibile: il timer vale finché la pagina resta aperta.
  }
}

/** Quante voci del lavoro di oggi stanno in vista in cima a «Da fare». */
const VISIBLE_TODAY = 3;

type TodayProps = { items: MyItem[]; loading: boolean };

export function Today(props: TodayProps) {
  const me = useMe();
  const member = me.data?.active_tenant?.member_id ?? "";
  const hoursOn = moduleOn(me.data, "timesheet");
  // Il cronometro appartiene al membro corrente. Cambiando organizzazione si rilegge solo il suo timer.
  return <TodayWork key={`${member}:${hoursOn}`} {...props} member={member} hoursOn={hoursOn} />;
}

function TodayWork({ items, loading, member, hoursOn }: TodayProps & { member: string; hoursOn: boolean }) {
  const t = useT();
  const stateName = useStateName();
  const tn = useTypeNames();
  const qc = useQueryClient();
  const [timer, setTimer] = useState<Timer | null>(() => (member && hoursOn ? readTimer(member) : null));
  const [now, setNow] = useState(() => new Date());
  // Anche a cronometro spento la scheda deve seguire il cambio di giorno o di settimana.
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), timer ? 15_000 : 60_000);
    return () => window.clearInterval(id);
  }, [timer]);
  const today = isoDay(now);
  const week = mondayOf(today);
  const ts = useQuery({
    queryKey: ["tempo", "timesheet", "oggi", week],
    queryFn: () => tempoApi.timesheet(week),
    staleTime: 15_000,
    enabled: hoursOn,
  });
  const [note, setNote] = useState("");
  const log = useMutation({
    mutationFn: async (tm: Timer) => {
      const stopped = new Date();
      const minutes = Math.max(1, Math.round((stopped.getTime() - tm.startedAt) / 60_000));
      await workApi.logTime(tm.key, { duration: `${minutes}m`, date: isoDay(stopped) });
      return { key: tm.key, minutes };
    },
    onSuccess: (r) => {
      setNote(t("todo.today.logged", { time: fmtMinutes(r.minutes), key: r.key }));
      qc.invalidateQueries({ queryKey: ["tempo"] });
      qc.invalidateQueries({ queryKey: ["todo"] });
      qc.invalidateQueries({ queryKey: ["work"] });
    },
  });
  const stop = () => {
    if (!timer) return;
    const tm = timer;
    writeTimer(member, null);
    setTimer(null);
    log.mutate(tm);
  };
  const start = (it: MyItem) => {
    if (timer) stop();
    const tm = { key: it.key, title: it.title, startedAt: Date.now() };
    writeTimer(member, tm);
    setTimer(tm);
    setNow(new Date(tm.startedAt));
    setNote("");
  };
  const submit = useMutation({
    mutationFn: () => tempoApi.submit(week),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["tempo"] });
      qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  const sheet = ts.data;
  const day = sheet?.days.find((d) => d.date === today);
  const elapsed = timer ? Math.max(0, Math.round((now.getTime() - timer.startedAt) / 60_000)) : 0;
  const canSubmit =
    !!sheet &&
    sheet.settings.require_approval &&
    (sheet.status === "draft" || sheet.status === "rejected") &&
    sheet.total > 0 &&
    sheet.editable;
  // In cima a «Da fare» il lavoro di oggi mostra le prime voci; tutte le altre stanno in «Il mio lavoro»
  // (collegamento «Tutti i …» sotto l'elenco).
  const shown = items.slice(0, VISIBLE_TODAY);
  if (!loading && items.length === 0 && !timer && !sheet?.total) return null;
  return (
    <section
      id={SECTION_ID.today}
      aria-labelledby={`${SECTION_ID.today}-t`}
      className="flex scroll-mt-16 flex-col gap-3"
    >
      <h2 id={`${SECTION_ID.today}-t`} className="label m-0 border-b border-hair py-1">
        {t("todo.stuckOnes.workTitle")}
      </h2>
      {hoursOn && (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2" aria-live="polite">
          {day && (day.capacity > 0 || day.total > 0) && (
            <p className="m-0 text-[15px] font-semibold tabular" data-testid="today-total">
              {day.capacity > 0
                ? t("todo.today.total", { time: totalText(day.total), capacity: totalText(day.capacity) })
                : t("todo.recorded", { time: totalText(day.total) })}
            </p>
          )}
          {canSubmit && (
            <button className="btn" disabled={submit.isPending} onClick={() => submit.mutate()}>
              {t("todo.today.submit")}
            </button>
          )}
          {sheet && sheet.status === "submitted" && (
            <span className="text-[12.5px] text-muted">{t("todo.today.submitted")}</span>
          )}
          {note && <span className="text-[12.5px] text-ok">{note}</span>}
        </div>
      )}
      <ErrorNote error={log.error ?? submit.error} />
      {timer && (
        <div className="flex flex-wrap items-center gap-3 border border-accent px-3 py-2" role="status">
          <span className="min-w-0 flex-1 break-words">
            <span className="font-mono text-[12.5px] text-accent">{timer.key}</span> {timer.title}
          </span>
          <span className="font-mono tabular">{t("todo.today.running", { time: fmtMinutes(elapsed) })}</span>
          <button className="btn btn-primary" onClick={stop}>
            {t("todo.today.stop")}
          </button>
        </div>
      )}
      {loading && <Loading className="text-muted" rows={2} />}
      {!loading && items.length === 0 && <p className="m-0 text-muted">{t("todo.today.none")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {shown.map((it) => {
          const running = timer?.key === it.key;
          const loggable = hoursOn && WORK_TYPES.includes(it.type);
          const overdue = it.due != null && it.due < today;
          return (
            <li key={it.id} className="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2">
              <Link
                to="/e/$key"
                params={{ key: it.key }}
                className="shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
              >
                {it.key}
              </Link>
              {/* Il titolo porta all'elemento, come la chiave. */}
              <Link
                to="/e/$key"
                params={{ key: it.key }}
                className="min-w-0 flex-[1_1_220px] break-words text-fg no-underline hover:underline"
              >
                <ElementTitle type={it.type} title={it.title} />
              </Link>
              <span className="flex shrink-0 flex-wrap items-center gap-2.5 text-[12px] text-muted">
                <span>{tn.name(it.type, it.type_name)}</span>
                <span>{stateName(it.state)}</span>
                {/* un documento in bozza è da scrivere e mandare in revisione: lo stato nudo non dice che cosa fare. */}
                {it.type === "page" && it.category === "todo" && (
                  <span className="font-medium text-fg" data-testid="today-doc-bozza">
                    {t("todo.today.docDraft")}
                  </span>
                )}
                {it.due && (
                  <span className={`tabular ${overdue ? "font-semibold text-danger" : ""}`}>
                    {overdue
                      ? t("todo.today.overdue", { date: fmtDate(it.due) })
                      : t("todo.today.due", { date: fmtDate(it.due) })}
                  </span>
                )}
                {loggable && (
                  <button
                    className={`btn py-1 ${running ? "btn-primary" : ""}`}
                    aria-label={
                      running ? t("todo.today.stopAria", { key: it.key }) : t("todo.today.startAria", { key: it.key })
                    }
                    onClick={() => (running ? stop() : start(it))}
                  >
                    {running ? t("todo.today.stop") : t("todo.today.start")}
                  </button>
                )}
              </span>
            </li>
          );
        })}
      </ul>
      {items.length > shown.length && (
        <Link to="/delivery/my-work" className="self-start text-[12.5px] text-accent underline">
          {t("todo.today.all", { count: items.length })}
        </Link>
      )}
    </section>
  );
}
