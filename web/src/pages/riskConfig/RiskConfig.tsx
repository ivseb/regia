// Configurazione di rischi e incidenti (piano, passo 20): matrici con livelli e fasce,
// soglia di attenzione, preavvisi e colonne del registro delle informazioni, politica di
// accettazione, schemi di classificazione degli incidenti con criteri, regola dell'esito e
// tappe di notifica. Tutto per tenant; export e import in JSON.
import { WaitingProposals } from "../../components/WaitingProposals";
import { Select } from "../../components/select";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle, Loading } from "../../components/ui";
import {
  riskApi,
  type Band,
  type Criterion,
  type Matrix,
  type RiskConfig as Config,
  type Scheme,
  type Settings,
  type Stage,
  type Tone,
} from "../../api/riskApi";
import { Heatmap } from "../../components/riskUi";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { useTypeFacts } from "../../api/configHubApi";
import type { FactInfo } from "../../api";
import { phrase } from "../../configHub/groups";
import { factValueNames } from "../processEditor/model";
import { WhoApproves } from "../whoApproves/WhoApproves";
import { DueAdvanced, DueRows, Timeline } from "./Deadlines";
import { LatestChanges } from "../../configHub/LatestChanges";
import { RegulationsEditor } from "./Regulations";
import { ComplianceSettings } from "./ComplianceSettings";

const TONES: Record<Tone, string> = {
  get ok() {
    return tr("settings.risk.tone.ok");
  },
  get neutral() {
    return tr("settings.risk.tone.neutral");
  },
  get accent() {
    return tr("settings.risk.tone.accent");
  },
  get danger() {
    return tr("settings.risk.tone.danger");
  },
};

export default function RiskConfig() {
  const t = useT();
  const cfg = useQuery({ queryKey: ["risk", "config"], queryFn: riskApi.config });
  const c = cfg.data;
  if (cfg.error) return <ErrorNote error={cfg.error} />;
  if (!c) return <Loading className="text-muted" />;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">
        {t("settings.risk.matricesThresholdsPolicyOf")}
        {!c.can_edit && t("settings.risk.toEditMatricesAnd")}
      </p>
      <RegulationsEditor />
      <ComplianceSettings />
      <WaitingProposals kinds={["risk_matrix", "risk_acceptance_policy"]} />
      {c.matrices.map((m) => (
        <MatrixEditor key={m.key} m={m} c={c} />
      ))}
      {c.can_edit && <NewMatrix />}
      <SettingsEditor c={c} />
      <PolicyEditor c={c} />
      {c.schemes.map((s) => (
        <SchemeEditor key={s.key} s={s} canEdit={c.can_edit_schemes} />
      ))}
      {c.can_edit && <ImportExport />}
      <LatestChanges area="risks" enabled={c.can_edit} />
    </>
  );
}

function useSaved() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["risk"] });
}

// ---------------------------------------------------------------------
// Matrici

