// «Cosa faccio adesso» quando il lavoro è finito (verifica per compiti, WEB-21 e PRJ-8): l'epic con tutte le
// story chiuse restava «Da fare» con il solo «Avvia», e il work package al 100 % restava «Accettato». Qui si
// suggerisce il passo giusto: sull'epic «Chiudi l'epic» (e poi, se l'epic è di un work package, «Completa il
// work package»); sul work package prima le epic ancora aperte, poi «Completa il work package». Il pulsante
// porta l'elemento in una fase «fatta» del suo processo, passando prima da quella in corso se serve; compare
// solo a chi ha quei passaggi.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ElementDetail, type TransitionView } from "../api";
import { projectKeys, projectsApi } from "../projectsApi";
import { workApi } from "../workApi";
import { ErrorNote, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";

const closed = (c?: string) => c === "done" || c === "cancelled";
const usable = (tr: TransitionView) =>
  tr.blocked.length === 0 && !tr.comment_required && tr.gates.every((g) => g.passed);
const categoryOf = (d: ElementDetail, phase: string) =>
  d.phases.find((p) => p.name.toLowerCase() === phase.toLowerCase())?.category;
const towards = (d: ElementDetail, category: string) =>
  d.transitions.find((tr) => categoryOf(d, tr.to) === category && usable(tr));

/** Chi guarda può chiudere l'elemento: c'è un passaggio verso «fatto», o almeno quello verso «in corso». */
function canClose(d: ElementDetail): boolean {
  return !!towards(d, "done") || !!towards(d, "in_progress");
}

/** Porta l'elemento in una fase «fatta»: direttamente se si può, altrimenti passando prima da quella in corso. */
async function closeThrough(ref: string, cannot: string): Promise<void> {
  let d = await api.element(ref);
  for (let i = 0; i < 2; i++) {
    const done = towards(d, "done");
    if (done) {
      await api.transition(d.element.id, done.to);
      return;
    }
    const start = towards(d, "in_progress");
    if (!start || i > 0) break;
    await api.transition(d.element.id, start.to);
    d = await api.element(ref);
  }
  throw new Error(cannot);
}

function useClose(ref: string) {
  const t = useT();
  const qc = useQueryClient();
  return useInvioUnico({
    mutationFn: () => closeThrough(ref, t("ondata.compiti.c.done.cannot")),
    onSettled: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: ["element"] }),
        qc.invalidateQueries({ queryKey: ["work"] }),
        qc.invalidateQueries({ queryKey: ["activity"] }),
        qc.invalidateQueries({ queryKey: projectKeys.item(ref) }),
        qc.invalidateQueries({ queryKey: ["project-plan"] }),
        qc.invalidateQueries({ queryKey: ["project-overview"] }),
      ]),
  });
}

function Box({ heading, children }: { heading: string; children: ReactNode }) {
  const t = useT();
  return (
    <div
      role="region"
      aria-label={t("percorso.richiesta.now.title")}
      className="flex flex-col gap-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2.5"
      data-testid="lavoro-finito"
    >
      <span className="label text-muted">{t("percorso.richiesta.now.title")}</span>
      <span className="font-semibold">{heading}</span>
      {children}
    </div>
  );
}

/** Sull'epic e sul work package: il passo che chiude il lavoro finito (niente se il lavoro non è finito). */
export function WorkDoneNow({ detail }: { detail: ElementDetail }) {
  if (detail.element.type === "epic") return <EpicDone detail={detail} />;
  if (detail.element.type === "work_package") return <WorkPackageDone detail={detail} />;
  return null;
}

function EpicDone({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  const del = useQuery({ queryKey: ["work", "delivery", key], queryFn: () => workApi.delivery(key) });
  // Il work package da cui nasce l'epic (se c'è): dopo l'epic si completa lui.
  const parent = useQuery({
    queryKey: ["element", el.parent_id ?? ""],
    queryFn: () => api.element(el.parent_id!),
    enabled: !!el.parent_id,
    retry: false,
  });
  const close = useClose(key);
  const wp =
    parent.data?.element.type === "work_package" && !closed(parent.data.element.state_category)
      ? parent.data.element
      : undefined;
  const p = del.data?.progress;
  if (el.state_category === "done" && wp) {
    return (
      <Box heading={t("ondata.compiti.c.epic.closedWp", { key: wp.key })}>
        <Link to="/e/$key" params={{ key: wp.key }} className="btn btn-primary touch-44 self-start no-underline">
          {t("ondata.compiti.c.epic.openWp")}
        </Link>
      </Box>
    );
  }
  if (closed(el.state_category) || !p || p.total === 0 || p.done < p.total) return null;
  return (
    <Box heading={t("ondata.compiti.c.epic.allClosed", { done: p.done, total: p.total })}>
      <span className="text-[13.5px]">
        {t("ondata.compiti.c.epic.closeHint")}
        {wp ? ` ${t("ondata.compiti.c.epic.thenWp", { key: wp.key })}` : ""}
      </span>
      {canClose(detail) ? (
        <button
          type="button"
          className="btn btn-primary touch-44 self-start"
          disabled={close.isPending}
          onClick={() => close.mutate()}
        >
          {t("ondata.compiti.c.epic.close")}
        </button>
      ) : (
        <span className="text-[12.5px] text-muted">{t("ondata.compiti.c.epic.notYours")}</span>
      )}
      <ErrorNote error={close.error} />
    </Box>
  );
}

function WorkPackageDone({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  // La fase nella chiave: dopo un passaggio dalla testata si rilegge.
  const item = useQuery({
    queryKey: [...projectKeys.item(key), el.state],
    queryFn: () => projectsApi.item(key),
    retry: false,
  });
  const del = useQuery({
    queryKey: ["work", "delivery", key, el.state],
    queryFn: () => workApi.delivery(key),
    retry: false,
  });
  const close = useClose(key);
  const it = item.data;
  if (!it || closed(it.state_category) || it.state_category === "todo") return null;
  const epics = del.data?.epics ?? [];
  const open = epics.filter((e) => !closed(e.state_category));
  const p = del.data?.progress;
  if (epics.length > 0 && open.length > 0) {
    // Prima le epic: chiuse le story, si chiude l'epic sulla board del team.
    if (!p || p.total === 0 || p.done < p.total) return null;
    return (
      <Box heading={t("ondata.compiti.c.wp.storiesClosed")}>
        <span className="text-[13.5px]">{t("ondata.compiti.c.wp.epicsFirst")}</span>
        <span className="flex flex-wrap gap-2">
          {open.map((e) => (
            <Link key={e.id} to="/e/$key" params={{ key: e.key }} className="btn btn-primary touch-44 no-underline">
              {t("ondata.compiti.c.wp.closeEpic", { key: e.key })}
            </Link>
          ))}
        </span>
      </Box>
    );
  }
  if (epics.length === 0 && it.progress < 100) return null;
  return (
    <Box heading={t("ondata.compiti.c.wp.done")}>
      <span className="text-[13.5px]">
        {epics.length > 0 ? t("ondata.compiti.c.wp.doneEpics") : t("ondata.compiti.c.wp.doneProgress")}
      </span>
      {canClose(detail) ? (
        <button
          type="button"
          className="btn btn-primary touch-44 self-start"
          disabled={close.isPending}
          onClick={() => close.mutate()}
        >
          {t("ondata.compiti.c.wp.complete")}
        </button>
      ) : (
        <span className="text-[12.5px] text-muted">{t("ondata.compiti.c.wp.notYours")}</span>
      )}
      <ErrorNote error={close.error} />
    </Box>
  );
}
