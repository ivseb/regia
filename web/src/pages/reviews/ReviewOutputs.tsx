import { useQuery } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { reviewsApi } from "../../api/reviewsApi";
import { fieldsApi, type FieldView } from "../../api/fieldsApi";
import type { ReviewOutcome, ReviewOutputField, ReviewScope } from "../../api";
import { useT } from "../../i18n/react";

// «Cosa scrive sull'elemento» (internal/modules/reviews/exits.go): quando la valutazione si conclude,
// scrive da sola un campo della richiesta, del progetto o del work package. Ogni voce dice quale
// campo, da dove prende il valore (l'esito, il punteggio, una risposta) e come si traduce.

/** I tipi d'elemento su cui un ambito può scrivere (come outputTypes nel server). */
const TYPES: Record<ReviewScope, string[]> = {
  request: ["business_request"],
  impact: ["business_request", "impact"],
  project: ["project"],
  work_package: ["project", "work_package"],
};
const WRITABLE = ["enum", "string", "text", "integer", "decimal"];

type Opt = { key: string; label: string };

/** Voci complete: i campi senza nome si scartano e le traduzioni vuote si tolgono. */
export function cleanOutputs(rows: ReviewOutputField[]): ReviewOutputField[] {
  return rows
    .filter((r) => r.field)
    .map((r) => {
      const map = Object.fromEntries(Object.entries(r.map ?? {}).filter(([k, v]) => k.trim() && v));
      return Object.keys(map).length ? { source: r.source, field: r.field, map } : { source: r.source, field: r.field };
    });
}

