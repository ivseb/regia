import { usePages } from "./Pages";
import { EntitySelect } from "./select";
import { useMemo, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../api";
import { pathOn, pathVisible } from "../modules";
import { readsWholeOrg } from "../lib/orgReach";
import { useMe } from "../shell";
import { ErrorNote } from "./ui";
import { tr as t } from "../i18n/core";
import { Select } from "./select";
import { releasesApi, type ScheduledWindow, type ReleaseDetail, type ReleaseItem } from "../api/releasesApi";
import { PlanButton } from "../pages/devsecops/PlanButton";
import { ReleaseWindow } from "../pages/devsecops/ReleaseWindow";

type Plan = {
  window?: ScheduledWindow;
  change?: string;
  id: string;
  version: string;
  name: string;
  team: string;
  environment: string;
  date: string | null;
  frozen: boolean;
  keys: string[];
  done: number;
};
type Edit = {
  action: "assign" | "remove" | "move" | "name" | "confirm" | "freeze" | "duty";
  member?: string;
  duty?: string;
  backup?: string;
  plan: string;
  keys?: string[];
  from?: string;
  name?: string;
  reason?: string;
};
const empty: Plan[] = [];
const label = (p: Plan) => [p.name, p.version, p.team, p.environment].filter(Boolean).join(" · ");
export function useScope() {
  const me = useMe().data;
  const q = useQuery({
    queryKey: ["scope", me?.active_tenant?.member_id],
    // I piani di rilascio seguono le applicazioni di tutta l'organizzazione: come la voce «Rilasci» del
    // menu, li legge chi legge l'organizzazione.
    enabled: !!me?.active_tenant && pathVisible(me, "/releases") && readsWholeOrg(me),
    queryFn: () => call<{ plans: Plan[]; manage: boolean }>("GET", "/devsecops/scope"),
    staleTime: 20000,
    retry: false,
  });
  const plans = q.data?.plans ?? empty;
  const index = useMemo(() => {
    const m = new Map<string, Plan[]>();
    for (const p of plans) for (const k of p.keys) m.set(k, [...(m.get(k) ?? []), p]);
    return m;
  }, [plans]);
  return {
    plans,
    index,
    error: q.error,
    manage: q.data?.manage,
    write: q.data?.manage || me?.active_tenant?.permissions.includes("element.write"),
  };
}
function useEdit(done?: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (e: Edit) => call("POST", "/devsecops/scope", e),
    onSuccess: async () => {
      await Promise.all(
        ["scope", "release", "releases", "pannelli", "certification"].map((k) =>
          qc.invalidateQueries({ queryKey: [k] }),
        ),
      );
      done?.();
    },
  });
}
export function usePlanFilter() {
  const { plans, index } = useScope();
  const [chosen, set] = useState("");
  const filter = chosen === "-" || plans.some((p) => p.id === chosen) ? chosen : "";
  const accepts = useMemo(
    () => (key: string) =>
      !filter || (filter === "-" ? !index.has(key) : !!index.get(key)?.some((p) => p.id === filter)),
    [filter, index],
  );
  return { filter, set, accepts, index };
}
export function PlanSelect({
  value,
  set,
  exclude,
  all = false,
  creation = false,
}: {
  value: string;
  set: (id: string) => void;
  exclude?: string;
  all?: boolean;
  creation?: boolean;
}) {
  const { plans, manage, write } = useScope();
  const list = plans.filter((p) => p.id !== exclude && (all || !p.frozen || (!creation && manage)));
  if (creation && (!write || !list.length)) return null;
  return (
    <label className="flex min-w-0 max-w-full flex-col gap-1">
      <span className="label">
        {t(all ? "releases.scope.filter" : creation ? "releases.scope.field" : "releases.scope.to")}
      </span>
      <Select className="field max-w-full" value={value} onChange={(e) => set(e.target.value)}>
        <option value="">
          {t(all ? "releases.scope.all" : creation ? "releases.scope.none" : "releases.scope.pick")}
        </option>
        {all && <option value="-">{t("releases.scope.none")}</option>}
        {list.map((p) => (
          <option key={p.id} value={p.id}>
            {label(p)}
            {p.frozen ? " · " + t("releases.scope.frozen") : ""}
          </option>
        ))}
      </Select>
    </label>
  );
}
function Assign({
  keys,
  from,
  done,
  remove = false,
}: {
  keys: string[];
  from?: string;
  done?: () => void;
  remove?: boolean;
}) {
  const [to, set] = useState("");
  const [reason, note] = useState("");
  const { plans, manage } = useScope();
  const m = useEdit(() => {
    note("");
    set("");
    done?.();
  });
  const locked = plans.some((p) => p.frozen && (p.id === from || p.id === to));
  if (!keys.length || (locked && !manage)) return null;
  return (
    <div className="flex min-w-0 flex-wrap items-end gap-2 text-sm">
      <PlanSelect
        value={to}
        set={(v) => {
          set(v);
          m.reset();
        }}
        exclude={from}
      />
      {locked && (
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("releases.scope.why")}</span>
          <input className="field" maxLength={1000} value={reason} onChange={(e) => note(e.target.value)} />
        </label>
      )}
      <button
        type="button"
        className="btn btn-primary"
        disabled={!to || m.isPending || (locked && !reason.trim())}
        onClick={() =>
          m.mutate({
            action: from ? "move" : "assign",
            plan: to,
            keys,
            from,
            reason,
          })
        }
      >
        {t(from ? "releases.scope.move" : "releases.scope.assign")}
      </button>
      {remove && from && (
        <button
          type="button"
          className="btn"
          disabled={m.isPending || (locked && !reason.trim())}
          onClick={() => m.mutate({ action: "remove", plan: from, keys, reason })}
        >
          {t("releases.scope.remove")}
        </button>
      )}
      {m.isSuccess && <span role="status">{t("releases.scope.completed")}</span>}
      <ErrorNote error={m.error} />
    </div>
  );
}
export function PlanField({ item }: { item: string }) {
  const { plans, index, write, manage } = useScope();
  const [edit, set] = useState<string | null>(null);
  if (!plans.length) return null;
  const current = index.get(item) ?? [];
  return (
    <div className="flex min-w-0 flex-col gap-2 border-y border-hair py-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-1">
        <strong>{t("releases.scope.field")}</strong>
        {write && (
          <button className="touch-44 text-accent underline" onClick={() => set(edit === null ? "" : null)}>
            {t(edit === null ? "releases.scope.assign" : "releases.scope.close")}
          </button>
        )}
      </div>
      {!current.length && <span className="text-muted">{t("releases.scope.none")}</span>}
      {current.map((p) => (
        <div key={p.id}>
          <Link to="/releases/$id" params={{ id: p.id }} className="font-semibold [overflow-wrap:anywhere]">
            {label(p)}
          </Link>
          {write && (manage || !p.frozen) && (
            <button className="touch-44 block text-accent underline" onClick={() => set(p.id)}>
              {t("releases.scope.change")}
            </button>
          )}
        </div>
      ))}
      {edit !== null && <Assign key={edit} keys={[item]} from={edit || undefined} remove done={() => set(null)} />}
    </div>
  );
}
export function PlanBar({
  view,
  selected,
  clear,
  editable,
}: {
  view: ReturnType<typeof usePlanFilter>;
  selected: string[];
  clear: () => void;
  editable: boolean;
}) {
  const [open, set] = useState(false);
  const { plans, write, manage } = useScope();
  const m = useEdit(clear);
  if (!plans.length) return null;
  const plan = plans.find((p) => p.id === view.filter);
  return (
    <section className="mx-4 mb-3 flex min-w-0 flex-col gap-2 rounded-lg border border-hair p-3 text-sm md:mx-7">
      <div className="flex flex-wrap items-center gap-3">
        <button
          className="touch-44 font-semibold text-accent"
          type="button"
          aria-expanded={open}
          onClick={() => set(!open)}
        >
          {open ? "−" : "+"} {t("releases.scope.field")} · {plans.length}
        </button>
        {view.filter && (
          <button
            className="btn"
            onClick={() => {
              view.set("");
              clear();
            }}
          >
            {plan ? label(plan) : t("releases.scope.none")} ×
          </button>
        )}
        {m.isSuccess && (
          <span role="status" className="text-ok">
            {t("releases.scope.completed")}
          </span>
        )}
        {editable && write && selected.length > 0 && (
          <>
            <b>{t("releases.scope.selected", { n: selected.length })}</b>
            <Assign keys={selected} done={clear} from={plan?.id} remove />
          </>
        )}
      </div>
      <ErrorNote error={m.error} />
      {open && (
        <>
          <div className="flex flex-wrap items-end gap-3">
            <PlanSelect
              all
              value={view.filter}
              set={(p) => {
                view.set(p);
                clear();
              }}
            />
            <span className="max-w-md text-muted">{t("releases.scope.tip")}</span>
          </div>
          <div className="grid max-h-56 gap-2 overflow-auto sm:grid-cols-2 xl:grid-cols-4">
            {plans.map((p) => (
              <button
                type="button"
                key={p.id}
                aria-pressed={p.id === view.filter}
                className="min-w-0 rounded-md border border-hair p-3 text-left hover:border-accent aria-pressed:bg-sel [overflow-wrap:anywhere]"
                onClick={() => {
                  view.set(p.id);
                  clear();
                }}
                onDragOver={(e) => {
                  if (
                    editable &&
                    write &&
                    (!p.frozen || manage) &&
                    e.dataTransfer.types.includes("application/x-regia-key") &&
                    !p.frozen
                  )
                    e.preventDefault();
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  const k = e.dataTransfer.getData("application/x-regia-key");
                  if (k && !p.frozen && write && editable && !m.isPending)
                    m.mutate({
                      action: "assign",
                      plan: p.id,
                      keys: selected.includes(k) ? selected : [k],
                    });
                }}
              >
                <b>{label(p)}</b>
                <span className="mt-1 block text-muted">
                  {p.date} · {p.keys.length} {p.frozen && t("releases.scope.frozen")}
                </span>
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  );
}
export function PlanOverview({ filter = "", selected }: { filter?: string; selected?: string }) {
  const { plans, error, manage } = useScope();
  const me = useMe();
  const navigate = useNavigate({ from: "/releases" });
  const result = plans.filter((p) =>
    [label(p), p.change, ...p.keys].join(" ").toLowerCase().includes(filter.toLowerCase().trim()),
  );
  const slice = usePages(
    result,
    JSON.stringify([filter, selected]),
    20,
    result.findIndex((p) => p.id === selected),
  );
  const preview = useQuery({
    queryKey: ["release", selected],
    queryFn: () => releasesApi.release(selected!),
    enabled: !!selected && result.some((p) => p.id === selected),
  });
  return (
    <div className="flex min-w-0 flex-col gap-3 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <input
          type="search"
          aria-label={t("releases.scope.type")}
          className="field min-w-0 max-w-md flex-auto"
          value={filter}
          placeholder={t("releases.scope.type")}
          onChange={(e) =>
            navigate({ search: { view: "planning", filter: e.target.value || undefined }, replace: true })
          }
        />
        {manage !== undefined && <PlanButton canPlan={manage} />}
        {pathVisible(me.data, "/delivery/backlog") && (
          <Link className="btn no-underline" to="/delivery/backlog">
            {t("releases.scope.backlog")}
          </Link>
        )}
      </div>
      <ErrorNote error={error} />
      {!result.length && <p>{t("releases.scope.nothing")}</p>}
      {slice.controls}
      {slice.items.map((p) => (
        <article
          key={p.id}
          className="grid min-w-0 items-center gap-4 rounded-lg border border-hair p-4 md:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_auto]"
        >
          <div className="min-w-0 [overflow-wrap:anywhere]">
            <div className="mb-1 text-[13px] text-muted">
              {p.date || "—"} · {p.environment} {p.frozen && " · " + t("releases.scope.frozen")}
            </div>
            <Link to="/releases/$id" params={{ id: p.id }} className="text-lg font-bold no-underline hover:underline">
              {p.name || p.version}
            </Link>
            <div>
              {p.team}
              {p.name && " · " + p.version}
            </div>
            <ReleaseWindow f={p.window} change={p.change} />
            <Link
              className="block text-sm"
              to="/releases"
              search={{
                view: "planning",
                filter: filter || undefined,
                plan_id: selected === p.id ? undefined : p.id,
              }}
              aria-expanded={selected === p.id}
            >
              {t(selected === p.id ? "releases.scope.close" : "releases.desk.content")}
            </Link>
          </div>
          <div>
            <div className="mb-1 text-xs text-muted">{t("releases.scope.ready")}</div>
            {p.keys.length > 0 && (
              <progress
                className="h-2 w-full accent-[var(--accent)]"
                aria-label={t("releases.scope.ready")}
                max={p.keys.length || 1}
                value={p.done}
              />
            )}
            <div className="mt-1 text-sm">
              {p.keys.length ? t("releases.scope.total", { done: p.done, n: p.keys.length }) : t("releases.desk.empty")}
            </div>
          </div>
          <Link to="/releases/$id" params={{ id: p.id }} className="btn no-underline">
            {t("releases.scope.manage")} →
          </Link>
          {selected === p.id && (
            <div className="col-span-full min-w-0 border-t border-hair pt-3" data-testid="plan-content">
              <ErrorNote error={preview.error} />
              {preview.data && <ScopeContents d={preview.data} />}
            </div>
          )}
        </article>
      ))}
    </div>
  );
}

export function ScopeContents({ d }: { d: ReleaseDetail }) {
  const me = useMe();
  const planned = d.items.filter((i) => d.plan?.status === "planned" || i.manual?.planned);
  const included = d.items.filter((i) => i.proof === "manifest" || i.proof === "attested");
  const excluded = [
    ...new Set([
      ...d.items.filter((i) => i.proof === "absent").map((i) => i.key),
      ...(d.removed ?? []).filter((i) => !d.items.some((item) => item.key === i.key)).map((i) => i.key),
    ]),
  ];
  return (
    <div className="flex min-w-0 flex-col gap-2 text-sm [overflow-wrap:anywhere]">
      {!d.items.length && (
        <p className="m-0 text-muted">{t(d.hidden ? "releases.desk.hidden" : "releases.desk.empty")}</p>
      )}
      {(!!d.items.length || !!excluded.length) && (
        <div className="grid gap-3 sm:grid-cols-3">
          {(
            [
              ["releases.desk.planned", planned.map((i) => i.key)],
              ["releases.desk.included", included.map((i) => i.key)],
              ["releases.desk.excluded", excluded],
            ] as const
          ).map(([label, keys]) => (
            <div key={label}>
              <b>
                {t(label)} · {keys.length}
              </b>
              <div className="flex flex-wrap gap-2">
                {keys.map((key) => (
                  <Link key={key} to="/e/$key" params={{ key }}>
                    {key}
                  </Link>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
      {!!d.dependencies?.length && (
        <div>
          <b>{t("releases.desk.dependencies")}</b>
          {d.dependencies.map((x) => (
            <div key={x.source + x.key}>
              {x.source} →{" "}
              <Link to="/e/$key" params={{ key: x.key }}>
                {x.key}
              </Link>{" "}
              · <span className={x.done ? "text-ok" : "text-flag"}>{x.state}</span>
            </div>
          ))}
        </div>
      )}
      {d.conflicts?.map((c, i) => (
        <p key={i} className="m-0 text-flag">
          {c.message}
        </p>
      ))}
      {pathOn(me.data, "/change/cab") && d.plan?.change?.element_key && (
        <Link to="/change/cab/dossier/$ref" params={{ ref: d.plan.change.element_key }}>
          {t("releases.desk.file")} · {d.plan.change.number}
        </Link>
      )}
    </div>
  );
}

export function ScopeSummary({ d }: { d: ReleaseDetail }) {
  const p = d.plan,
    planned = p?.status === "planned",
    frozen = !!p?.frozen_at;
  const [name, set] = useState(p?.display_name ?? "");
  const [change, show] = useState(false);
  const m = useEdit(() => show(false));
  const done = d.items.filter((i) => i.state_category === "done").length;
  const pending = d.items
    .filter((i) => i.state_category !== "done" && i.state_category !== "cancelled")
    .map((i) => i.key);
  const installed = d.arrived?.filter((e) => e.current).map((e) => e.environment) ?? [];
  const verified = d.items.filter((i) => i.proof === "manifest" || i.proof === "attested").length;
  if (p?.status === "cancelled") return null;
  return (
    <div className="flex min-w-0 flex-col gap-3 rounded-lg border border-hair bg-sel/30 p-4 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong className="text-base [overflow-wrap:anywhere]">
          {p?.display_name || t(planned ? "releases.scope.plannedItems" : "releases.scope.compare")}
        </strong>
        {planned && d.can_manage && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => show(!change)}>
            {t(change ? "releases.scope.close" : "releases.scope.change")}
          </button>
        )}
      </div>
      {d.arrived?.some((a) => a.replaced_by) && (
        <div className="text-flag" data-testid="release-reconfirm">
          {d.arrived
            .filter((a) => a.replaced_by)
            .map((a) => (
              <div key={a.environment}>
                {a.environment} · {d.release.version} → {a.replaced_by}
                {a.artifact_changed && " · " + t("releases.desk.artifactChanged")}
              </div>
            ))}
          {t("releases.desk.recheck")}
        </div>
      )}
      <ScopeContents d={d} />
      <div className="grid gap-3 sm:grid-cols-3">
        {!!d.items.length && (
          <>
            <div>
              <div className="text-muted">{t("releases.scope.ready")}</div>
              <b>{t("releases.scope.total", { done, n: d.items.length })}</b>
              <progress
                aria-label={t("releases.scope.ready")}
                className="mt-1 block h-2 w-full"
                max={d.items.length || 1}
                value={done}
              />
            </div>
            <div>
              <div className="text-muted">{t(planned ? "releases.scope.todo" : "releases.scope.yes")}</div>
              <b>{planned ? pending.length : verified + " / " + d.items.length}</b>
            </div>
          </>
        )}
        <div>
          <div className="text-muted">{t(planned ? "releases.scope.technical" : "releases.scope.where")}</div>
          <b className="[overflow-wrap:anywhere]">
            {planned ? d.release.version : installed.join(", ") || t("releases.scope.noenv")}
          </b>
          {frozen && (
            <div>
              {t("releases.scope.frozen")} · {p.frozen_at!.slice(0, 10)}
            </div>
          )}
        </div>
      </div>
      {change && planned && (
        <div className="flex flex-col gap-3 border-t border-hair pt-3">
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("releases.scope.label")}</span>
              <input className="field" maxLength={160} value={name} onChange={(e) => set(e.target.value)} />
            </label>
            <button
              className="btn"
              type="button"
              disabled={m.isPending}
              onClick={() => m.mutate({ action: "name", plan: p.id, name })}
            >
              {t("releases.scope.save")}
            </button>
          </div>
          {!frozen && (
            <div>
              <p>{t("releases.scope.frozenTip")}</p>
              <button
                className="btn"
                disabled={m.isPending || !d.items.length || !!d.hidden}
                onClick={() => m.mutate({ action: "freeze", plan: p.id })}
              >
                {t("releases.scope.freeze")}
              </button>
            </div>
          )}
          {pending.length > 0 && (
            <div>
              <b>
                {t("releases.scope.later")} · {pending.length}
              </b>
              <Assign from={p.id} keys={pending} done={() => show(false)} />
            </div>
          )}
          <ErrorNote error={m.error} />
        </div>
      )}
      {m.isSuccess && <span role="status">{t("releases.scope.completed")}</span>}
      {!!d.removed?.length && (
        <details>
          <summary className="cursor-pointer">
            {t("releases.scope.moved")} · {d.removed.length}
          </summary>
          {d.removed.map((x, i) => (
            <div key={i} className="mt-2 [overflow-wrap:anywhere]">
              {x.key} · {x.at.slice(0, 10)} · {x.reason} {x.baseline && " · " + t("releases.scope.frozen")}
            </div>
          ))}
        </details>
      )}
      {p && <ReleaseHandoff d={d} plan={p.id} editable={!!planned && !!d.can_manage} />}
      {!planned && <span className="text-muted">{t("releases.scope.hint")}</span>}
    </div>
  );
}
export function ItemProof({ i, d }: { i: ReleaseItem; d: ReleaseDetail }) {
  const [edit, set] = useState(false);
  const [reason, note] = useState("");
  const m = useEdit(() => set(false));
  const ok = i.proof === "manifest" || i.proof === "attested";
  const planned = d.plan?.status === "planned";
  const places = ok
    ? d.arrived
        ?.filter((e) => e.current)
        .map((e) => e.environment)
        .join(", ")
    : "";
  return (
    <div className="col-span-full flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px] sm:col-start-2">
      {d.plan && (
        <span className={i.manual?.planned ? "text-muted" : "font-semibold text-flag"}>
          {t(
            !i.manual?.planned
              ? "releases.scope.new"
              : d.plan.frozen_at && !i.manual.baseline
                ? "releases.scope.diff"
                : "releases.scope.inScope",
          )}
        </span>
      )}
      {i.proof === "absent" && <span className="text-xs text-flag">{t("projects.governance.manifest")}</span>}
      {i.proof && (
        <strong className={ok ? "text-ok" : "text-flag"}>
          {t(`releases.scope.${i.proof}`)}
          {i.evidence && " · " + i.evidence}
        </strong>
      )}
      <span className={i.failed ? "text-danger" : "text-muted"}>
        {i.tests ? `${t("releases.scope.tests")} ${i.passed || 0}/${i.tests}` : t("releases.scope.noTest")}
      </span>
      {ok && <b>{places || t("releases.scope.noenv")}</b>}
      {d.can_manage &&
        !d.release.voided &&
        ((planned && i.manual) || (!planned && i.proof && !ok && (i.proof !== "absent" || d.office))) && (
          <button className="touch-44 text-accent underline" onClick={() => set(!edit)}>
            {t(edit ? "releases.scope.close" : planned ? "releases.scope.move" : "releases.scope.confirm")}
          </button>
        )}
      {edit && planned && <Assign keys={[i.key]} from={d.plan?.id} done={() => set(false)} />}
      {edit && !planned && (
        <div className="flex min-w-0 flex-wrap gap-2">
          <input
            maxLength={1000}
            aria-label={t("releases.scope.reason")}
            placeholder={t("releases.scope.reason")}
            className="field"
            value={reason}
            onChange={(e) => note(e.target.value)}
          />
          <button
            className="btn"
            disabled={m.isPending || !reason.trim()}
            onClick={() =>
              m.mutate({
                action: "confirm",
                plan: d.release.id,
                keys: [i.key],
                reason,
              })
            }
          >
            {t("releases.scope.save")}
          </button>
          <ErrorNote error={m.error} />
        </div>
      )}
    </div>
  );
}

function ReleaseHandoff({ d, plan, editable }: { d: ReleaseDetail; plan: string; editable: boolean }) {
  const duties = d.duties ?? [];
  const people = duties.flatMap((x) => [x.member, x.backup]).filter(Boolean);
  const overlap = new Set(people).size !== people.length;
  return (
    <details className="border-t border-hair pt-3">
      <summary className="cursor-pointer">
        <strong>{t("projects.governance.window")}</strong> ·{" "}
        {t("projects.governance.count", {
          n: duties.filter((x) => x.active || x.available).length,
        })}
        {overlap && <span className="ml-2 text-flag">{t("projects.governance.distinct")}</span>}
      </summary>
      <p className="my-2 text-muted">{t("projects.governance.advice")}</p>
      {d.change_managers?.length || d.operations?.length ? (
        <p>
          {t("projects.governance.source")} · {t("projects.governance.changeManager")}{" "}
          {d.change_managers?.join(", ") || "—"} · {t("projects.governance.oper")} {d.operations?.join(", ") || "—"}
        </p>
      ) : null}
      <div className="grid gap-2 sm:grid-cols-2">
        {(["authorizer", "owner", "executor", "acceptance"] as const).map((role) => {
          const item = duties.find((x) => x.duty === role);
          return (
            <ReleaseAssignment
              key={plan + role + item?.member + item?.backup}
              plan={plan}
              role={role}
              item={item}
              editable={editable}
            />
          );
        })}
      </div>
    </details>
  );
}

function ReleaseAssignment({
  plan,
  role,
  item,
  editable,
}: {
  plan: string;
  role: "owner" | "executor" | "acceptance" | "authorizer";
  item?: NonNullable<ReleaseDetail["duties"]>[number];
  editable: boolean;
}) {
  const [member, pick] = useState(item?.member ?? "");
  const [backup, replace] = useState(item?.backup ?? "");
  const save = useEdit();
  const label = t(`projects.governance.${role}`);
  return (
    <div className="grid min-w-0 content-start gap-1 rounded-md border border-hair p-3">
      <strong>{label}</strong>
      <span>
        {item?.active ? item.name : t("projects.governance.unset")} ·{" "}
        {item?.available ? item.substitute : t("projects.governance.noBackup")}
      </span>
      {editable && (
        <details>
          <summary className="cursor-pointer text-accent">{t("projects.governance.record")}</summary>
          <div className="mt-2 grid gap-2">
            <EntitySelect kind="member" aria-label={label} value={member} onChange={(v) => pick(v as string)} />
            <span>{t("projects.governance.backup")}</span>
            <EntitySelect
              kind="member"
              aria-label={label + " · " + t("projects.governance.backup")}
              value={backup}
              onChange={(v) => replace(v as string)}
            />
            <button
              type="button"
              className="btn"
              disabled={
                save.isPending ||
                (!!backup && (!member || member === backup)) ||
                (member === (item?.member ?? "") && backup === (item?.backup ?? ""))
              }
              onClick={() =>
                save.mutate({
                  action: "duty",
                  plan,
                  duty: role,
                  member,
                  backup,
                })
              }
            >
              {t("projects.governance.record")}
            </button>
            <ErrorNote error={save.error} />
          </div>
        </details>
      )}
    </div>
  );
}
