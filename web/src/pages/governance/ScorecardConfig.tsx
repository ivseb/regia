import { OptionSelect, Select } from "../../components/select";
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, portfolioApi, type ScorecardDefinition } from "../../api";
import { ScorecardEditor } from "../configEditors/ScorecardEditor";
import { ErrorNote, ROLE_NAMES, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";

// Configurazione della scorecard (versionata come i processi) e della graduatoria.
// La definizione si modifica con l'editor visuale (configEditors/ScorecardEditor).
// Ogni pubblicazione crea una nuova versione; i punteggi già dati restano sulla loro.

export function ScorecardConfig({ scorecardKey }: { scorecardKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const sc = useQuery({ queryKey: ["scorecard", scorecardKey], queryFn: () => portfolioApi.scorecard(scorecardKey) });
  const refresh = (data: unknown) => {
    qc.setQueryData(["scorecard", scorecardKey], data);
    qc.invalidateQueries({ queryKey: ["ranking"] });
    qc.invalidateQueries({ queryKey: ["evaluation"] });
  };
  if (sc.error)
    return (
      <div className="px-4 py-5 md:px-7">
        <ErrorNote error={sc.error} />
      </div>
    );
  if (!sc.data) return null;
  const cur = sc.data.current;

  return (
    <div className="flex flex-col gap-6 px-4 py-5 md:px-7">
      {cur?.definition && (
        <section className="flex flex-col gap-2">
          <SectionTitle
            aside={
              <span className="font-mono text-[12px] text-muted">
                {t("settings.scorecard.published", { version: cur.version, date: date(cur.published_at) })}
              </span>
            }
          >
            {cur.definition.name}
          </SectionTitle>
          {cur.definition.description && <p className="m-0 max-w-3xl text-muted">{cur.definition.description}</p>}
          <p className="m-0 text-[12.5px]">
            {t("settings.scorecard.scorers", {
              roles: cur.definition.scorer_roles.map((r) => ROLE_NAMES[r] ?? r).join(", "),
            })}
          </p>
          <CriteriaTable def={cur.definition} />
        </section>
      )}

      <section className="flex flex-col gap-2">
        <SectionTitle>{t("settings.common.versioni")}</SectionTitle>
        <ul className="m-0 flex list-none flex-col p-0">
          {sc.data.versions.map((v) => (
            <li
              key={v.id}
              className="grid grid-cols-[48px_110px_minmax(0,1fr)_auto] items-baseline gap-2 border-b border-hair py-1.5 text-[12.5px]"
            >
              <span className="font-mono font-semibold">v{v.version}</span>
              <span className={v.status === "published" ? "font-semibold text-accent" : "text-muted"}>
                {t(`settings.qEditor.status.${v.status}`)}
              </span>
              <span className="min-w-0 [overflow-wrap:anywhere] text-muted">{v.notes || "—"}</span>
              <span className="font-mono text-muted tabular">
                {t("settings.scorecard.scoreCount", { count: v.results })}
              </span>
            </li>
          ))}
        </ul>
      </section>

      {sc.data.can_edit && <ScorecardEditor sc={sc.data} scorecardKey={scorecardKey} onSaved={refresh} />}
      <SettingsForm />
    </div>
  );
}

function CriteriaTable({ def }: { def: ScorecardDefinition }) {
  const t = useT();
  const tot = def.criteria.reduce((s, c) => s + c.weight, 0);
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[560px] border-collapse text-[12.5px] tabular">
        <thead>
          <tr className="label h-8 text-left">
            <th className="border-b-2 border-rule pr-2">{t("settings.scorecard.criterio")}</th>
            <th className="border-b-2 border-rule px-2 text-right">{t("settings.common.peso")}</th>
            <th className="border-b-2 border-rule px-2">{t("settings.scorecard.scala")}</th>
            <th className="border-b-2 border-rule pl-2">{t("settings.scorecard.proposedValue")}</th>
          </tr>
        </thead>
        <tbody>
          {def.criteria.map((c) => (
            <tr key={c.key} className="border-b border-hair align-top">
              <td className="py-1.5 pr-2">
                <span className="font-semibold">{c.name}</span>
                {c.direction === "lower_better" && (
                  <span className="ml-1.5 text-muted">{t("settings.scorecard.lowerIsBetter")}</span>
                )}
                {c.description && <span className="block text-muted">{c.description}</span>}
              </td>
              <td className="px-2 py-1.5 text-right font-mono whitespace-nowrap">
                {Math.round((100 * c.weight) / tot)}%<span className="block text-muted">{c.weight}</span>
              </td>
              <td className="px-2 py-1.5">
                {c.scale.map((l) => (
                  <span key={l.value} className="block whitespace-nowrap">
                    <span className="font-mono">{l.value}</span> {l.label}
                  </span>
                ))}
              </td>
              <td className="py-1.5 pl-2">
                {(c.suggest ?? []).map((s, i) => (
                  <span key={i} className="block">
                    <span className="font-mono">{s.when}</span> →{" "}
                    <span className="font-mono font-semibold">{s.value}</span>
                  </span>
                ))}
                {c.suggest_fact && <span className="block font-mono">{c.suggest_fact}</span>}
                {!c.suggest?.length && !c.suggest_fact && <span className="text-muted">—</span>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function SettingsForm() {
  const t = useT();
  const qc = useQueryClient();
  const rk = useQuery({ queryKey: ["ranking"], queryFn: portfolioApi.ranking });
  const st = rk.data?.settings;
  const [mandatory, setMandatory] = useState(true);
  const [basis, setBasis] = useState<"low" | "mid" | "high">("high");
  const type = useQuery({ queryKey: ["type", "business_request"], queryFn: () => api.type("business_request") });
  const [phases, setPhases] = useState<string[]>([]);
  const [roles, setRoles] = useState("");
  useEffect(() => {
    if (!st) return;
    setMandatory(st.mandatory_first);
    setBasis(st.estimate_basis);
    setPhases(st.excluded_phases);
    setRoles(st.rank_roles.join(", "));
  }, [st]);
  const save = useMutation({
    mutationFn: () =>
      portfolioApi.updateSettings({
        mandatory_first: mandatory,
        estimate_basis: basis,
        excluded_phases: phases,
        rank_roles: roles
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ranking"] }),
  });
  if (!rk.data || !st) return null;
  const can = rk.data.can_admin;
  // Una fase salvata che il processo non ha più resta in elenco, così si vede e si può togliere.
  const phaseNames = [...new Set([...(type.data?.states ?? []).map((x) => x.name), ...phases])];
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={
          st.updated_by && (
            <span className="text-[12px] text-muted">{t("settings.scorecard.updatedBy", { name: st.updated_by })}</span>
          )
        }
      >
        {t("settings.scorecard.rankingSettings")}
      </SectionTitle>
      <form
        className="grid max-w-3xl grid-cols-1 gap-3 md:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="flex items-center gap-2">
          <input type="checkbox" disabled={!can} checked={mandatory} onChange={(e) => setMandatory(e.target.checked)} />
          {t("settings.scorecard.regulatoryObligationsOnTop")}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.scorecard.estimateThatAddsUp")}</span>
          <Select
            className="field"
            disabled={!can}
            value={basis}
            onChange={(e) => setBasis(e.target.value as typeof basis)}
          >
            <option value="high">{t("settings.scorecard.maxPrudent")}</option>
            <option value="mid">{t("settings.scorecard.media")}</option>
            <option value="low">{t("settings.scorecard.minima")}</option>
          </Select>
        </label>
        <div className="flex flex-col gap-1">
          <span className="label" id="ranking-excluded-phases">
            {t("settings.scorecard.excludedStages")}
          </span>
          <OptionSelect
            multiple
            aria-labelledby="ranking-excluded-phases"
            disabled={!can}
            options={phaseNames.map((name) => ({ value: name, label: name }))}
            value={phases}
            onChange={setPhases}
            placeholder={t("settings.scorecard.addStage")}
          />
          <span className="text-[12.5px] text-muted">{t("settings.scorecard.excludedStagesHint")}</span>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.scorecard.rolesThatForce")}</span>
          <input className="field font-mono" disabled={!can} value={roles} onChange={(e) => setRoles(e.target.value)} />
        </label>
        {can && (
          <div className="md:col-span-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("settings.common.saveSettings")}
            </button>
          </div>
        )}
        <div className="md:col-span-2">
          <ErrorNote error={save.error} />
        </div>
      </form>
    </section>
  );
}
