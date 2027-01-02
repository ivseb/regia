// La barra in fondo: che cosa è cambiato, per chi vale, e i due comandi. Finché non si mette in vigore
// non cambia nulla per nessuno.
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, type PhaseMove, type Problem, type ProcessInfo } from "../../api";
import { elementPanelApi } from "../../api/elementPanelApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { clean } from "../processEditor/model";
import type { Panel } from "./context";
import { describeChanges } from "./describe";
import { changesOf, isEmpty, pathChanged } from "./model";

export type Outcome = "" | "done" | "proposed";

export function SaveBar({
  p,
  proc,
  outcome,
  setOutcome,
  onReset,
}: {
  p: Panel;
  proc: ProcessInfo;
  outcome: Outcome;
  setOutcome: (o: Outcome) => void;
  onReset: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const changes = useMemo(() => changesOf(p.base, p.s), [p.base, p.s]);
  const path = useMemo(() => pathChanged(p.base, p.s) || !!changes.phase_map, [p.base, p.s, changes]);
  const lines = useMemo(() => describeChanges(p, changes), [p, changes]);
  const dirty = path || !isEmpty(changes);
  const [check, setCheck] = useState<{ problems: Problem[]; moving: PhaseMove[] }>({ problems: [], moving: [] });
  const [checked, setChecked] = useState<unknown>(null);
  const [known, setKnown] = useState<Set<string>>(new Set());

  // Gli avvisi che ci sono già sulla versione in vigore non c'entrano con la modifica.
  useEffect(() => {
    let on = true;
    elementPanelApi
      .check(proc.key, clean(p.base.def), {})
      .then((r) => on && setKnown(new Set(r.problems.map((x) => x.message))))
      .catch(() => undefined);
    return () => {
      on = false;
    };
  }, [proc.key, p.base.def]);
  useEffect(() => {
    if (!dirty) return;
    let on = true;
    const timer = setTimeout(() => {
      elementPanelApi
        .check(proc.key, clean(p.s.def), changes)
        .then((r) => {
          if (!on) return;
          setCheck({ problems: r.problems, moving: r.moving ?? [] });
          setChecked(p.s);
        })
        .catch(() => undefined);
    }, 400);
    return () => {
      on = false;
      clearTimeout(timer);
    };
  }, [dirty, proc.key, p.s, changes]);

  const refresh = () =>
    Promise.all(
      [
        "process",
        "processes",
        "processMeta",
        "type-fields",
        "blocchi",
        "element-links",
        "fields-admin",
        "types-admin",
        "chi-approva",
        "review-config",
      ].map((k) => qc.invalidateQueries({ queryKey: [k] })),
    );
  const save = useMutation({
    mutationFn: async (): Promise<Outcome> => {
      if (!path) {
        if (proc.draft) await api.discardDraft(proc.key);
        await elementPanelApi.apply(proc.key, changes);
        return "done";
      }
      await elementPanelApi.saveDraft(proc.key, clean(p.s.def), "", changes);
      const r = await api.publish(proc.key, "");
      return r.process ? "done" : "proposed";
    },
    onSuccess: async (o) => {
      setOutcome(o);
      if (o === "done") onReset();
      await refresh();
    },
  });
  const undo = useMutation({
    mutationFn: async () => {
      if (proc.draft) await api.discardDraft(proc.key);
    },
    onSuccess: async () => {
      setOutcome("");
      save.reset();
      onReset();
      await refresh();
    },
  });

  if (!dirty || outcome === "proposed")
    return outcome ? <Bar title={t(outcome === "done" ? "elementPanel.inForce" : "elementPanel.proposed")} /> : null;
  const errors = check.problems.filter((x) => x.level === "error");
  const notes = check.problems.filter((x) => x.level === "warning" && !known.has(x.message));
  const moved = check.moving.reduce((n, m) => n + m.count, 0);
  const shared = !!(changes.fields || changes.locks || changes.corrections || changes.links || changes.reviews);
  return (
    <Bar title={lines.length === 1 ? lines[0] : t("elementPanel.pending", { count: lines.length })}>
      {lines.length > 1 && (
        <details className="text-[13px]">
          <summary className="min-h-8 cursor-pointer text-accent">{t("elementPanel.whatChanges")}</summary>
          <ul className="m-0 max-h-[30vh] overflow-y-auto pl-5">
            {lines.map((l) => (
              <li key={l}>{l}</li>
            ))}
          </ul>
        </details>
      )}
      <p className="m-0 text-[13px] text-muted">
        {[
          path && t(changes.phase_map ? "elementPanel.applyAll" : "elementPanel.applyNew"),
          path && !changes.phase_map && moved > 0 && t("elementPanel.applyMoved", { count: moved }),
          shared && t("elementPanel.applyShared"),
          changes.reviews && t("elementPanel.reviews.applyOpen"),
        ]
          .filter(Boolean)
          .join(" ")}
      </p>
      {[...errors, ...notes].map((x) => (
        <p key={x.path + x.message} className={`m-0 text-[13px] ${x.level === "error" ? "text-danger" : "text-flag"}`}>
          {x.message}
        </p>
      ))}
      <ErrorNote error={save.error ?? undo.error} />
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn" disabled={save.isPending || undo.isPending} onClick={() => undo.mutate()}>
          {t("elementPanel.undo")}
        </button>
        <button
          type="button"
          className="btn btn-primary"
          disabled={save.isPending || undo.isPending || errors.length > 0 || checked !== p.s}
          onClick={() => save.mutate()}
        >
          {t(save.isPending ? "elementPanel.saving" : "elementPanel.save")}
        </button>
      </div>
    </Bar>
  );
}

function Bar({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div
      role="status"
      data-testid="barra-modifiche"
      className="sticky bottom-0 z-10 flex flex-col gap-1.5 border-t-2 border-accent bg-bg px-4 py-3 md:px-7"
    >
      <p className="m-0 font-semibold">{title}</p>
      {children}
    </div>
  );
}
