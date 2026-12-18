// Configurazione di Renovate governato (DevSecOps, passo 5; internal/modules/devsecops/renovate.go):
// per criticità dell'applicazione quanti giorni deve avere una versione prima di proporla e cosa si
// unisce da sé; poi orari, raggruppamento, approvazione delle versioni principali, divieto degli
// override e blocco dei pacchetti sotto correzione. Da qui Regia genera il renovate.json di ogni servizio.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr, type Key } from "../../i18n/core";
import { ErrorNote, SectionTitle } from "../../ui";
import { CRIT_NAME, type FixCrit } from "../../vulnApi";
import { campaignApi, type RenovatePolicy, type RenovatePolicyView } from "../../vulnCampaignApi";
import { problemiPolitica } from "../../vulnCampaign";

export const UNIONE: Record<string, string> = {
  get none() {
    return tr("vulnerabilities.rnv.unione.none");
  },
  get patch() {
    return tr("vulnerabilities.rnv.unione.patch");
  },
  get minor() {
    return tr("vulnerabilities.rnv.unione.minor");
  },
};
const ORARIO: Record<string, string> = {
  get any() {
    return tr("vulnerabilities.rnv.orario.any");
  },
  get weekdays_night() {
    return tr("vulnerabilities.rnv.orario.weekdays_night");
  },
  get weekend() {
    return tr("vulnerabilities.rnv.orario.weekend");
  },
  get monday_morning() {
    return tr("vulnerabilities.rnv.orario.monday_morning");
  },
};

function copy<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

export function RenovatePolicyEditor() {
  const q = useQuery({ queryKey: ["vuln-renovate-policy"], queryFn: campaignApi.renovatePolicy });
  const title = tr("vulnerabilities.rnv.politica.titolo");
  return (
    <section className="flex flex-col gap-4" aria-label={title} data-testid="politica-renovate">
      <SectionTitle
        aside={
          q.data?.default ? (
            <span className="text-[12px] text-muted">{tr("vulnerabilities.rnv.politica.predefinita")}</span>
          ) : undefined
        }
      >
        {title}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{tr("vulnerabilities.rnv.politica.spiega")}</p>
      <ErrorNote error={q.error} />
      {q.data && <Editor v={q.data} />}
    </section>
  );
}

