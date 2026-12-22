// Configurazione delle correzioni giudicate (DevSecOps, passo 3; internal/modules/devsecops/metrics/fixpolicy.go):
// la tabella strada × criticità dell'applicazione (verde, giallo o rosso), le soglie che alzano il
// verdetto, chi firma il giallo e se il rosso chiede due firme. Salvare rivaluta le correzioni in corso.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { ErrorNote, SectionTitle } from "../../components/ui";
import {
  CRIT_NAME,
  vulnApi,
  type FixClass,
  type FixCrit,
  type FixPolicy,
  type FixPolicyView,
  type Verdict,
} from "../../api/vulnApi";
import { missingBoxes } from "./vulnFix";
import { VERDICT_NAME } from "./Fixes";

const CLASS_NAME: Record<FixClass, { label: string; hint: string }> = {
  update: {
    get label() {
      return tr("vulnerabilities.fx.route.update");
    },
    get hint() {
      return tr("vulnerabilities.fx.politica.update_hint");
    },
  },
  major: {
    get label() {
      return tr("vulnerabilities.fx.route.major");
    },
    get hint() {
      return tr("vulnerabilities.fx.politica.major_hint");
    },
  },
  override: {
    get label() {
      return tr("vulnerabilities.fx.route.override");
    },
    get hint() {
      return tr("vulnerabilities.fx.politica.override_hint");
    },
  },
};
const VERDICTS: Verdict[] = ["green", "yellow", "red"];
const MARK: Record<string, string> = { green: "border-l-ok", yellow: "border-l-flag", red: "border-l-danger" };

function copy<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T;
}

export function FixPolicyEditor() {
  const q = useQuery({ queryKey: ["vuln-fix-policy"], queryFn: vulnApi.fixPolicy });
  const title = tr("vulnerabilities.fx.politica.titolo");
  return (
    <section className="flex flex-col gap-4" aria-label={title} data-testid="politica-correzioni">
      <SectionTitle
        aside={
          q.data?.default ? (
            <span className="text-[12px] text-muted">{tr("vulnerabilities.fx.politica.default")}</span>
          ) : undefined
        }
      >
        {title}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{tr("vulnerabilities.fx.politica.spiega")}</p>
      <ErrorNote error={q.error} />
      {q.data && <Editor v={q.data} />}
    </section>
  );
}

