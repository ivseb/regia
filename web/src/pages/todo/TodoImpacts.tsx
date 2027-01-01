import { useStateName } from "../../lib/stateLabels";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { api } from "../../api";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { type TodoImpact } from "../../api/todoApi";
import { Card, Chip, Section, SECTION_ID, useRefreshTodo } from "./TodoParts";

export function Impacts({ items }: { items: TodoImpact[] }) {
  const t = useT();
  return (
    <Section id={SECTION_ID.impacts} title={t("todo.sec.impacts")} count={items.length} hint={t("todo.hint.impacts")}>
      {items.map((i) => (
        <ImpactCard key={i.id} i={i} />
      ))}
    </Section>
  );
}

function ImpactCard({ i }: { i: TodoImpact }) {
  const t = useT();
  const stateName = useStateName();
  const refresh = useRefreshTodo();
  const [mode, setMode] = useState<null | "estimate" | "reject">(null);
  const [text, setText] = useState(i.effort_days != null ? String(i.effort_days).replace(".", ",") : "");
  const accept = i.transitions.find((x) => x.forward);
  const reject = i.transitions.find((x) => !x.forward && x.comment_required);
  const blocked = accept?.blocked?.[0];
  const run = useMutation({
    mutationFn: async () => {
      if (mode === "estimate") {
        const days = parseFloat(text.replace(",", "."));
        await api.updateImpact(i.id, { estimate_effort_days: days });
      } else if (mode === "reject" && reject) {
        await api.transition(i.id, reject.to, text.trim());
      }
    },
    onSuccess: () => {
      setMode(null);
      refresh();
    },
  });
  const acceptNow = useMutation({ mutationFn: () => api.transition(i.id, accept!.to), onSuccess: refresh });
  const days = parseFloat(text.replace(",", "."));
  const valid = mode === "estimate" ? Number.isFinite(days) && days >= 0 : text.trim() !== "";
  const free = i.free_days;
  const over = free != null && i.effort_days != null && i.effort_days > free;
  return (
    <Card label={i.key}>
      <div className="flex flex-col gap-0.5">
        <span className="flex flex-wrap items-baseline gap-x-2.5">
          <Link
            to="/e/$key"
            params={{ key: i.key }}
            className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
          >
            {i.key}
          </Link>
          <Link
            to="/e/$key"
            params={{ key: i.key }}
            className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
          >
            {i.application}
          </Link>
        </span>
        <span className="text-[12.5px] text-muted">
          {i.request_key} {i.request_title}
          {i.team ? ` · ${t("todo.review.team", { team: i.team })}` : ""}
        </span>
      </div>
      <div className="flex flex-wrap gap-1.5">
        <Chip>{t("todo.impact.state", { state: stateName(i.state) })}</Chip>
        <Chip tone={i.effort_days == null ? "flag" : ""}>
          {i.effort_days == null
            ? t("todo.impact.noEstimate")
            : t("todo.impact.days", {
                count: i.effort_days,
                days: fmtNumber(i.effort_days, { maximumFractionDigits: 2 }),
              })}
        </Chip>
        {i.from && i.to && <Chip>{t("todo.impact.period", { from: fmtDate(i.from), to: fmtDate(i.to) })}</Chip>}
        {free != null && i.capacity_days != null ? (
          <Chip tone={over ? "danger" : "ok"}>
            {t("todo.impact.capacity", {
              free: fmtNumber(free, { maximumFractionDigits: 1 }),
              capacity: fmtNumber(i.capacity_days, { maximumFractionDigits: 1 }),
              weeks: t("todo.impact.weeks", { count: i.weeks }),
            })}
          </Chip>
        ) : (
          <Chip>{t("todo.impact.noCapacity")}</Chip>
        )}
      </div>
      {over && (
        <p className="m-0 text-[12.5px] text-danger">
          {t("todo.impact.over", {
            days: fmtNumber((i.effort_days ?? 0) - (free ?? 0), { maximumFractionDigits: 1 }),
          })}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {accept && (
          <button
            className="btn btn-primary"
            disabled={!!blocked || acceptNow.isPending}
            title={blocked}
            aria-describedby={blocked ? `blocco-${i.id}` : undefined}
            onClick={() => acceptNow.mutate()}
          >
            {t("todo.impact.accept")}
          </button>
        )}
        {i.can_estimate && (
          <button
            className="btn"
            aria-pressed={mode === "estimate"}
            onClick={() => {
              setMode(mode === "estimate" ? null : "estimate");
              setText(i.effort_days != null ? String(i.effort_days).replace(".", ",") : "");
            }}
          >
            {t("todo.impact.estimate")}
          </button>
        )}
        {reject && (
          <button
            className="btn btn-quiet"
            aria-pressed={mode === "reject"}
            onClick={() => {
              setMode(mode === "reject" ? null : "reject");
              setText("");
            }}
          >
            {t("todo.impact.reject")}
          </button>
        )}
        {!accept && !reject && !i.can_estimate && (
          <Link to="/e/$key" params={{ key: i.key }} className="btn no-underline">
            {t("todo.impact.open")}
          </Link>
        )}
      </div>
      {blocked && (
        <p id={`blocco-${i.id}`} className="m-0 text-[12.5px] text-muted">
          {blocked}
        </p>
      )}
      {mode && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (valid && !run.isPending) run.mutate();
          }}
        >
          <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
            <span className="label text-muted">
              {mode === "estimate" ? t("todo.impact.estimateLabel") : t("todo.impact.reasonLabel")}
            </span>
            <input
              autoFocus
              className="field"
              inputMode={mode === "estimate" ? "decimal" : "text"}
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => e.key === "Escape" && setMode(null)}
            />
          </label>
          <button className="btn btn-primary" disabled={!valid || run.isPending}>
            {mode === "estimate" ? t("todo.impact.saveEstimate") : t("todo.decision.send")}
          </button>
          <button type="button" className="btn btn-quiet" onClick={() => setMode(null)}>
            {t("todo.cancel")}
          </button>
        </form>
      )}
      <ErrorNote error={run.error ?? acceptNow.error} />
    </Card>
  );
}
