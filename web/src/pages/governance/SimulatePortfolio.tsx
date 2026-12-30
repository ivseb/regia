import { useState, useMemo } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { portfolioApi, type Cabina, type RankItem } from "../../api";
import { tr as t } from "../../i18n/core";
import { ErrorNote } from "../../components/ui";
import { Select } from "../../components/select";
import { simulate } from "./simulation";
import type { CutEval } from "./control-room-calc";

export function SimulatePortfolio({
  cab,
  items,
  ev,
  budget,
}: {
  cab: Cabina;
  items: RankItem[];
  ev: CutEval;
  budget: number | null;
}) {
  const qc = useQueryClient();
  const [expanded, setExpanded] = useState(false);
  const [chosen, pick] = useState(""),
    [weeks, shift] = useState(1),
    [name, change] = useState("");
  const item = items.find((i) => i.id === chosen) ?? items.find((i) => cab.windows[i.id]?.end) ?? items[0];
  const sim = useMemo(
    () => (expanded && item ? simulate(cab, ev.inside, item, weeks) : null),
    [expanded, item, ev.inside, weeks, cab],
  );
  const requestKeys = [...new Set([...ev.inside.map((i) => i.key), ...(item ? [item.key] : [])])];
  const save = useMutation({
    mutationFn: () =>
      portfolioApi.saveScenario({
        name: name.trim(),
        cut: requestKeys.length,
        budget_cents: budget,
        item_keys: requestKeys,
        simulation: sim!.summary,
      }),
    onSuccess: () => {
      change("");
      void qc.invalidateQueries({ queryKey: ["cabina"] });
    },
  });
  // Si simula il carico dei team: senza team, o senza richieste, non c'è niente da spostare.
  if (!item || cab.teams.length === 0) return null;
  return (
    <details
      className="my-3 min-w-0 rounded-lg border border-hair bg-sel/30 px-4 py-3"
      data-testid="simulazione-team"
      open={expanded}
      onToggle={(e) => setExpanded(e.currentTarget.open)}
    >
      <summary className="cursor-pointer font-bold text-accent">
        {t("todo.focus.sim")} · {cab.teams.length} {t("todo.focus.teams")}
      </summary>
      {sim && (
        <>
          <p className="text-sm text-muted">{t("todo.focus.limits")}</p>
          <div className="flex flex-wrap items-end gap-3">
            <label className="flex min-w-0 max-w-lg flex-auto flex-col gap-1">
              <span className="label">{t("todo.focus.choose")}</span>
              <Select className="field" value={item.id} onChange={(e) => pick(e.target.value)}>
                {items.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.key} · {i.title}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("todo.focus.offset")}</span>
              <input
                type="number"
                min={-52}
                max={52}
                className="field"
                value={weeks}
                onChange={(e) => shift(Math.min(52, Math.max(-52, Math.trunc(Number(e.target.value)))))}
              />
            </label>
            <button className="btn" onClick={() => shift(0)}>
              {t("todo.focus.reset")}
            </button>
          </div>
          <div className="my-3 grid gap-2 sm:grid-cols-3" aria-live="polite">
            {[
              [t("todo.focus.days"), sim.summary.before.toFixed(1) + " → " + sim.summary.overload.toFixed(1)],
              [t("todo.focus.linked"), sim.summary.affected - 1],
              [t("todo.focus.risk"), sim.summary.conflicts],
            ].map(([k, v]) => (
              <div key={k} className="rounded border border-hair bg-bg p-3 text-sm">
                {k}
                <b className="block text-lg">{v}</b>
              </div>
            ))}
          </div>
          {sim.teams.map((x) => (
            <p key={x.name} className="my-1 text-[13px]">
              <b>{x.name}</b> · {x.before.toFixed(1)} → {x.after.toFixed(1)} · {t("todo.focus.calendar")}{" "}
              {x.weeks.join(", ") || "—"}
            </p>
          ))}
          {sim.uncertain.size > 0 && (
            <p className="text-flag">
              {t("todo.focus.missing")} · {sim.uncertain.size} · {sim.summary.outside.toFixed(1)} {t("todo.focus.unit")}
            </p>
          )}
          {sim.changes.map((i) => (
            <div className="my-2 flex flex-wrap items-baseline gap-2 border-t border-hair pt-2 text-sm" key={i.id}>
              <b>{i.key}</b> <span>{i.title}</span>
              <span>
                {cab.windows[i.id]?.end || "—"} → {sim.summary.dates[i.key] || "—"}
              </span>
              {cab.release_dates?.[i.id] && (
                <span>
                  {t("todo.focus.release")} {cab.release_dates[i.id]}
                </span>
              )}
              {(i.regulatory_deadline || i.desired_date) && (
                <span>
                  {t("todo.focus.due")} {i.regulatory_deadline || i.desired_date}
                </span>
              )}
              {sim.conflicts.has(i.id) && <strong className="text-danger">{t("todo.focus.risk")}</strong>}
              {sim.uncertain.has(i.id) && <span className="text-flag">{t("todo.focus.missing")}</span>}
            </div>
          ))}
          {cab.ranking.can_admin && (
            <div className="mt-4 flex flex-wrap gap-2">
              <input
                maxLength={80}
                aria-label={t("todo.focus.lock")}
                className="field max-w-sm"
                value={name}
                onChange={(e) => change(e.target.value)}
                placeholder={t("work.cabina.sc.name")}
              />
              <button
                className="btn btn-primary"
                disabled={
                  save.isPending ||
                  !name.trim() ||
                  cab.scenarios.some((x) => x.name.toLowerCase() === name.trim().toLowerCase())
                }
                onClick={() => save.mutate()}
              >
                {t("todo.focus.lock")}
              </button>
            </div>
          )}
          <ErrorNote error={save.error} />
          {cab.scenarios.map(
            (x) =>
              x.simulation && (
                <details className="mt-3 border-t border-hair pt-2 text-sm" key={x.id}>
                  <summary className="cursor-pointer font-semibold">
                    {t("todo.focus.snapshot")} · {x.name} · {x.created_at.slice(0, 10)}
                  </summary>
                  <p>
                    {x.simulation.request} · {t("todo.focus.offset")} {x.simulation.offset} · {t("todo.focus.days")}{" "}
                    {x.simulation.before.toFixed(1)} → {x.simulation.overload.toFixed(1)} · {t("todo.focus.risk")}{" "}
                    {x.simulation.conflicts}
                  </p>
                  <b>{t("todo.focus.delta")}</b>
                  {items
                    .filter((i) => x.simulation!.dates[i.key])
                    .map((i) => (
                      <p key={i.id}>
                        {i.key} · {x.simulation!.dates[i.key]} → {cab.windows[i.id]?.end || "—"} ·{" "}
                        {t("todo.value.first")} {cab.actual?.[i.id] || "—"}
                      </p>
                    ))}
                </details>
              ),
          )}
        </>
      )}
    </details>
  );
}
