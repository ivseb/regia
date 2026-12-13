import { useState } from "react";
import { Link, useLocation } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ElementDetail, call } from "../api";
import { ErrorNote } from "../ui";
import { useMe } from "../shell";
import { EntitySelect } from "../select";
import { tr as t } from "../i18n/core";

type Check = {
  approval_id?: string | null;
  mine?: boolean;
  day: number;
  due: string | null;
  ready: boolean | null;
  actual: number | null;
  evidence: string | null;
  decision: string | null;
  author: string | null;
  decider: string | null;
};
type Plan = {
  metric: string;
  source: string;
  unit: string;
  baseline: number;
  target: number;
  owner: string;
  owner_name: string;
  revision: number;
  start: string | null;
  origin: string;
  steps: Check[];
};
type Outcome = {
  formal: boolean;
  office: boolean;
  plan: Plan | null;
  production: string | null;
  created: string;
  can_plan: boolean;
  can_decide: boolean;
  admin: boolean;
};
const field = "flex min-w-0 flex-col gap-1 text-[13px]";
const button = "btn btn-primary";
export function Benefici({ detail }: { detail: ElementDetail }) {
  const me = useMe().data?.active_tenant?.member_id ?? "";
  const path = `/elements/${encodeURIComponent(detail.element.id)}/outcome`;
  const key = ["benefici", me, detail.element.id];
  const qc = useQueryClient();
  const hash = useLocation({ select: (l) => l.hash });
  const [visible, show] = useState(hash === "benefici");
  const [editing, edit] = useState(false);
  const [owner, pick] = useState("");
  const q = useQuery({
    queryKey: key,
    queryFn: () => call<Outcome>("GET", path),
    enabled: visible,
  });
  const save = useMutation({
    mutationFn: (b: Record<string, unknown>) => call<Outcome>("POST", path, b),
    onSuccess: (x) => {
      qc.setQueryData(key, x);
      edit(false);
      pick("");
      void qc.invalidateQueries({ queryKey: ["checkpoints"] });
    },
  });
  const x = q.data,
    v = x?.plan;
  const responsible =
    owner ||
    v?.owner ||
    detail.stakeholders.find((s) => s.role === "data_owner")?.member_id ||
    detail.stakeholders.find((s) => s.role === "business_owner")?.member_id ||
    me;
  const lead = x?.production
    ? Math.floor(
        (Date.parse(x.production) - Date.parse(x.created.slice(0, 10))) /
          86400000,
      )
    : null;
  return (
    <details
      id="benefici"
      data-testid="benefici"
      className="my-3 min-w-0 scroll-mt-24 rounded-md border border-hair px-4 py-3"
      open={visible}
      onToggle={(e) => show(e.currentTarget.open)}
    >
      <summary className="cursor-pointer text-sm font-bold text-accent">
        {t("dafare.value.title")}
      </summary>
      <p className="my-2 text-sm text-muted">{t("dafare.value.intro")}</p>
      {x && (
        <p className="text-sm">
          {t("dafare.value.first")} · {x.production || t("dafare.value.wait")}{" "}
          {lead !== null && lead >= 0 && (
            <>
              {" "}
              · {lead} {t("dafare.value.lead")}
            </>
          )}
        </p>
      )}
      {q.isPending && <progress />}
      {q.error && <ErrorNote error={q.error} />}
      {x && !v && !editing && (
        <p className="my-2 text-sm">{t("dafare.value.empty")}</p>
      )}
      {v && !editing && (
        <>
          <div className="my-2 rounded-md bg-sel/50 p-3 text-sm [overflow-wrap:anywhere]">
            <b>
              {v.metric} · {v.baseline} → {v.target} {v.unit}
            </b>
            <div>
              {v.owner_name} · {v.source}
            </div>
            <div className="text-muted">
              {t(
                v.origin === "manual"
                  ? "dafare.value.manual"
                  : "dafare.value.auto",
              )}{" "}
              · {v.start || "—"}
            </div>
          </div>
          <div className="grid gap-2 xl:grid-cols-3">
            {v.steps.map((c) => {
              const due =
                c.ready && c.actual === null && (v.owner === me || x?.admin);
              const decide =
                c.actual !== null &&
                !c.decision &&
                !c.approval_id &&
                (!c.mine || x?.office) &&
                x?.can_decide;
              const goal =
                c.actual !== null &&
                (v.target - v.baseline) * (c.actual - v.target) >= 0;
              return (
                <section
                  key={c.day}
                  className="min-w-0 rounded-md border border-hair p-3 text-sm [overflow-wrap:anywhere]"
                >
                  <strong>
                    +{c.day} {t("dafare.value.days")} · {c.due || "—"}
                  </strong>
                  {c.actual !== null ? (
                    <>
                      <div className="my-1 font-semibold">
                        {c.actual} {v.unit} ·{" "}
                        {t(goal ? "dafare.value.hit" : "dafare.value.gap")}
                      </div>
                      <p>
                        {c.evidence} · {c.author}
                      </p>
                      {c.decision ? (
                        <p className="mt-1">
                          {c.decision} · {c.decider}
                        </p>
                      ) : (
                        <p className="my-1 text-muted">
                          {c.approval_id ? (
                            <Link
                              to="/approvazioni"
                              className="text-accent underline"
                            >
                              {t("progetti.governance.approval")}
                            </Link>
                          ) : c.mine && !x?.office ? (
                            t("progetti.governance.measured")
                          ) : (
                            t("dafare.value.awaitDecision")
                          )}
                        </p>
                      )}
                    </>
                  ) : (
                    <p className="my-1 text-muted">
                      {t(c.ready ? "dafare.value.due" : "dafare.value.later")}
                    </p>
                  )}
                  {(due || decide) && (
                    <form
                      className="grid gap-2"
                      onSubmit={(e) => {
                        e.preventDefault();
                        const f = new FormData(e.currentTarget);
                        save.mutate({
                          action: due ? "measure" : "decide",
                          checkpoint: c.day,
                          revision: v.revision,
                          ...(due
                            ? {
                                actual: Number(f.get("actual")),
                                evidence: f.get("evidence"),
                              }
                            : { decision: f.get("decision") }),
                        });
                      }}
                    >
                      {due && (
                        <label className={field}>
                          {t("dafare.value.actual")}
                          <input
                            type="number"
                            step="any"
                            name="actual"
                            className="field"
                            required
                          />
                        </label>
                      )}
                      <label className={field}>
                        {t(
                          due ? "dafare.value.proof" : "dafare.value.decision",
                        )}
                        <textarea
                          className="field"
                          required
                          maxLength={500}
                          name={due ? "evidence" : "decision"}
                        />
                      </label>
                      <button className={button} disabled={save.isPending}>
                        {t(
                          due ? "dafare.value.measure" : "dafare.value.decide",
                        )}
                      </button>
                    </form>
                  )}
                </section>
              );
            })}
          </div>
        </>
      )}
      {x?.can_plan && !editing && !v?.steps.some((c) => c.actual !== null) && (
        <button className="btn mt-2" onClick={() => edit(true)}>
          {t(v ? "dafare.value.edit" : "dafare.value.add")}
        </button>
      )}
      {editing && (
        <form
          className="mt-3 grid gap-3 md:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault();
            const f = new FormData(e.currentTarget);
            save.mutate({
              action: "plan",
              revision: v?.revision ?? 0,
              metric: f.get("metric"),
              source: f.get("source"),
              unit: f.get("unit"),
              baseline: Number(f.get("baseline")),
              target: Number(f.get("target")),
              owner: responsible,
              start: f.get("start"),
            });
          }}
        >
          {(["metric", "source", "unit", "baseline", "target"] as const).map(
            (n) => (
              <label key={n} className={field}>
                {t(`dafare.value.${n}`)}
                <input
                  name={n}
                  required
                  maxLength={500}
                  className="field"
                  type={n === "baseline" || n === "target" ? "number" : "text"}
                  step="any"
                  defaultValue={v?.[n]}
                />
              </label>
            ),
          )}
          <label className={field}>
            {t("dafare.value.owner")}
            <span className="text-xs text-muted">
              {t("progetti.governance.author")}
            </span>
            <EntitySelect kind="member" value={responsible} onChange={pick} />
          </label>
          <label className={field}>
            {t("dafare.value.manual")}
            <input
              className="field"
              type="date"
              name="start"
              defaultValue={v?.origin === "manual" ? (v.start ?? "") : ""}
            />
            <span className="text-muted">{t("dafare.value.hint")}</span>
          </label>
          <div className="flex flex-wrap items-center gap-2">
            <button
              className={button}
              disabled={save.isPending || !responsible}
            >
              {t("dafare.value.save")}
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => {
                edit(false);
                pick("");
                save.reset();
              }}
            >
              {t("dafare.value.cancel")}
            </button>
          </div>
        </form>
      )}
      {save.error && <ErrorNote error={save.error} />}
    </details>
  );
}
type Reminder = {
  key: string;
  metric: string;
  day: number;
  due: string;
  review: boolean;
};
export function ScadenzeBenefici() {
  const me = useMe().data?.active_tenant;
  const { data } = useQuery({
    queryKey: ["checkpoints", me?.member_id],
    enabled: !!me?.permissions.some((p) => p === "*" || p === "element.read"),
    queryFn: () => call<{ items: Reminder[] }>("GET", "/portfolio/checkpoints"),
  });
  if (!data?.items.length) return null;
  return (
    <details className="my-2 rounded-md border border-hair px-4 py-2 text-sm">
      <summary className="cursor-pointer font-bold">
        {t("dafare.value.todo")} · {data.items.length}
      </summary>
      {data.items.map((i) => (
        <Link
          className="block py-2 text-accent underline"
          key={i.key + i.day}
          to="/e/$key"
          params={{ key: i.key }}
          search={{ scheda: "sintesi" }}
          hash="benefici"
        >
          {i.due} · {i.key} ·{" "}
          {t(i.review ? "dafare.value.decision" : "dafare.value.due")} ·{" "}
          {i.metric} (+{i.day})
        </Link>
      ))}
    </details>
  );
}