export function ReviewOutputs({
  scope,
  templateKey,
  outcomes,
  rows,
  onChange,
}: {
  scope: ReviewScope;
  templateKey: string;
  outcomes: ReviewOutcome[];
  rows: ReviewOutputField[];
  onChange: (rows: ReviewOutputField[]) => void;
}) {
  const t = useT();
  const types = TYPES[scope] ?? TYPES.request;
  const fieldsQ = useQuery({
    queryKey: ["review-output-fields", scope],
    queryFn: async () => (await Promise.all(types.map((k) => fieldsApi.typeFields(k).then((r) => r.items)))).flat(),
  });
  const tplQ = useQuery({
    queryKey: ["review-config-template", templateKey],
    queryFn: () => reviewsApi.template(templateKey),
    enabled: !!templateKey,
  });
  const fields = new Map<string, FieldView>();
  for (const f of fieldsQ.data ?? []) if (WRITABLE.includes(f.data_type) && !fields.has(f.key)) fields.set(f.key, f);
  const questions: Opt[] =
    (tplQ.data?.current?.definition ?? tplQ.data?.draft?.definition)?.sections.flatMap((s) =>
      s.questions.map((q) => ({ key: q.key, label: q.label })),
    ) ?? [];
  const set = (i: number, p: Partial<ReviewOutputField>) =>
    onChange(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const free = [...fields.keys()].filter((k) => !rows.some((r) => r.field === k));
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0 sm:col-span-2" data-testid="uscite">
      <legend className="label mb-1 p-0">{t("settings.reviewOutputs.titolo")}</legend>
      <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.aiuto")}</p>
      {rows.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.nulla")}</p>}
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {rows.map((r, i) => (
          <li key={i} className="flex min-w-0 flex-col gap-2 border-l-2 border-hair pl-3" data-testid="uscita">
            <OutputRow
              row={r}
              field={fields.get(r.field)}
              fields={[...fields.values()].filter((f) => f.key === r.field || free.includes(f.key))}
              outcomes={outcomes}
              questions={questions}
              onChange={(p) => set(i, p)}
              onRemove={() => onChange(rows.filter((_, j) => j !== i))}
              index={i}
            />
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="min-h-11 self-start text-[12.5px] font-semibold text-accent hover:underline md:min-h-0"
        disabled={free.length === 0}
        onClick={() => onChange([...rows, { source: "outcome", field: free[0] ?? "" }])}
      >
        {t("settings.reviewOutputs.add")}
      </button>
      {fieldsQ.isSuccess && fields.size === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.noField")}</p>
      )}
    </fieldset>
  );
}

function OutputRow({
  row,
  field,
  fields,
  outcomes,
  questions,
  onChange,
  onRemove,
  index,
}: {
  row: ReviewOutputField;
  field?: FieldView;
  fields: FieldView[];
  outcomes: ReviewOutcome[];
  questions: Opt[];
  onChange: (p: Partial<ReviewOutputField>) => void;
  onRemove: () => void;
  index: number;
}) {
  const t = useT();
  const n = index + 1;
  const options = (field?.options ?? []).filter((o) => !o.archived).map((o) => o.name);
  const choice = options.length > 0;
  const numeric = field?.data_type === "integer" || field?.data_type === "decimal";
  const source = row.source;
  const isAnswer = source.startsWith("answer:");
  const map = row.map ?? {};
  const setMap = (m: Record<string, string>) => onChange({ map: m });
  const pick = (value: string, onPick: (v: string) => void, label: string) => (
    <Select
      className="field w-auto min-w-40 max-w-full"
      aria-label={label}
      value={value}
      onChange={(e) => onPick(e.target.value)}
    >
      <option value="">{t("settings.reviewOutputs.doNotWrite")}</option>
      {options.map((o) => (
        <option key={o} value={o}>
          {o}
        </option>
      ))}
    </Select>
  );
  // Fasce del punteggio: «da N in su → opzione», in ordine crescente.
  const bands = Object.entries(map).sort((a, b) => Number(a[0]) - Number(b[0]));
  const unit = source === "percent" ? t("settings.reviewOutputs.unitPercent") : t("settings.reviewOutputs.unitPoints");
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        <span>{t("settings.reviewOutputs.whenItEnds")}</span>
        <Select
          className="field w-auto min-w-40 max-w-full"
          aria-label={t("settings.reviewOutputs.campo", { n })}
          value={row.field}
          onChange={(e) => onChange({ field: e.target.value, map: {} })}
        >
          {!field && <option value={row.field}>{row.field}</option>}
          {fields.map((f) => (
            <option key={f.key} value={f.key}>
              {f.name}
            </option>
          ))}
        </Select>
        <span>{t("settings.reviewOutputs.valore")}</span>
        <Select
          className="field w-auto min-w-40 max-w-full"
          aria-label={t("settings.reviewOutputs.origine", { n })}
          value={source}
          onChange={(e) => onChange({ source: e.target.value, map: {} })}
        >
          <option value="outcome">{t("settings.reviewOutputs.src.outcome")}</option>
          <option value="percent">{t("settings.reviewOutputs.src.percent")}</option>
          <option value="score">{t("settings.reviewOutputs.src.score")}</option>
          {questions.map((q) => (
            <option key={q.key} value={`answer:${q.key}`}>
              {t("settings.reviewOutputs.src.answer", { q: q.label })}
            </option>
          ))}
          {isAnswer && !questions.some((q) => `answer:${q.key}` === source) && <option value={source}>{source}</option>}
        </Select>
        <button
          type="button"
          className="min-h-11 text-[12px] text-muted underline hover:text-danger md:min-h-0"
          onClick={onRemove}
        >
          {t("settings.common.drop")}
        </button>
      </div>
      {source === "outcome" && !choice && (
        <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.writesNameOutcome")}</p>
      )}
      {source === "outcome" && choice && (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {outcomes
            .filter((o) => o.key && o.label.trim())
            .map((o) => (
              <li key={o.key} className="flex flex-wrap items-center gap-2 text-[13px]">
                <span>{t("settings.reviewOutputs.ifOutcome", { outcome: o.label })}</span>
                {pick(
                  map[o.key] ?? "",
                  (v) => setMap({ ...map, [o.key]: v }),
                  t("settings.reviewOutputs.outcomeOption", { outcome: o.label }),
                )}
              </li>
            ))}
        </ul>
      )}
      {(source === "percent" || source === "score") && numeric && (
        <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.scriveNumero")}</p>
      )}
      {(source === "percent" || source === "score") && choice && (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {bands.map(([from, to]) => (
            <li key={from} className="flex flex-wrap items-center gap-2 text-[13px]">
              <span>{t("settings.reviewOutputs.daNumero")}</span>
              <input
                className="field w-20"
                inputMode="decimal"
                aria-label={t("settings.reviewOutputs.bandMinimum", { unit })}
                defaultValue={from}
                onBlur={(e) => {
                  const v = e.target.value.trim().replace(",", ".");
                  if (v === from || v === "" || Number.isNaN(Number(v))) return void (e.target.value = from);
                  const { [from]: _gone, ...rest } = map;
                  setMap({ ...rest, [v]: to });
                }}
              />
              <span>{t("settings.reviewOutputs.inSu", { unit })}</span>
              {pick(to, (v) => setMap({ ...map, [from]: v }), t("settings.reviewOutputs.bandOption", { from }))}
              <button
                type="button"
                className="min-h-11 text-[12px] text-muted underline hover:text-danger md:min-h-0"
                onClick={() => setMap(Object.fromEntries(bands.filter(([k]) => k !== from)))}
              >
                {t("settings.common.drop")}
              </button>
            </li>
          ))}
          <li>
            <button
              type="button"
              className="min-h-11 text-[12.5px] font-semibold text-accent hover:underline md:min-h-0"
              onClick={() => {
                const next = bands.length ? Math.min(100, Math.max(...bands.map(([k]) => Number(k))) + 10) : 0;
                setMap({ ...map, [String(next)]: options[0] ?? "" });
              }}
            >
              {t("settings.reviewOutputs.addBand")}
            </button>
          </li>
        </ul>
      )}
      {isAnswer && !choice && (
        <p className="m-0 text-[12.5px] text-muted">{t("settings.reviewOutputs.writesAnswer")}</p>
      )}
      {isAnswer && choice && (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {Object.entries(map).map(([from, to]) => (
            <li key={from} className="flex flex-wrap items-center gap-2 text-[13px]">
              <span>{t("settings.reviewOutputs.ifAnswer")}</span>
              <input
                className="field w-32"
                aria-label={t("settings.reviewOutputs.answerN", { n })}
                defaultValue={from}
                onBlur={(e) => {
                  const v = e.target.value.trim();
                  if (v === from || v === "") return void (e.target.value = from);
                  const { [from]: _gone, ...rest } = map;
                  setMap({ ...rest, [v]: to });
                }}
              />
              {pick(to, (v) => setMap({ ...map, [from]: v }), t("settings.reviewOutputs.answerOption", { from }))}
              <button
                type="button"
                className="min-h-11 text-[12px] text-muted underline hover:text-danger md:min-h-0"
                onClick={() => setMap(Object.fromEntries(Object.entries(map).filter(([k]) => k !== from)))}
              >
                {t("settings.common.drop")}
              </button>
            </li>
          ))}
          <li>
            <button
              type="button"
              className="min-h-11 text-[12.5px] font-semibold text-accent hover:underline md:min-h-0"
              onClick={() => setMap({ ...map, [`risposta${Object.keys(map).length + 1}`]: options[0] ?? "" })}
            >
              {t("settings.reviewOutputs.addAnswer")}
            </button>
          </li>
        </ul>
      )}
    </>
  );
}