/** Le stesse righe del registro, senza scritture e senza estrapolare i rischi non visibili. */
function ThresholdPreview({ matrix }: { matrix: Matrix }) {
  const t = useT();
  const reg = useQuery({
    queryKey: ["risk", "register", { stage: "open" }],
    queryFn: () => riskApi.risks({ stage: "open" }),
    retry: false,
  });
  if (reg.isPending) return <Loading rows={1} />;
  if (!reg.data || reg.isError || !matrix.id) return <p>{t("settings.qa.previewMissing")}</p>;
  const risks = reg.data.items.filter((it) => it.matrix_id === matrix.id);
  const assessed = risks.flatMap((it) => {
    const score = it.residual ?? it.inherent;
    if (!score) return [];
    return [
      { it, before: score.over_appetite, after: matrix.appetite_score !== null && score.score > matrix.appetite_score },
    ];
  });
  const changed = assessed.filter((r) => r.before !== r.after);
  return (
    <section
      aria-live="polite"
      className="min-w-0 border-l-4 border-accent bg-sel/30 p-3 text-[14px]"
      data-testid="anteprima-soglia"
    >
      <strong>
        {t("settings.qa.previewTitle", {
          before: assessed.filter((r) => r.before).length,
          after: assessed.filter((r) => r.after).length,
        })}
      </strong>
      <p className="m-0">
        {t("settings.qa.previewBasis", { n: risks.length, missing: risks.length - assessed.length })}
      </p>
      {reg.data.partial && <b>{t("settings.qa.partial")}</b>}
      {changed.length > 0 && (
        <details>
          <summary className="cursor-pointer py-2">{t("settings.qa.previewChanged", { n: changed.length })}</summary>
          <ul className="max-h-60 overflow-y-auto pl-4">
            {changed.map(({ it, after }) => (
              <li key={it.id} className="break-words">
                {it.key} · {it.title} · {after ? t("settings.qa.enters") : t("settings.qa.leaves")}
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}

function MatrixEditor({ m, c }: { m: Matrix; c: Config }) {
  const t = useT();
  const saved = useSaved();
  const [draft, setDraft] = useState<Matrix | null>(null);
  const save = useMutation({
    mutationFn: (x: Matrix) => riskApi.saveMatrix(x),
    onSuccess: () => (setDraft(null), saved()),
  });
  const x = draft ?? m;
  const edit = (fn: (d: Matrix) => void) => {
    const d = structuredClone(x);
    fn(d);
    setDraft(d);
  };
  const resize = (kind: "likelihood" | "impact", n: number) =>
    edit((d) => {
      const cur = d[kind];
      d[kind] = Array.from(
        { length: n },
        (_, i) => cur[i] ?? { value: i + 1, name: tr("settings.risk.levelDefault", { n: i + 1 }) },
      );
      const max = d.likelihood.length * d.impact.length;
      const last = d.bands[d.bands.length - 1];
      if (last) last.max = max;
    });
  const cells = x.likelihood.flatMap((l) =>
    x.impact.map((i) => {
      const score = l.value * i.value;
      const b = x.bands.find((b) => score >= b.min && score <= b.max);
      return {
        likelihood: l.value,
        impact: i.value,
        score,
        band: b?.key ?? "",
        tone: b?.tone ?? ("neutral" as Tone),
        count: 0,
        keys: [],
      };
    }),
  );
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.risk.matrixNamed", { name: m.name })}>
      <SectionTitle
        aside={
          c.can_edit && !draft ? (
            <button className="text-[12px] text-accent underline" onClick={() => setDraft(structuredClone(m))}>
              {t("settings.common.modifica")}
            </button>
          ) : undefined
        }
      >
        {t("settings.risk.matrixTitle", { name: m.name })}
        {m.default ? t("settings.risk.default") : ""}
      </SectionTitle>
      <div className="grid min-w-0 grid-cols-1 gap-6 lg:grid-cols-[minmax(0,380px)_minmax(0,1fr)]">
        <Heatmap matrix={x} cells={cells} label={t("settings.risk.matrixBands", { name: x.name })} />
        {draft ? (
          <form
            className="flex min-w-0 flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate(draft);
            }}
          >
            <div className="flex flex-wrap gap-3">
              <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
                <span className="label">{t("settings.common.nome")}</span>
                <input className="field" value={x.name} onChange={(e) => edit((d) => (d.name = e.target.value))} />
              </label>
              <label className="flex w-40 flex-col gap-1">
                <span className="label">{t("settings.risk.warningThreshold")}</span>
                <input
                  className="field"
                  inputMode="numeric"
                  value={x.appetite_score ?? ""}
                  onChange={(e) =>
                    edit((d) => (d.appetite_score = e.target.value === "" ? null : Number(e.target.value)))
                  }
                />
              </label>
              <label className="flex items-center gap-2 pb-2 text-[13px]">
                <input
                  type="checkbox"
                  checked={x.default}
                  onChange={(e) => edit((d) => (d.default = e.target.checked))}
                />
                {t("settings.risk.default2")}
              </label>
            </div>
            {m.appetite_score !== x.appetite_score &&
              (x.appetite_score === null || Number.isInteger(x.appetite_score)) && <ThresholdPreview matrix={x} />}
            {(["likelihood", "impact"] as const).map((kind) => (
              <fieldset key={kind} className="m-0 flex flex-col gap-1 border-0 p-0">
                <legend className="label mb-1 flex items-center gap-2">
                  {kind === "likelihood" ? t("settings.risk.likelihood") : t("settings.risk.impatto")}
                  <Select
                    aria-label={t("settings.risk.numberOfLevels")}
                    className="field w-16 py-0"
                    value={x[kind].length}
                    onChange={(e) => resize(kind, Number(e.target.value))}
                  >
                    {[2, 3, 4, 5, 6, 7].map((n) => (
                      <option key={n}>{n}</option>
                    ))}
                  </Select>
                </legend>
                {x[kind].map((lv, i) => (
                  <div key={i} className="flex flex-wrap gap-2">
                    <span className="w-6 pt-1.5 font-mono text-[12px] text-muted">{lv.value}</span>
                    <input
                      className="field w-40"
                      aria-label={t("settings.risk.levelName", { n: lv.value })}
                      value={lv.name}
                      onChange={(e) => edit((d) => (d[kind][i].name = e.target.value))}
                    />
                    <input
                      className="field min-w-0 flex-[1_1_220px]"
                      aria-label={t("settings.risk.levelDescription", { n: lv.value })}
                      value={lv.description ?? ""}
                      onChange={(e) => edit((d) => (d[kind][i].description = e.target.value))}
                    />
                  </div>
                ))}
              </fieldset>
            ))}
            <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
              <legend className="label mb-1">
                {t("settings.risk.scoreBands", { max: x.likelihood.length * x.impact.length })}
              </legend>
              {x.bands.map((b, i) => (
                <BandRow
                  key={i}
                  b={b}
                  onChange={(nb) => edit((d) => (d.bands[i] = nb))}
                  onRemove={x.bands.length > 2 ? () => edit((d) => d.bands.splice(i, 1)) : undefined}
                />
              ))}
              {x.bands.length < 6 && (
                <button
                  type="button"
                  className="self-start text-[12px] text-accent underline"
                  onClick={() =>
                    edit((d) =>
                      d.bands.push({
                        key: `fascia_${d.bands.length + 1}`,
                        name: t("settings.risk.newBand"),
                        min: 0,
                        max: 0,
                        tone: "danger",
                      }),
                    )
                  }
                >
                  {t("settings.risk.addABand")}
                </button>
              )}
            </fieldset>
            <div className="flex gap-2">
              <button className="btn btn-primary" disabled={save.isPending}>
                {t("settings.risk.saveMatrix")}
              </button>
              <button type="button" className="btn" onClick={() => setDraft(null)}>
                {t("settings.common.annulla")}
              </button>
            </div>
            <ErrorNote error={save.error} />
          </form>
        ) : (
          <p className="m-0 text-[13px] text-muted">{m.description || t("settings.risk.likelihoodImpactScore")}</p>
        )}
      </div>
    </section>
  );
}

function BandRow({ b, onChange, onRemove }: { b: Band; onChange: (b: Band) => void; onRemove?: () => void }) {
  const t = useT();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <input
        className="field w-28 font-mono"
        aria-label={t("settings.risk.bandKey")}
        value={b.key}
        onChange={(e) => onChange({ ...b, key: e.target.value })}
      />
      <input
        className="field w-32"
        aria-label={t("settings.risk.nomeDellaFascia")}
        value={b.name}
        onChange={(e) => onChange({ ...b, name: e.target.value })}
      />
      <input
        className="field w-16"
        aria-label={t("settings.processEditor.from")}
        inputMode="numeric"
        value={b.min}
        onChange={(e) => onChange({ ...b, min: Number(e.target.value) })}
      />
      <span className="text-muted">–</span>
      <input
        className="field w-16"
        aria-label={t("settings.processEditor.to")}
        inputMode="numeric"
        value={b.max}
        onChange={(e) => onChange({ ...b, max: Number(e.target.value) })}
      />
      <Select
        className="field w-44"
        aria-label={t("settings.risk.tone")}
        value={b.tone}
        onChange={(e) => onChange({ ...b, tone: e.target.value as Tone })}
      >
        {Object.entries(TONES).map(([k, v]) => (
          <option key={k} value={k}>
            {v}
          </option>
        ))}
      </Select>
      {onRemove && (
        <button type="button" className="text-[12px] text-muted underline hover:text-danger" onClick={onRemove}>
          {t("settings.common.drop2")}
        </button>
      )}
    </div>
  );
}

function NewMatrix() {
  const t = useT();
  const saved = useSaved();
  const [key, setKey] = useState("");
  const create = useMutation({
    mutationFn: () =>
      riskApi.saveMatrix({
        key,
        name: t("settings.risk.matrix3x3"),
        default: false,
        appetite_score: 4,
        likelihood: [1, 2, 3].map((v) => ({
          value: v,
          name: [t("settings.risk.level.lowF"), t("settings.risk.level.mediumF"), t("settings.risk.level.highF")][
            v - 1
          ],
        })),
        impact: [1, 2, 3].map((v) => ({
          value: v,
          name: [t("settings.risk.level.lowM"), t("settings.risk.level.mediumM"), t("settings.risk.level.highM")][
            v - 1
          ],
        })),
        bands: [
          { key: "low", name: t("settings.risk.level.lowM"), min: 1, max: 2, tone: "ok" },
          { key: "medium", name: t("settings.risk.level.mediumM"), min: 3, max: 4, tone: "neutral" },
          { key: "high", name: t("settings.risk.level.highM"), min: 5, max: 9, tone: "danger" },
        ],
      }),
    onSuccess: () => (setKey(""), saved()),
  });
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex w-56 flex-col gap-1">
        <span className="label">{t("settings.risk.newMatrixKey")}</span>
        <input
          className="field font-mono"
          required
          pattern="[a-z][a-z0-9_]*"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          placeholder={t("settings.risk.exSuppliers")}
        />
      </label>
      <button className="btn" disabled={create.isPending}>
        {t("settings.risk.createMatrix")}
      </button>
      <ErrorNote error={create.error} />
    </form>
  );
}

// ---------------------------------------------------------------------
// Impostazioni e colonne del registro

function SettingsEditor({ c }: { c: Config }) {
  const t = useT();
  const saved = useSaved();
  const [s, setS] = useState<Settings>(c.settings);
  const save = useMutation({ mutationFn: () => riskApi.saveSettings(s), onSuccess: saved });
  const keys = s.register_columns.map((x) => x.key);
  const move = (i: number, d: number) =>
    setS((x) => {
      const cols = [...x.register_columns];
      const j = i + d;
      if (j < 0 || j >= cols.length) return x;
      [cols[i], cols[j]] = [cols[j], cols[i]];
      return { ...x, register_columns: cols };
    });
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.risk.noticesAndLogOf")}>
      <SectionTitle>{t("settings.risk.noticesAndLogOf")}</SectionTitle>
      <div className="flex flex-wrap gap-3">
        {(
          [
            ["contract_notice_days", t("settings.risk.contractNoticeDays")],
            ["review_notice_days", t("settings.risk.reviewNoticeAnd")],
            ["notification_warning_hours", t("settings.risk.regulatoryNotificationNotice")],
          ] as const
        ).map(([k, label]) => (
          <label key={k} className="flex w-60 flex-col gap-1">
            <span className="label">{label}</span>
            <input
              className="field"
              inputMode="numeric"
              disabled={!c.can_edit}
              value={s[k]}
              onChange={(e) => setS({ ...s, [k]: Number(e.target.value) })}
            />
          </label>
        ))}
      </div>
      <div className="grid min-w-0 grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-1">
          <h4 className="label m-0">{t("settings.risk.exportColumnsIn")}</h4>
          <ol className="m-0 flex list-none flex-col p-0">
            {s.register_columns.map((col, i) => (
              <li key={col.key} className="flex items-center gap-2 border-b border-hair py-1 text-[13px]">
                <span className="w-6 font-mono text-[12px] text-muted tabular">{i + 1}</span>
                <input
                  className="field min-w-0 flex-1 py-0.5"
                  aria-label={t("settings.risk.headerOf", { key: col.key })}
                  disabled={!c.can_edit}
                  value={col.label}
                  onChange={(e) =>
                    setS({
                      ...s,
                      register_columns: s.register_columns.map((x, j) =>
                        j === i ? { ...x, label: e.target.value } : x,
                      ),
                    })
                  }
                />
                {c.can_edit && (
                  <span className="flex shrink-0 gap-2 text-[12px]">
                    <button
                      type="button"
                      aria-label={t("settings.risk.up")}
                      className="touch-44 text-muted hover:text-fg"
                      onClick={() => move(i, -1)}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      aria-label={t("settings.risk.giu")}
                      className="touch-44 text-muted hover:text-fg"
                      onClick={() => move(i, 1)}
                    >
                      ↓
                    </button>
                    <button
                      type="button"
                      className="touch-44 text-muted underline hover:text-danger"
                      onClick={() => setS({ ...s, register_columns: s.register_columns.filter((_, j) => j !== i) })}
                    >
                      {t("settings.common.drop2")}
                    </button>
                  </span>
                )}
              </li>
            ))}
          </ol>
        </div>
        {c.can_edit && (
          <div className="flex min-w-0 flex-col gap-1">
            <h4 className="label m-0">{t("settings.risk.availableColumns")}</h4>
            <ul className="m-0 flex list-none flex-col p-0">
              {c.column_catalog
                .filter((x) => !keys.includes(x.key))
                .map((x) => (
                  <li key={x.key} className="flex items-baseline gap-2 border-b border-hair py-1 text-[13px]">
                    <span className="min-w-0 flex-1">
                      {x.label} <span className="text-[12px] text-muted">· {x.group}</span>
                    </span>
                    <button
                      type="button"
                      className="text-[12px] text-accent underline"
                      onClick={() =>
                        setS({ ...s, register_columns: [...s.register_columns, { key: x.key, label: x.label }] })
                      }
                    >
                      {t("settings.risk.add")}
                    </button>
                  </li>
                ))}
            </ul>
          </div>
        )}
      </div>
      {c.can_edit && (
        <button className="btn btn-primary self-start" disabled={save.isPending} onClick={() => save.mutate()}>
          {t("settings.common.saveSettings")}
        </button>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}

// ---------------------------------------------------------------------
// Politica di accettazione

function PolicyEditor({ c }: { c: Config }) {
  const t = useT();
  const saved = useSaved();
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.risk.acceptancePolicy")}>
      <SectionTitle>{t("settings.risk.residualRiskAcceptance")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("whoApproves.approva.nota.rischi")}</p>
      <WhoApproves stage="@risk_acceptance" canCreate={c.can_edit} onSaved={saved} />
    </section>
  );
}

// ---------------------------------------------------------------------
// Schemi di classificazione

function SchemeEditor({ s, canEdit }: { s: Scheme; canEdit: boolean }) {
  const t = useT();
  const saved = useSaved();
  const [d, setD] = useState<Scheme | null>(null);
  const [incident, setIncident] = useState("");
  const incidentFacts = useTypeFacts("incident");
  const x = d ?? s;
  const names = Object.fromEntries(incidentFacts.facts.map((f) => [f.key, f.name]));
  const values = factValueNames(incidentFacts.facts);
  const edit = (fn: (y: Scheme) => void) => {
    const y = structuredClone(x);
    fn(y);
    setD(y);
  };
  const save = useMutation({ mutationFn: () => riskApi.saveScheme(x), onSuccess: () => (setD(null), saved()) });
  const preview = useMutation({ mutationFn: () => riskApi.previewScheme(x, incident) });
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.risk.schemeNamed", { name: s.name })}>
      <SectionTitle
        aside={
          canEdit && !d ? (
            <button className="text-[12px] text-accent underline" onClick={() => setD(structuredClone(s))}>
              {t("settings.common.modifica")}
            </button>
          ) : (
            <span className="text-[12px] text-muted">
              {s.active ? t("settings.risk.attivo") : t("settings.common.inactive")}
            </span>
          )
        }
      >
        {t("settings.risk.classificationTitle", { name: s.name })}
      </SectionTitle>
      {!d ? (
        <div className="flex flex-col gap-2 text-[13px]">
          {s.description && <p className="m-0 max-w-3xl">{s.description}</p>}
          {s.reference && <p className="m-0 text-[12px] text-muted">{s.reference}</p>}
          <table className="w-full border-collapse">
            <tbody>
              {s.criteria.map((c) => (
                <tr key={c.key} className="border-b border-hair align-baseline">
                  <td className="py-1 pr-3 font-medium">
                    {c.name}
                    {c.primary && <span className="text-[12px] text-muted"> {t("settings.risk.principale")}</span>}
                  </td>
                  <td className="py-1 text-[12.5px] text-muted" title={c.condition}>
                    {c.condition ? phrase(c.condition, names, values) : t("configHub.risk.criterionNever")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="m-0">
            <span className="label mr-2">{t("settings.risk.outcomeIf", { name: s.outcome_name })}</span>
            <span className="text-[12.5px]" title={s.when}>
              {s.when
                ? phrase(
                    s.when,
                    {
                      ...Object.fromEntries(
                        s.criteria.map((c) => [
                          `criterion.${c.key}`,
                          tr("configHub.risk.criterionMet", { name: c.name }),
                        ]),
                      ),
                      secondary_criteria: tr("configHub.risk.secondaryCount"),
                      ...names,
                    },
                    values,
                  )
                : t("configHub.risk.outcomeNever")}
            </span>
          </p>
          <Timeline stages={s.stages} />
        </div>
      ) : (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <div className="flex flex-wrap gap-3">
            <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
              <span className="label">{t("settings.common.nome")}</span>
              <input className="field" value={x.name} onChange={(e) => edit((y) => (y.name = e.target.value))} />
            </label>
            <label className="flex w-40 flex-col gap-1">
              <span className="label">{t("settings.risk.positiveOutcome")}</span>
              <input
                className="field"
                value={x.outcome_name}
                onChange={(e) => edit((y) => (y.outcome_name = e.target.value))}
              />
            </label>
            <label className="flex items-center gap-2 pb-2 text-[13px]">
              <input type="checkbox" checked={x.active} onChange={(e) => edit((y) => (y.active = e.target.checked))} />
              {t("settings.risk.attivo")}
            </label>
          </div>
          <label className="flex flex-col gap-1">
            <span className="label">{t("settings.risk.referenceOnlyTheReference")}</span>
            <input
              className="field"
              value={x.reference ?? ""}
              onChange={(e) => edit((y) => (y.reference = e.target.value))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("settings.common.descrizione")}</span>
            <textarea
              className="field min-h-12"
              value={x.description ?? ""}
              onChange={(e) => edit((y) => (y.description = e.target.value))}
            />
          </label>
          <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
            <legend className="label mb-1">{t("settings.risk.criteriaConditionsOnFacts")}</legend>
            {x.criteria.map((c, i) => (
              <CriterionRow
                key={i}
                c={c}
                onChange={(nc) => edit((y) => (y.criteria[i] = nc))}
                onRemove={x.criteria.length > 1 ? () => edit((y) => y.criteria.splice(i, 1)) : undefined}
              />
            ))}
            <button
              type="button"
              className="self-start text-[12px] text-accent underline"
              onClick={() =>
                edit((y) =>
                  y.criteria.push({
                    key: `criterio_${y.criteria.length + 1}`,
                    name: t("settings.risk.newCriterion"),
                    condition: "affected_customers: >=1000",
                  }),
                )
              }
            >
              {t("settings.risk.addACriterion")}
            </button>
          </fieldset>
          <ConditionBuilder
            label={t("settings.risk.outcomeRuleUses")}
            value={x.when}
            onChange={(c) => edit((y) => (y.when = c))}
            facts={outcomeFacts(x.criteria, incidentFacts.facts)}
            empty={t("configHub.risk.outcomeNever")}
          />
          <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
            <legend className="label mb-1">{t("settings.risk.notificationDeadlineSteps")}</legend>
            {x.stages.map((st, i) => (
              <StageRow
                key={i}
                st={st}
                earlier={x.stages.slice(0, i)}
                onChange={(ns) => edit((y) => (y.stages[i] = ns))}
                onRemove={() => edit((y) => y.stages.splice(i, 1))}
              />
            ))}
            <button
              type="button"
              className="self-start text-[12px] text-accent underline"
              onClick={() =>
                edit((y) =>
                  y.stages.push({
                    key: `tappa_${y.stages.length + 1}`,
                    name: t("settings.risk.newMilestone"),
                    due: [{ from: "detected", hours: 24 }],
                  }),
                )
              }
            >
              {t("settings.risk.addAStep")}
            </button>
            <Timeline stages={x.stages} />
          </fieldset>
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex w-48 flex-col gap-1">
              <span className="label">{t("settings.risk.previewOnAnIncident")}</span>
              <input
                className="field font-mono"
                placeholder="INC-1"
                value={incident}
                onChange={(e) => setIncident(e.target.value.toUpperCase())}
              />
            </label>
            <button type="button" className="btn" disabled={preview.isPending} onClick={() => preview.mutate()}>
              {t("settings.common.prova")}
            </button>
            {preview.data?.result && (
              <span
                className={`text-[13px] ${preview.data.result.positive ? "font-semibold text-flag" : "text-muted"}`}
              >
                {preview.data.result.outcome} ·{" "}
                {preview.data.result.criteria
                  .filter((c) => c.met)
                  .map((c) => c.name)
                  .join(", ") || t("settings.risk.noCriterion")}
              </span>
            )}
            {preview.data && !preview.data.result && (
              <span className="text-[13px] text-ok">{t("settings.risk.validSchema")}</span>
            )}
          </div>
          <div className="flex gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("settings.risk.salvaLoSchema")}
            </button>
            <button type="button" className="btn" onClick={() => setD(null)}>
              {t("settings.common.annulla")}
            </button>
          </div>
          <ErrorNote error={save.error ?? preview.error} />
        </form>
      )}
    </section>
  );
}

/** Dati dell'esito: quelli dell'incidente più «criterio.<chiave>» per ogni criterio e il numero dei secondari. */
function outcomeFacts(criteria: Criterion[], base: FactInfo[]): FactInfo[] {
  return [
    ...criteria.map((c): FactInfo => ({
      key: `criterion.${c.key}`,
      name: tr("configHub.risk.criterionMet", { name: c.name }),
      kind: "bool",
      source: "module",
    })),
    { key: "secondary_criteria", name: tr("configHub.risk.secondaryCount"), kind: "number", source: "module" },
    ...base,
  ];
}

function CriterionRow({
  c,
  onChange,
  onRemove,
}: {
  c: Criterion;
  onChange: (c: Criterion) => void;
  onRemove?: () => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-hair pb-1">
      <input
        className="field w-36 font-mono text-[12.5px]"
        aria-label={t("settings.common.chiave")}
        value={c.key}
        onChange={(e) => onChange({ ...c, key: e.target.value })}
      />
      <input
        className="field w-48"
        aria-label={t("settings.common.nome")}
        value={c.name}
        onChange={(e) => onChange({ ...c, name: e.target.value })}
      />
      <div className="min-w-0 basis-full">
        <ConditionBuilder
          label={t("settings.common.condizione")}
          value={c.condition}
          onChange={(v) => onChange({ ...c, condition: v })}
          type="incident"
          noun={t("configHub.risk.nounIncidents")}
          empty={t("configHub.risk.criterionNever")}
        />
      </div>
      <label className="flex items-center gap-1 text-[12.5px]">
        <input type="checkbox" checked={!!c.primary} onChange={(e) => onChange({ ...c, primary: e.target.checked })} />
        {t("settings.risk.main2")}
      </label>
      {onRemove && (
        <button type="button" className="text-[12px] text-muted underline hover:text-danger" onClick={onRemove}>
          {t("settings.common.drop2")}
        </button>
      )}
    </div>
  );
}

function StageRow({
  st,
  earlier,
  onChange,
  onRemove,
}: {
  st: Stage;
  earlier: Stage[];
  onChange: (s: Stage) => void;
  onRemove: () => void;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-2 border-b border-hair pb-2" data-testid="tappa">
      <div className="flex flex-wrap items-center gap-2">
        <input
          className="field w-32 font-mono text-[12.5px]"
          aria-label={t("settings.common.chiave")}
          value={st.key}
          onChange={(e) => onChange({ ...st, key: e.target.value })}
        />
        <input
          className="field min-w-0 flex-[1_1_200px]"
          aria-label={t("settings.common.nome")}
          value={st.name}
          onChange={(e) => onChange({ ...st, name: e.target.value })}
        />
        <button
          type="button"
          className="touch-44 inline-flex items-center text-[12px] text-muted underline hover:text-danger"
          onClick={onRemove}
        >
          {t("settings.common.drop2")}
        </button>
      </div>
      <DueRows st={st} earlier={earlier} onChange={(due) => onChange({ ...st, due })} />
      <DueAdvanced st={st} onChange={(due) => onChange({ ...st, due })} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Export e import

function ImportExport() {
  const t = useT();
  const saved = useSaved();
  const [raw, setRaw] = useState("");
  const exp = useMutation({ mutationFn: riskApi.exportConfig, onSuccess: (p) => setRaw(JSON.stringify(p, null, 2)) });
  const imp = useMutation({ mutationFn: () => riskApi.importConfig(raw), onSuccess: saved });
  return (
    <section aria-label={t("settings.risk.exportEImport")}>
      {/* Il JSON grezzo sta dietro «Opzioni avanzate», chiuso: serve a chi copia la configurazione. */}
      <details className="border border-hair px-3 py-2" data-testid="avanzato-json">
        <summary className="cursor-pointer text-[12.5px] font-semibold">{t("settings.editorCommon.advanced")}</summary>
        <div className="mt-2 flex flex-col gap-2">
          <SectionTitle>{t("settings.risk.exportEImportJson")}</SectionTitle>
          <textarea
            className="field min-h-32 font-mono text-[12px]"
            aria-label={t("settings.risk.jsonConfiguration")}
            value={raw}
            onChange={(e) => setRaw(e.target.value)}
            placeholder={t("settings.risk.formatRegiaRiskV")}
          />
          <div className="flex gap-2">
            <button className="btn" disabled={exp.isPending} onClick={() => exp.mutate()}>
              {t("settings.risk.exportConfiguration")}
            </button>
            <button className="btn btn-primary" disabled={imp.isPending || !raw.trim()} onClick={() => imp.mutate()}>
              {t("settings.common.import")}
            </button>
            {imp.data && (
              <span className="self-center text-[13px] text-ok">
                {t("settings.risk.imported", {
                  matrices: imp.data.matrices.length,
                  schemes: imp.data.schemes.length,
                })}
              </span>
            )}
          </div>
          {imp.error && (
            <p role="alert" className="m-0 text-danger">
              {String((imp.error as Error).message)}
            </p>
          )}
          <ErrorNote error={exp.error} />
        </div>
      </details>
    </section>
  );
}
