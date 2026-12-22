import { LaunchChecks } from "./LaunchChecks";
import { LaunchTasks } from "./LaunchTasks";
import { LaunchProcesses } from "./LaunchProcesses";
import { LaunchPeople } from "./LaunchPeople";
import { useState, type ReactNode } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { call } from "../../http";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { Select } from "../../components/select";
import type { ModelKey } from "../../api/setupApi";
import { modulesApi } from "../../modules";
import { goals, profile, suggest, toggleGoal, template, type LaunchDraft, type Plan } from "./launch";

type Models = (k: ModelKey) => ReactNode;
const endpoint = "/setup/guida";
export function LaunchGuide({ models }: { models: Models }) {
  const t = useT();
  const me = useMe().data?.active_tenant;
  const admin = me?.permissions.some((k) => k === "*" || k === "tenant.admin");
  const query = useQuery({
    queryKey: ["avvio", "guida", me?.tenant_id],
    queryFn: () => call<LaunchDraft>("GET", endpoint),
    enabled: !!admin,
    retry: false,
  });
  if (!admin) return <p>{t("setupGuide.admin")}</p>;
  if (query.error) return <ErrorNote error={query.error} />;
  if (!query.data) return <Loading />;
  return <Wizard key={me?.tenant_id} initial={query.data} models={models} />;
}

function Wizard({ initial, models }: { initial: LaunchDraft; models: Models }) {
  const [draft, setDraft] = useState(initial);
  const qc = useQueryClient();
  const t = useT();
  const plan = draft.plan;
  const step = plan.step;
  const save = useMutation({
    mutationFn: (changes: Partial<Plan>) =>
      call<LaunchDraft>("PUT", endpoint, { revision: draft.revision, plan: { ...plan, ...changes } }),
    onSuccess: (data) => {
      setDraft(data);
      qc.invalidateQueries({ queryKey: ["avvio", "guida"] });
    },
  });
  const pending = save.isPending;
  const update = (patch: Partial<Plan>) => {
    if (!pending) save.mutate(patch);
  };
  const steps = [0, 1, 2, 3, 4, 5];
  return (
    <div className="grid min-w-0 gap-5">
      <nav className="flex flex-wrap gap-1" aria-label={t("settings.avvio.tab.guide")}>
        {steps.map((n) => (
          <button
            key={n}
            className={`btn ${n === step ? "bg-sel text-accent" : "btn-quiet"}`}
            aria-current={step === n ? "step" : undefined}
            disabled={pending || step === n}
            onClick={() => update({ step: n })}
          >
            {n + 1} · {t(`setupGuide.step${n}` as Key)}
          </button>
        ))}
      </nav>
      <div className="flex flex-wrap justify-between gap-2 text-[13px] text-muted">
        <span>{t("setupGuide.progress", { n: step + 1 })}</span>
        <span role="status">{pending ? t("setupGuide.saving") : draft.revision > 0 ? t("setupGuide.saved") : ""}</span>
      </div>
      {save.error && (
        <div>
          <ErrorNote error={save.error} />
          <button className="btn" onClick={() => location.reload()}>
            {t("setupGuide.reload")}
          </button>
        </div>
      )}
      {step === 0 && (
        <div className="grid gap-4">
          <h2 className="text-xl font-semibold">{t("setupGuide.start")}</h2>
          <p className="text-muted">{t("setupGuide.startHint")}</p>
          <div className="grid gap-4 sm:grid-cols-2">
            {(Object.keys(profile) as (keyof typeof profile)[]).map((k) => (
              <label key={k} className="grid gap-1">
                {t(`setupGuide.${k}`)}
                <Select disabled={pending} value={plan[k]} onChange={(e) => update({ [k]: e.target.value })}>
                  {profile[k].map((v) => (
                    <option key={v} value={v}>
                      {t(`setupGuide.${v}`)}
                    </option>
                  ))}
                </Select>
              </label>
            ))}
          </div>
          <button
            className="btn justify-self-start"
            disabled={pending}
            onClick={() => update({ modules: suggest(plan) })}
          >
            {t("setupGuide.recommend")}
          </button>
          <div className="grid gap-x-4 sm:grid-cols-2">
            {goals.map((k) => (
              <label key={k} className="flex min-h-11 items-center gap-2 border-b border-hair py-2">
                <input
                  type="checkbox"
                  checked={plan.modules.includes(k)}
                  disabled={
                    pending ||
                    (plan.modules.length === 1 && plan.modules[0] === k) ||
                    (k === "architecture" && plan.modules.includes("continuity"))
                  }
                  onChange={() => update({ modules: toggleGoal(plan.modules, k) })}
                />
                {t(`setupGuide.${k}`)}
              </label>
            ))}
          </div>
          {plan.modules.includes("continuity") && <p>{t("setupGuide.depends")}</p>}
        </div>
      )}
      {step === 1 && <ModulePlan plan={plan} models={models} />}
      {step === 2 && <LaunchPeople draft={draft} />}
      {step === 3 && <LaunchProcesses plan={plan} />}
      {step === 4 && <LaunchTasks admin />}
      {step === 5 && <LaunchChecks draft={draft} go={(step) => update({ step })} />}
      <div className="flex flex-wrap justify-between gap-2 border-t border-hair pt-4">
        <button className="btn" disabled={pending || step === 0} onClick={() => update({ step: step - 1 })}>
          {t("setupGuide.back")}
        </button>
        {step < 5 && (
          <button className="btn btn-primary" disabled={pending} onClick={() => update({ step: step + 1 })}>
            {t("setupGuide.next")}
          </button>
        )}
      </div>
    </div>
  );
}

function ModulePlan({ plan, models }: { plan: Plan; models: Models }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["tenant-modules"], queryFn: modulesApi.list });
  const missing = plan.modules.filter((k) => !q.data?.items.find((i) => i.key === k)?.enabled);
  const apply = useMutation({
    mutationFn: () => modulesApi.save(Object.fromEntries(missing.map((k) => [k, true]))),
    onSuccess: (data) => {
      qc.setQueryData(["tenant-modules"], data);
      for (const key of ["me", "chi-fa-cosa", "avvio", "cve-profile"]) qc.invalidateQueries({ queryKey: [key] });
    },
  });
  const model = template(plan);
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading />;
  return (
    <div className="grid gap-3">
      <h2 className="text-xl font-semibold">{t("setupGuide.modulesTitle")}</h2>
      <p>{t("setupGuide.modulesHint")}</p>
      {plan.modules.map((k) => (
        <div key={k} className="flex flex-wrap justify-between gap-2 border-b border-hair pb-2">
          {t(`setupGuide.${k}` as Key)}
          <span className={missing.includes(k) ? "text-flag" : "text-ok"}>
            {t(missing.includes(k) ? "setupGuide.missing" : "setupGuide.enabled")}
          </span>
        </div>
      ))}
      <ErrorNote error={apply.error} />
      <div className="flex flex-wrap gap-3">
        {!!missing.length && (
          <button className="btn btn-primary" disabled={apply.isPending} onClick={() => apply.mutate()}>
            {t("setupGuide.enable")}
          </button>
        )}
        <a className="btn" href="/settings/modules">
          {t("setupGuide.manage")}
        </a>
      </div>
      {model ? (
        <details>
          <summary className="py-2 font-semibold">{t("setupGuide.template")}</summary>
          <p className="mb-4 text-flag">{t("setupGuide.optional")}</p>
          {models(model)}
        </details>
      ) : (
        <p>{t("setupGuide.standard")}</p>
      )}
    </div>
  );
}