function Editor({ v }: { v: RenovatePolicyView }) {
  const qc = useQueryClient();
  const ro = !v.can_configure;
  const [p, setP] = useState<RenovatePolicy>(() => copy(v.policy));
  const crits = (v.criticalities.length ? v.criticalities : ["low", "medium", "high", "critical"]) as FixCrit[];
  const dirty = JSON.stringify(p) !== JSON.stringify(v.policy);
  const problems = problemiPolitica(p.classes, crits, v.max_days);
  const save = useMutation({
    mutationFn: () => campaignApi.saveRenovatePolicy(p),
    onSuccess: (r) => {
      qc.setQueryData(["vuln-renovate-policy"], r);
      setP(copy(r.policy));
      qc.invalidateQueries({ queryKey: ["vuln-renovate"] });
    },
  });
  const setClass = (k: string, patch: Partial<RenovatePolicy["classes"][string]>) =>
    setP((x) => {
      const n = copy(x);
      n.classes[k] = { ...(n.classes[k] ?? { min_release_age_days: 7, automerge: "none" }), ...patch };
      return n;
    });
  const flag = (
    key: "group_non_major" | "major_approval" | "block_overrides" | "lock_fixes",
    label: string,
    hint: string,
  ) => (
    <label className="flex items-start gap-2">
      <input
        type="checkbox"
        className="mt-1 size-4"
        disabled={ro}
        checked={p[key]}
        onChange={(e) => setP((x) => ({ ...x, [key]: e.target.checked }))}
      />
      <span>
        {label}
        <span className="block text-[12px] text-muted">{hint}</span>
      </span>
    </label>
  );
  return (
    <>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[620px] border-collapse">
          <caption className="sr-only">{tr("vulnerabilities.rnv.politica.tabella")}</caption>
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="w-[240px] border-b-2 border-rule pr-3 text-muted">
                {tr("vulnerabilities.rnv.politica.regola_criticita")}
              </th>
              {crits.map((k) => (
                <th key={k} scope="col" className="border-b-2 border-rule px-2">
                  {CRIT_NAME[k]}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            <tr className="border-b border-hair align-top">
              <th scope="row" className="py-2 pr-3 text-left">
                <span className="font-semibold">{tr("vulnerabilities.rnv.politica.giorni")}</span>
                <span className="block text-[12px] font-normal text-muted">
                  {tr("vulnerabilities.rnv.politica.giorni_hint")}
                </span>
              </th>
              {crits.map((k) => (
                <td key={k} className="px-2 py-2">
                  <input
                    className="field w-full text-right font-mono"
                    type="number"
                    min={0}
                    max={v.max_days}
                    disabled={ro}
                    aria-label={tr("vulnerabilities.rnv.politica.giorni_cella", { criticita: CRIT_NAME[k] })}
                    value={p.classes[k]?.min_release_age_days ?? ""}
                    onChange={(e) =>
                      setClass(k, {
                        min_release_age_days: e.target.value.trim() === "" ? 0 : Math.round(Number(e.target.value)),
                      })
                    }
                  />
                </td>
              ))}
            </tr>
            <tr className="border-b border-hair align-top">
              <th scope="row" className="py-2 pr-3 text-left">
                <span className="font-semibold">{tr("vulnerabilities.rnv.politica.unione")}</span>
                <span className="block text-[12px] font-normal text-muted">
                  {tr("vulnerabilities.rnv.politica.unione_hint")}
                </span>
              </th>
              {crits.map((k) => (
                <td key={k} className="min-w-[8.5rem] px-2 py-2">
                  <Select
                    className="field w-full py-1.5"
                    disabled={ro || k === "critical"}
                    value={p.classes[k]?.automerge ?? "none"}
                    aria-label={tr("vulnerabilities.rnv.politica.unione_cella", { criticita: CRIT_NAME[k] })}
                    onChange={(e) => setClass(k, { automerge: e.target.value as "none" | "patch" | "minor" })}
                  >
                    {(v.automerge.length ? v.automerge : ["none", "patch", "minor"]).map((x) => (
                      <option key={x} value={x}>
                        {UNIONE[x] ?? x}
                      </option>
                    ))}
                  </Select>
                </td>
              ))}
            </tr>
          </tbody>
        </table>
      </div>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.rnv.politica.legenda")}</p>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.rnv.politica.orario")}</span>
          <Select
            className="field"
            disabled={ro}
            value={p.schedule}
            onChange={(e) => setP((x) => ({ ...x, schedule: e.target.value }))}
          >
            {(v.schedules.length ? v.schedules : Object.keys(ORARIO)).map((x) => (
              <option key={x} value={x}>
                {ORARIO[x] ?? x}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.rnv.politica.fuso")}</span>
          <input
            className="field font-mono"
            disabled={ro}
            value={p.timezone}
            onChange={(e) => setP((x) => ({ ...x, timezone: e.target.value }))}
            maxLength={60}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.rnv.politica.limite")}</span>
          <input
            className="field w-24 text-right font-mono"
            type="number"
            min={0}
            max={50}
            disabled={ro}
            value={p.pr_limit}
            onChange={(e) =>
              setP((x) => ({ ...x, pr_limit: e.target.value.trim() === "" ? 0 : Math.round(Number(e.target.value)) }))
            }
          />
          <span className="text-[12px] text-muted">{tr("vulnerabilities.rnv.politica.limite_hint")}</span>
        </label>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {flag("lock_fixes", tr("vulnerabilities.rnv.politica.blocca"), tr("vulnerabilities.rnv.politica.blocca_hint"))}
        {flag(
          "block_overrides",
          tr("vulnerabilities.rnv.politica.override"),
          tr("vulnerabilities.rnv.politica.override_hint"),
        )}
        {flag(
          "group_non_major",
          tr("vulnerabilities.rnv.politica.gruppo"),
          tr("vulnerabilities.rnv.politica.gruppo_hint"),
        )}
        {flag(
          "major_approval",
          tr("vulnerabilities.rnv.politica.major"),
          tr("vulnerabilities.rnv.politica.major_hint"),
        )}
      </div>

      <details className="border-t border-hair pt-2" data-testid="renovate-esempio">
        <summary className="cursor-pointer text-[12.5px] font-semibold text-muted">
          {tr("vulnerabilities.fx.tecnici.titolo")}
        </summary>
        <p className="mt-2 mb-1 text-[12.5px] text-muted">{tr("vulnerabilities.rnv.politica.esempio")}</p>
        <pre className="m-0 max-h-96 overflow-auto border border-hair bg-sel/40 p-3 font-mono text-[12px]">
          {v.example}
        </pre>
      </details>

      {ro ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.rnv.politica.sola_lettura")}</p>
      ) : (
        <div className="flex flex-wrap items-center gap-3 border-t border-hair pt-3">
          <button
            type="button"
            className="btn btn-primary"
            disabled={save.isPending || !dirty || problems.length > 0}
            onClick={() => save.mutate()}
          >
            {tr("vulnerabilities.rnv.politica.salva")}
          </button>
          {dirty && (
            <button type="button" className="btn" onClick={() => setP(copy(v.policy))}>
              {tr("settings.common.annullaLeModifiche")}
            </button>
          )}
          {problems.map((c) => (
            <span key={c} className="text-[12.5px] text-danger">
              {tr(`errors.validation.devsecops.${c}` as Key, { max: v.max_days })}
            </span>
          ))}
          {save.isSuccess && !dirty && (
            <span className="text-[12.5px] text-ok" role="status">
              {tr("vulnerabilities.rnv.politica.salvata")}
            </span>
          )}
          {dirty && <span className="text-[12.5px] text-muted">{tr("settings.vuln.modificheNonSalvate")}</span>}
          <ErrorNote error={save.error} />
        </div>
      )}
    </>
  );
}