function Editor({ v }: { v: FixPolicyView }) {
  const qc = useQueryClient();
  const ro = !v.can_configure;
  const [p, setP] = useState<FixPolicy>(() => copy(v.policy));
  const classes = (v.classes.length ? v.classes : Object.keys(CLASS_NAME)) as FixClass[];
  const crits = (v.criticalities.length ? v.criticalities : ["low", "medium", "high", "critical"]) as FixCrit[];
  const dirty = JSON.stringify(p) !== JSON.stringify(v.policy);
  const missing = missingBoxes(p.matrix, classes, crits);
  const save = useMutation({
    mutationFn: () => vulnApi.saveFixPolicy(p),
    onSuccess: (r) => {
      qc.setQueryData(["vuln-fix-policy"], r.policy);
      qc.invalidateQueries({ queryKey: ["vuln"] });
    },
  });
  const cell = (c: FixClass, k: FixCrit, val: string) =>
    setP((x) => {
      const n = copy(x);
      n.matrix[c] = { ...n.matrix[c], [k]: val as Verdict };
      return n;
    });
  const num = (s: string) => (s.trim() === "" ? 0 : Number(s));
  return (
    <>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[620px] border-collapse">
          <caption className="sr-only">{tr("vulnerabilities.fx.politica.tabella")}</caption>
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="w-[240px] border-b-2 border-rule pr-3 text-muted">
                {tr("vulnerabilities.fx.politica.route_criticality")}
              </th>
              {crits.map((k) => (
                <th key={k} scope="col" className="border-b-2 border-rule px-2">
                  {CRIT_NAME[k]}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {classes.map((c) => (
              <tr key={c} className="border-b border-hair align-top">
                <th scope="row" className="py-2 pr-3 text-left">
                  <span className="font-semibold">{CLASS_NAME[c]?.label ?? c}</span>
                  {CLASS_NAME[c] && (
                    <span className="block text-[12px] font-normal text-muted">{CLASS_NAME[c].hint}</span>
                  )}
                </th>
                {crits.map((k) => {
                  const val = p.matrix[c]?.[k] ?? "";
                  return (
                    <td key={k} className="px-2 py-2">
                      <Select
                        aria-label={tr("vulnerabilities.fx.politica.cella", {
                          strada: CLASS_NAME[c]?.label ?? c,
                          criticita: CRIT_NAME[k],
                        })}
                        className={`field w-full border-l-4 py-1.5 ${MARK[val] ?? ""}`}
                        disabled={ro}
                        value={val}
                        onChange={(e) => cell(c, k, e.target.value)}
                      >
                        {!val && <option value="">—</option>}
                        {VERDICTS.map((x) => (
                          <option key={x} value={x}>
                            {VERDICT_NAME[x]}
                          </option>
                        ))}
                      </Select>
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.fx.politica.legenda")}</p>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.fx.politica.copertura")}</span>
          <span className="flex items-center gap-2">
            <input
              className="field w-24 text-right font-mono"
              type="number"
              min={0}
              max={100}
              step={0.5}
              disabled={ro}
              value={p.max_coverage_drop}
              onChange={(e) => setP((x) => ({ ...x, max_coverage_drop: num(e.target.value) }))}
            />
            <span>{tr("vulnerabilities.fx.politica.punti")}</span>
          </span>
          <span className="text-[12px] text-muted">{tr("vulnerabilities.fx.politica.coverage_hint")}</span>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.fx.politica.righe")}</span>
          <span className="flex items-center gap-2">
            <input
              className="field w-24 text-right font-mono"
              type="number"
              min={0}
              max={100000}
              disabled={ro}
              value={p.max_code_lines_green}
              onChange={(e) => setP((x) => ({ ...x, max_code_lines_green: Math.round(num(e.target.value)) }))}
            />
            <span>{tr("vulnerabilities.fx.politica.rows_merged")}</span>
          </span>
          <span className="text-[12px] text-muted">{tr("vulnerabilities.fx.politica.rows_hint")}</span>
        </label>
        <label className="flex items-start gap-2">
          <input
            type="checkbox"
            className="mt-1 size-4"
            disabled={ro}
            checked={p.require_tests}
            onChange={(e) => setP((x) => ({ ...x, require_tests: e.target.checked }))}
          />
          <span>
            {tr("vulnerabilities.fx.politica.prove")}
            <span className="block text-[12px] text-muted">{tr("vulnerabilities.fx.politica.prove_hint")}</span>
          </span>
        </label>
        <label className="flex items-start gap-2">
          <input
            type="checkbox"
            className="mt-1 size-4"
            disabled={ro}
            checked={p.red_two_people}
            onChange={(e) => setP((x) => ({ ...x, red_two_people: e.target.checked }))}
          />
          <span>
            {tr("vulnerabilities.fx.politica.two_signatures")}
            <span className="block text-[12px] text-muted">
              {tr("vulnerabilities.fx.politica.two_signatures_hint")}
            </span>
          </span>
        </label>
      </div>

      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
        <legend className="label mb-1 p-0">{tr("vulnerabilities.fx.politica.who_signs")}</legend>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="radio"
            name="fix-approvers"
            className="size-4"
            disabled={ro}
            checked={p.approvers === "security"}
            onChange={() => setP((x) => ({ ...x, approvers: "security" }))}
          />
          {tr("vulnerabilities.fx.politica.only_security")}
        </label>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="radio"
            name="fix-approvers"
            className="size-4"
            disabled={ro}
            checked={p.approvers === "security_or_lead"}
            onChange={() => setP((x) => ({ ...x, approvers: "security_or_lead" }))}
          />
          {tr("vulnerabilities.fx.politica.also_contact")}
        </label>
        <span className="text-[12px] text-muted">{tr("vulnerabilities.fx.politica.red_security")}</span>
      </fieldset>

      {ro ? (
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.fx.politica.read_only")}</p>
      ) : (
        <div className="flex flex-wrap items-center gap-3 border-t border-hair pt-3">
          <button
            type="button"
            className="btn btn-primary"
            disabled={save.isPending || !dirty || missing.length > 0}
            onClick={() => save.mutate()}
          >
            {tr("vulnerabilities.fx.politica.salva")}
          </button>
          {dirty && (
            <button type="button" className="btn" onClick={() => setP(copy(v.policy))}>
              {tr("settings.common.discardChanges")}
            </button>
          )}
          {missing.length > 0 && (
            <span className="text-[12.5px] text-danger">{tr("errors.validation.devsecops.fix_matrix")}</span>
          )}
          {save.isSuccess && !dirty && (
            <span className="text-[12.5px] text-ok" role="status">
              {tr("vulnerabilities.fx.politica.salvata", { count: save.data.recomputed })}
            </span>
          )}
          {dirty && <span className="text-[12.5px] text-muted">{tr("settings.vuln.unsavedChanges")}</span>}
          <ErrorNote error={save.error} />
        </div>
      )}
    </>
  );
}
