// Configurazione → Indicatori: pacchetto di partenza, misure, obiettivi e soglie, e la soglia del semaforo di qualità.
import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  indicatorsApi,
  type Catalog,
  type Indicator,
  type IndicatorInput,
  type MeasureRef,
} from "../../api/indicatorsApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { EmptyState } from "../../components/emptyState";
import { Select } from "../../components/select";
import { WORK_AREAS } from "../../components/workAreas";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { IndicatorStatus, fmtValue } from "./shared";

const dyn = (key: string) => lookup(key) ?? key.split(".").pop() ?? key;
const numOrNull = (s: string): number | null => (s.trim() === "" || Number.isNaN(Number(s)) ? null : Number(s));

export function IndicatoriConfigPage() {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["indicators", "all"], queryFn: indicatorsApi.all });
  const cat = useQuery({ queryKey: ["indicators-catalog"], queryFn: indicatorsApi.catalog });
  const [open, setOpen] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const can = !!list.data?.can_configure;
  const refresh = () => void qc.invalidateQueries({ queryKey: ["indicators"] });
  const starter = useSingleSubmission({
    mutationFn: indicatorsApi.starter,
    onSuccess: (r) => {
      setMsg(
        r.added.length > 0 ? t("indicators.packageAdded", { count: r.added.length }) : t("indicators.packageNothing"),
      );
      refresh();
    },
  });
  return (
    <>
      <PageHeader path={t("indicators.cfg.path")} title={t("indicators.cfg.title")} aiuto={t("indicators.cfg.intro")} />
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7">
        {list.data && !can && <p className="m-0 text-[13px] text-muted">{t("indicators.cfg.viewOnly")}</p>}
        {can && (
          <section className="flex flex-col gap-2 border border-rule p-3" aria-labelledby="cfg-pacchetto">
            <h2 id="cfg-pacchetto" className="m-0 text-[15px] font-bold">
              {t("indicators.cfg.package.title")}
            </h2>
            <p className="m-0 text-[13px] text-muted">{t("indicators.cfg.package.text")}</p>
            <div className="flex flex-wrap items-center gap-3">
              <button
                className="btn"
                data-testid="aggiungi-pacchetto"
                disabled={starter.isPending}
                onClick={() => starter.mutate()}
              >
                {t("indicators.addPackage")}
              </button>
              {msg && (
                <span role="status" className="text-[13px]">
                  {msg}
                </span>
              )}
            </div>
            <ErrorNote error={starter.error} />
          </section>
        )}
        <section className="flex flex-col gap-3">
          <SectionTitle
            aside={
              can && !creating ? (
                <button className="btn btn-primary" data-testid="nuovo-indicatore" onClick={() => setCreating(true)}>
                  {t("indicators.cfg.nuovo")}
                </button>
              ) : undefined
            }
          >
            {t("indicators.title")}
          </SectionTitle>
          {list.isLoading && <Loading />}
          <ErrorNote error={list.error ?? cat.error} />
          {creating && cat.data && (
            <Editor
              cat={cat.data}
              can={can}
              onDone={(k) => {
                setCreating(false);
                setOpen(k);
                refresh();
              }}
              onCancel={() => setCreating(false)}
            />
          )}
          {list.data && list.data.items.length === 0 && !creating && (
            <EmptyState title={t("indicators.vuoto.title")} text={t("indicators.cfg.vuoto")} />
          )}
          <ul className="m-0 flex list-none flex-col p-0" data-testid="elenco-config-indicatori">
            {list.data?.items.map((i) => (
              <li key={i.id} className="border-b border-hair py-2" data-testid="riga-indicatore" data-key={i.key}>
                <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                  <span className="min-w-0 flex-1 font-semibold">{i.name}</span>
                  {!i.enabled && <span className="text-[12px] text-muted">{t("indicators.spento")}</span>}
                  <span className="text-[13px]">{fmtValue(i.current?.value, i.unit, t)}</span>
                  <IndicatorStatus status={i.current?.status ?? "nodata"} />
                  <button
                    className="btn"
                    aria-expanded={open === i.key}
                    onClick={() => setOpen(open === i.key ? null : i.key)}
                  >
                    {open === i.key ? t("indicators.cfg.close") : t("indicators.cfg.open")}
                  </button>
                </div>
                {open === i.key && cat.data && (
                  <Editor
                    ind={i}
                    cat={cat.data}
                    can={can}
                    onDone={() => {
                      refresh();
                    }}
                    onCancel={() => setOpen(null)}
                    onDeleted={() => {
                      setOpen(null);
                      refresh();
                    }}
                  />
                )}
              </li>
            ))}
          </ul>
        </section>
        <Quality can={can} />
      </div>
    </>
  );
}

function Quality({ can }: { can: boolean }) {
  const t = useT();
  const q = useQuery({ queryKey: ["indicators-quality"], queryFn: indicatorsApi.quality });
  const [v, setV] = useState("0");
  const [ok, setOk] = useState(false);
  useEffect(() => {
    if (q.data) setV(String(q.data.quality_blockers_max));
  }, [q.data]);
  const save = useSingleSubmission({
    mutationFn: () => indicatorsApi.saveQuality(Number(v)),
    onSuccess: () => setOk(true),
  });
  return (
    <section className="flex flex-col gap-2 border border-rule p-3" aria-labelledby="cfg-qualita">
      <h2 id="cfg-qualita" className="m-0 text-[15px] font-bold">
        {t("indicators.cfg.qualita.title")}
      </h2>
      <p className="m-0 text-[13px] text-muted">{t("indicators.cfg.qualita.text")}</p>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.qualita.threshold")}
          <input
            className="field w-28"
            type="number"
            min={0}
            max={1000}
            value={v}
            disabled={!can}
            data-testid="soglia-qualita"
            onChange={(e) => (setOk(false), setV(e.target.value))}
          />
        </label>
        {can && (
          <button
            className="btn"
            disabled={save.isPending}
            data-testid="salva-soglia-qualita"
            onClick={() => save.mutate()}
          >
            {t("indicators.cfg.qualita.salva")}
          </button>
        )}
        {ok && (
          <span role="status" className="text-[13px]">
            {t("indicators.cfg.salvato")}
          </span>
        )}
      </div>
      <ErrorNote error={q.error ?? save.error} />
    </section>
  );
}

type Draft = {
  key: string;
  name: string;
  description: string;
  area: string;
  numerator: MeasureRef;
  denominator: MeasureRef | null;
  aggregate: Indicator["aggregate"];
  unit: Indicator["unit"];
  period: Indicator["period"];
  direction: Indicator["direction"];
  target: string;
  warn: string;
  alert: string;
  source: string;
  enabled: boolean;
  breakdown: string;
};

const draftOf = (i?: Indicator): Draft => ({
  key: i?.key ?? "",
  name: i?.name ?? "",
  description: i?.description ?? "",
  area: i?.area ?? "",
  numerator: i?.numerator ?? { measure: "", params: {} },
  denominator: i?.denominator ?? null,
  aggregate: i?.aggregate ?? "count",
  unit: i?.unit ?? "count",
  period: i?.period ?? "now",
  direction: i?.direction ?? "lower_better",
  target: i?.target == null ? "" : String(i.target),
  warn: i?.warn == null ? "" : String(i.warn),
  alert: i?.alert == null ? "" : String(i.alert),
  source: i?.source ?? "",
  enabled: i?.enabled ?? true,
  breakdown: i?.breakdown?.field ?? "",
});

function Editor({
  ind,
  cat,
  can,
  onDone,
  onCancel,
  onDeleted,
}: {
  ind?: Indicator;
  cat: Catalog;
  can: boolean;
  onDone: (key: string) => void;
  onCancel: () => void;
  onDeleted?: () => void;
}) {
  const t = useT();
  const [d, setD] = useState<Draft>(() => draftOf(ind));
  const [saved, setSaved] = useState(false);
  const set = (p: Partial<Draft>) => (setSaved(false), setD((x) => ({ ...x, ...p })));
  const body = (): IndicatorInput => {
    const b: IndicatorInput = {
      name: d.name,
      description: d.description,
      area: d.area,
      numerator: d.numerator,
      aggregate: d.aggregate,
      unit: d.unit,
      period: d.period,
      direction: d.direction,
      source: d.source,
      enabled: d.enabled,
    };
    if (d.aggregate === "ratio" && d.denominator) b.denominator = d.denominator;
    for (const k of ["target", "warn", "alert"] as const) {
      const n = numOrNull(d[k]);
      if (n != null) b[k] = n;
      else if (ind) b[`clear_${k}` as "clear_target"] = true;
    }
    if (d.breakdown) b.breakdown = { field: d.breakdown };
    else if (ind) b.clear_breakdown = true;
    return b;
  };
  const save = useSingleSubmission({
    mutationFn: () =>
      ind ? indicatorsApi.update(ind.key, body()) : indicatorsApi.create({ ...body(), key: d.key, name: d.name }),
    onSuccess: (r) => {
      setSaved(true);
      onDone(r.key);
    },
  });
  const del = useSingleSubmission({ mutationFn: () => indicatorsApi.remove(ind!.key), onSuccess: () => onDeleted?.() });
  const measure = cat.measures.find((m) => m.name === d.numerator.measure);
  const dis = !can;
  const id = (k: string) => `ind-${ind?.key ?? "nuovo"}-${k}`;
  return (
    <form
      className="mt-3 flex flex-col gap-4 border border-rule p-3"
      data-testid="editor-indicatore"
      onSubmit={(e) => {
        e.preventDefault();
        if (can) save.mutate();
      }}
    >
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        {!ind && (
          <label className="flex flex-col gap-1 text-[13px]" htmlFor={id("key")}>
            {t("indicators.cfg.chiave")}
            <input
              id={id("key")}
              className="field"
              value={d.key}
              onChange={(e) => set({ key: e.target.value })}
              required
            />
            <span className="text-[12px] text-muted">{t("indicators.cfg.keyHelp")}</span>
          </label>
        )}
        <label className="flex flex-col gap-1 text-[13px]" htmlFor={id("name")}>
          {t("indicators.cfg.nome")}
          <input
            id={id("name")}
            className="field"
            value={d.name}
            disabled={dis}
            onChange={(e) => set({ name: e.target.value })}
            required
          />
        </label>
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.area")}
          <Select
            className="field"
            value={d.area}
            disabled={dis}
            onChange={(e) => set({ area: e.target.value })}
            data-testid="indicatore-area"
          >
            <option value="">{t("indicators.cfg.areaAll")}</option>
            {WORK_AREAS.map(([area, label]) => (
              <option key={area} value={area}>
                {t(label)}
              </option>
            ))}
          </Select>
          <span className="text-[12px] text-muted">{t("indicators.cfg.areaHelp")}</span>
        </label>
        <label className="flex flex-col gap-1 text-[13px] md:col-span-2" htmlFor={id("desc")}>
          {t("indicators.cfg.descrizione")}
          <textarea
            id={id("desc")}
            className="field"
            rows={2}
            value={d.description}
            disabled={dis}
            onChange={(e) => set({ description: e.target.value })}
          />
        </label>
      </div>
      <MeasureEditor
        label={t("indicators.cfg.misura")}
        value={d.numerator}
        cat={cat}
        disabled={dis}
        onChange={(v) => set({ numerator: v })}
        testid="misura-numeratore"
      />
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.calcolo")}
          <Select
            className="field"
            value={d.aggregate}
            disabled={dis}
            onChange={(e) =>
              set({
                aggregate: e.target.value as Draft["aggregate"],
                denominator: e.target.value === "ratio" ? (d.denominator ?? { measure: "", params: {} }) : null,
              })
            }
          >
            {cat.aggregates.map((a) => (
              <option key={a} value={a}>
                {dyn(`indicators.cfg.calcolo.${a}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.unita")}
          <Select
            className="field"
            value={d.unit}
            disabled={dis}
            onChange={(e) => set({ unit: e.target.value as Draft["unit"] })}
          >
            {cat.units.map((a) => (
              <option key={a} value={a}>
                {dyn(`indicators.cfg.unita.${a}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.periodo")}
          <Select
            className="field"
            value={d.period}
            disabled={dis}
            onChange={(e) => set({ period: e.target.value as Draft["period"] })}
          >
            {cat.periods.map((a) => (
              <option key={a} value={a}>
                {dyn(`indicators.cfg.periodo.${a}`)}
              </option>
            ))}
          </Select>
        </label>
      </div>
      {d.aggregate === "ratio" && d.denominator && (
        <MeasureEditor
          label={t("indicators.cfg.denominator")}
          value={d.denominator}
          cat={cat}
          disabled={dis}
          onChange={(v) => set({ denominator: v })}
          testid="misura-denominatore"
        />
      )}
      {measure?.breakdown && (
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.breakdown")}
          <Select
            className="field"
            value={d.breakdown}
            disabled={dis}
            data-testid="campo-scomposizione"
            onChange={(e) => set({ breakdown: e.target.value })}
          >
            <option value="">{t("indicators.cfg.noField")}</option>
            {cat.fields.map((f) => (
              <option key={f.key} value={f.key}>
                {f.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <div className="grid grid-cols-1 gap-3 md:grid-cols-4">
        <label className="flex flex-col gap-1 text-[13px]">
          {t("indicators.cfg.direzione")}
          <Select
            className="field"
            value={d.direction}
            disabled={dis}
            onChange={(e) => set({ direction: e.target.value as Draft["direction"] })}
          >
            {cat.directions.map((a) => (
              <option key={a} value={a}>
                {dyn(`indicators.cfg.direzione.${a}`)}
              </option>
            ))}
          </Select>
        </label>
        {(["target", "warn", "alert"] as const).map((k) => (
          <label key={k} className="flex flex-col gap-1 text-[13px]">
            {k === "target"
              ? t("indicators.cfg.obiettivo")
              : k === "warn"
                ? t("indicators.cfg.attenzione")
                : t("indicators.cfg.alarm")}
            <input
              className="field"
              type="number"
              step="any"
              value={d[k]}
              disabled={dis}
              data-testid={`soglia-${k}`}
              onChange={(e) => set({ [k]: e.target.value } as Partial<Draft>)}
            />
          </label>
        ))}
      </div>
      <p className="m-0 text-[12px] text-muted">{t("indicators.cfg.thresholdHelp")}</p>
      <label className="flex flex-col gap-1 text-[13px]">
        {t("indicators.cfg.fonte")}
        <input className="field" value={d.source} disabled={dis} onChange={(e) => set({ source: e.target.value })} />
        <span className="text-[12px] text-muted">{t("indicators.cfg.sourceHelp")}</span>
      </label>
      <label className="flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          checked={d.enabled}
          disabled={dis}
          onChange={(e) => set({ enabled: e.target.checked })}
        />
        {t("indicators.cfg.on")}
      </label>
      <ErrorNote error={save.error ?? del.error} />
      <div className="flex flex-wrap items-center gap-2">
        {can && (
          <button type="submit" className="btn btn-primary" data-testid="salva-indicatore" disabled={save.isPending}>
            {ind ? t("indicators.cfg.salva") : t("indicators.cfg.crea")}
          </button>
        )}
        {!ind && (
          <button type="button" className="btn" onClick={onCancel}>
            {t("indicators.cfg.annulla")}
          </button>
        )}
        {ind && can && (
          <button
            type="button"
            className="btn"
            disabled={del.isPending}
            onClick={() => {
              if (window.confirm(t("indicators.cfg.confirmDelete", { name: ind.name }))) del.mutate();
            }}
          >
            {t("indicators.cfg.elimina")}
          </button>
        )}
        {saved && (
          <span role="status" className="text-[13px]">
            {t("indicators.cfg.salvato")}
          </span>
        )}
      </div>
    </form>
  );
}

/** Una misura del catalogo con i suoi parametri; ogni parametro ha il suo controllo secondo il tipo. */
function MeasureEditor({
  label,
  value,
  cat,
  disabled,
  onChange,
  testid,
}: {
  label: string;
  value: MeasureRef;
  cat: Catalog;
  disabled: boolean;
  onChange: (v: MeasureRef) => void;
  testid: string;
}) {
  const t = useT();
  const m = cat.measures.find((x) => x.name === value.measure);
  const setParam = (k: string, v: unknown) => onChange({ ...value, params: { ...value.params, [k]: v } });
  return (
    <fieldset className="m-0 flex flex-col gap-3 border-0 p-0" data-testid={testid}>
      <label className="flex flex-col gap-1 text-[13px]">
        {label}
        <Select
          className="field"
          value={value.measure}
          disabled={disabled}
          onChange={(e) => onChange({ measure: e.target.value, params: {} })}
        >
          <option value="">{t("indicators.cfg.measureChoose")}</option>
          {cat.measures.map((x) => (
            <option key={x.name} value={x.name}>
              {lookup(`indicators.cfg.misura.${x.name}`) ?? x.name}
            </option>
          ))}
          {value.measure && !m && (
            <option value={value.measure}>{lookup(`indicators.cfg.misura.${value.measure}`) ?? value.measure}</option>
          )}
        </Select>
      </label>
      {m && m.params.length > 0 && (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {m.params.map((p) => {
            const lab = lookup(`indicators.cfg.param.${p.key}`) ?? p.key;
            const cur = value.params[p.key];
            switch (p.kind) {
              case "bool":
                return (
                  <label key={p.key} className="flex items-center gap-2 text-[13px]">
                    <input
                      type="checkbox"
                      checked={cur === true}
                      disabled={disabled}
                      onChange={(e) => setParam(p.key, e.target.checked)}
                    />
                    {lab}
                  </label>
                );
              case "number":
                return (
                  <label key={p.key} className="flex flex-col gap-1 text-[13px]">
                    {lab}
                    <input
                      className="field"
                      type="number"
                      value={cur == null ? "" : String(cur)}
                      placeholder={p.default == null ? "" : String(p.default)}
                      disabled={disabled}
                      onChange={(e) => setParam(p.key, numOrNull(e.target.value) ?? undefined)}
                    />
                  </label>
                );
              case "enum":
                return (
                  <label key={p.key} className="flex flex-col gap-1 text-[13px]">
                    {lab}
                    <Select
                      className="field"
                      value={String(cur ?? p.default ?? "")}
                      disabled={disabled}
                      onChange={(e) => setParam(p.key, e.target.value)}
                    >
                      {p.options?.map((o) => (
                        <option key={o} value={o}>
                          {dyn(`indicators.cfg.opt.${o}`)}
                        </option>
                      ))}
                    </Select>
                  </label>
                );
              case "enum_list": {
                const sel = Array.isArray(cur) ? (cur as string[]) : [];
                return (
                  <fieldset key={p.key} className="m-0 flex flex-col gap-1 border-0 p-0 text-[13px]">
                    <legend className="mb-1 p-0">{lab}</legend>
                    <div className="flex flex-wrap gap-x-4 gap-y-1">
                      {p.options?.map((o) => (
                        <label key={o} className="flex items-center gap-1.5">
                          <input
                            type="checkbox"
                            checked={sel.includes(o)}
                            disabled={disabled}
                            onChange={(e) =>
                              setParam(p.key, e.target.checked ? [...sel, o] : sel.filter((x) => x !== o))
                            }
                          />
                          {dyn(`indicators.cfg.opt.${o}`)}
                        </label>
                      ))}
                    </div>
                  </fieldset>
                );
              }
              case "review_type":
                return (
                  <label key={p.key} className="flex flex-col gap-1 text-[13px]">
                    {lab}
                    <Select
                      className="field"
                      value={String(cur ?? "")}
                      disabled={disabled}
                      data-testid="tipo-valutazione"
                      onChange={(e) => setParam(p.key, e.target.value)}
                    >
                      <option value="">—</option>
                      {cat.review_types.map((r) => (
                        <option key={r.key} value={r.key}>
                          {r.name}
                        </option>
                      ))}
                    </Select>
                  </label>
                );
              case "query":
                return (
                  <label key={p.key} className="flex flex-col gap-1 text-[13px] md:col-span-2">
                    {lab}
                    <input
                      className="field font-mono"
                      value={String(cur ?? "")}
                      disabled={disabled}
                      onChange={(e) => setParam(p.key, e.target.value)}
                    />
                    <span className="text-[12px] text-muted">{t("indicators.cfg.param.query.aiuto")}</span>
                  </label>
                );
              default:
                return (
                  <label key={p.key} className="flex flex-col gap-1 text-[13px]">
                    {lab}
                    <input
                      className="field"
                      value={String(cur ?? "")}
                      disabled={disabled}
                      onChange={(e) => setParam(p.key, e.target.value)}
                    />
                  </label>
                );
            }
          })}
        </div>
      )}
    </fieldset>
  );
}
