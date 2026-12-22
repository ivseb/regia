import { Select } from "../../components/select";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type FactInfo } from "../../api";
import { ErrorNote } from "../../components/ui";
import {
  OPS,
  conditionError,
  defaultOp,
  factValueNames,
  humanFact,
  refOf,
  refText,
  valueName,
  type CondRow,
  type Op,
} from "./model";
import { Explain } from "./Explain";
import { completeRows, fromGroups, phrase, toGroups, type CondGroups } from "../../configHub/groups";
import { homeApi, useTypeFacts, type CondCount } from "../../api/configHubApi";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { tr } from "../../i18n/core";
import { useDebounced } from "../../lib/useDebounced";

// Costruttore unico di condizioni: righe «dato, operatore,
// valore» (E) raccolte in gruppi alternativi (O), la condizione in parole («Solo se…») e,
// se si sa su che cosa contare, quanti elementi la soddisfano oggi. La sintassi testuale resta
// in «avanzato». Genera il testo del linguaggio di condizioni.

const SOURCES: { key: FactInfo["source"]; label: string }[] = [
  {
    key: "question",
    get label() {
      return tr("settings.conditionBuilder.source.question");
    },
  },
  {
    key: "base",
    get label() {
      return tr("settings.conditionBuilder.source.base");
    },
  },
  {
    key: "module",
    get label() {
      return tr("settings.conditionBuilder.source.module");
    },
  },
  {
    key: "field",
    get label() {
      return tr("settings.conditionBuilder.source.field");
    },
  },
  {
    key: "role",
    get label() {
      return tr("settings.conditionBuilder.source.role");
    },
  },
  {
    key: "element",
    get label() {
      return tr("settings.conditionBuilder.source.element");
    },
  },
];

const opsFor = (kind: string | undefined): Op[] => {
  switch (kind) {
    case "number":
    case "date":
      return ["gt", "ge", "lt", "le", "is", "isnot", "present", "absent"];
    case "bool":
      return ["yes", "no", "present", "absent"];
    case "presence":
      return ["present", "absent", "is", "isnot"];
  }
  return ["is", "isnot", "present", "absent"];
};

type Props = {
  value: string;
  onChange: (v: string) => void;
  /** Dati scelti dal chiamante; senza, si chiedono al server per `type`. */
  facts?: FactInfo[];
  /** Tipo di elemento su cui la condizione vale: dà i dati (se manca `facts`) e il conteggio. */
  type?: string;
  /** Conteggio proprio (perimetri GRC, applicazioni…); vince su quello per `type`. */
  count?: (condition: string) => Promise<CondCount>;
  /** Testo quando la condizione è vuota (es. "sempre"). */
  empty?: string;
  /** Frase intera al posto di «Nessuna condizione: …», quando il dato ha già una sua condizione altrove. */
  emptyNote?: string;
  /** Elemento proposto per la prova (dai metadati). */
  sample?: string;
  /** Valori suggeriti aggiuntivi per fatto (es. le fasi della bozza per "stato"). */
  extraValues?: Record<string, string[]>;
  label?: string;
  /** Come si chiamano gli elementi contati («applicazioni», «richieste»); senza, «elementi». */
  noun?: string;
};

/**
 * I valori scritti a mano che il dato non può avere: la riga non sarà mai vera e chi configura non se ne
 * accorge, perché si salva e si pubblica lo stesso. Solo per i dati con un elenco di valori noto.
 */
export function unknownValues(
  groups: CondGroups,
  facts: FactInfo[],
  extra?: Record<string, string[]>,
): { fact: string; value: string; known: string[] }[] {
  const out: { fact: string; value: string; known: string[] }[] = [];
  for (const g of groups)
    for (const r of g) {
      if (r.op !== "is" && r.op !== "isnot") continue;
      const info = facts.find((f) => f.key === r.fact);
      if (info?.openValues) continue;
      const known = [...(info?.values ?? []), ...(extra?.[r.fact] ?? [])];
      if (known.length === 0) continue;
      const low = new Set(known.map((k) => k.toLowerCase()));
      for (const v of r.values)
        if (v.trim() && !low.has(v.trim().toLowerCase())) out.push({ fact: r.fact, value: v.trim(), known });
    }
  return out;
}

export function ConditionBuilder({
  value,
  onChange,
  facts: factsProp,
  type,
  count,
  empty = tr("settings.conditionBuilder.alwaysTrue"),
  emptyNote,
  sample,
  extraValues,
  label = tr("settings.common.condizione"),
  noun,
}: Props) {
  const t = useT();
  const loaded = useTypeFacts(factsProp ? undefined : type);
  const facts = factsProp ?? loaded.facts;
  const sampleKey = sample ?? loaded.sample;
  const parsed = useMemo(() => toGroups(value), [value]);
  const [groups, setGroups] = useState<CondGroups>(() => parsed ?? [[]]);
  const [text, setText] = useState(parsed === null);
  // Modalità avanzata: chiavi accanto ai nomi, anche i dati fuori contesto e il testo generato.
  const [advanced, setAdvanced] = useState(false);
  const hidden = facts.filter((f) => f.advanced).length;
  const emitted = useRef(value);
  const id = useId();

  // Valore cambiato da fuori (annulla, JSON, altra selezione): si riallinea.
  useEffect(() => {
    if (value === emitted.current) return;
    emitted.current = value;
    const g = toGroups(value);
    if (g) setGroups(g);
    else setText(true);
  }, [value]);

  const emit = (g: CondGroups) => {
    setGroups(g);
    const s = fromGroups(g);
    emitted.current = s;
    onChange(s);
  };
  const setRow = (gi: number, i: number, r: Partial<CondRow>) =>
    emit(groups.map((g, a) => (a === gi ? g.map((x, b) => (b === i ? { ...x, ...r } : x)) : g)));
  const factOf = (key: string) => facts.find((f) => f.key === key);
  const error = text ? conditionError(value) : null;
  const names = useMemo(() => Object.fromEntries(facts.map((f) => [f.key, f.name || humanFact(f.key)])), [facts]);
  const valueNames = useMemo(() => factValueNames(facts), [facts]);
  const newRow = (): CondRow => {
    const f = facts.find((x) => !x.advanced) ?? facts[0];
    return { fact: f?.key ?? "", op: defaultOp(f?.kind), values: [] };
  };
  const many = groups.length > 1;

  return (
    <div className="flex flex-col gap-2" role="group" aria-labelledby={`${id}-l`}>
      <div className="flex items-baseline justify-between gap-2">
        <span id={`${id}-l`} className="label">
          {label}
        </span>
        <button
          type="button"
          className="text-[12px] text-accent hover:underline disabled:text-muted disabled:no-underline"
          disabled={text && toGroups(value) === null}
          title={text && toGroups(value) === null ? t("settings.conditionBuilder.conditionTooLong") : undefined}
          onClick={() => {
            if (text) {
              const g = toGroups(value);
              if (g) setGroups(g);
            }
            setText(!text);
          }}
        >
          {text ? t("settings.conditionBuilder.useBuilder") : t("settings.conditionBuilder.writeAsText")}
        </button>
      </div>

      {text ? (
        <textarea
          aria-label={t("settings.conditionBuilder.asText", { label })}
          className="field min-h-[60px] font-mono text-[12.5px]"
          spellCheck={false}
          value={value}
          placeholder={t("settings.conditionBuilder.exEstimateMaxDriver")}
          onChange={(e) => {
            emitted.current = e.target.value;
            onChange(e.target.value);
          }}
        />
      ) : (
        <>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {groups.map((g, gi) => (
              <li key={gi} className="flex flex-col gap-1.5">
                {gi > 0 && <span className="label text-muted">{t("configHub.cond.or")}</span>}
                <div
                  className={many ? "flex flex-col border border-hair px-2.5" : "flex flex-col"}
                  role={many ? "group" : undefined}
                  aria-label={many ? t("configHub.cond.groupN", { n: gi + 1 }) : undefined}
                >
                  {g.length > 0 && (
                    <ul className="m-0 flex list-none flex-col gap-0 p-0">
                      {g.map((r, i) => (
                        <li
                          key={i}
                          className={`flex flex-col gap-1.5 border-b border-hair py-2 ${!many && i === 0 ? "border-t" : ""} last:border-b-0 ${many ? "" : "last:border-b"}`}
                        >
                          {i > 0 && <span className="label text-muted">{t("settings.conditionBuilder.and")}</span>}
                          <Row
                            row={r}
                            fact={factOf(r.fact)}
                            facts={facts}
                            advanced={advanced}
                            extra={extraValues?.[r.fact]}
                            onChange={(x) => setRow(gi, i, x)}
                            onRemove={() => {
                              const next = groups
                                .map((gg, a) => (a === gi ? gg.filter((_, b) => b !== i) : gg))
                                .filter((gg, a) => gg.length > 0 || groups.length === 1 || a !== gi);
                              emit(next.length ? next : [[]]);
                            }}
                          />
                        </li>
                      ))}
                    </ul>
                  )}
                  <div className="flex flex-wrap items-baseline justify-between gap-2 py-1.5">
                    <button
                      type="button"
                      className="text-[12.5px] font-semibold text-accent hover:underline"
                      onClick={() => emit(groups.map((gg, a) => (a === gi ? [...gg, newRow()] : gg)))}
                    >
                      {t("settings.conditionBuilder.addARow")}
                    </button>
                    {many && (
                      <button
                        type="button"
                        className="text-[12px] text-muted underline hover:text-danger"
                        onClick={() => emit(groups.filter((_, a) => a !== gi))}
                      >
                        {t("configHub.cond.removeGroup")}
                      </button>
                    )}
                  </div>
                </div>
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <label className="inline-flex items-center gap-1.5 text-[12px] text-muted">
              <input type="checkbox" checked={advanced} onChange={(e) => setAdvanced(e.target.checked)} />
              {hidden > 0
                ? t("settings.conditionBuilder.advancedHidden", { count: hidden })
                : t("settings.conditionBuilder.advanced")}
            </label>
            {completeRows(groups) > 0 && groups.every((g) => g.length > 0) && (
              <button
                type="button"
                className="text-[12.5px] font-semibold text-accent hover:underline"
                onClick={() => emit([...groups, [newRow()]])}
              >
                {t("configHub.cond.addGroup")}
              </button>
            )}
          </div>
        </>
      )}

      {!text &&
        unknownValues(groups, facts, extraValues).map((u) => (
          <p key={u.fact + u.value} className="m-0 text-[12.5px] text-danger" role="alert" data-testid="cond-mai-vera">
            {t("settings.conditionBuilder.unknownValue", {
              value: u.value,
              name: names[u.fact] ?? u.fact,
              values: u.known.map((k) => valueName(valueNames, u.fact, k)).join(", "),
            })}
          </p>
        ))}
      {value.trim() ? (
        !error && (
          <p className="m-0 text-[13px]" data-testid="cond-frase">
            {t("configHub.cond.onlyIf", { condition: phrase(value, names, valueNames) })}
          </p>
        )
      ) : (
        <p className="m-0 text-[12px] text-muted">
          {emptyNote ?? t("settings.conditionBuilder.noCondition", { empty })}
        </p>
      )}
      {(advanced || text) && value.trim() && (
        <p className="m-0 text-[12px] text-muted">
          <Trans
            k="settings.conditionBuilder.textOf"
            slots={{ value: <code className="font-mono text-fg">{value}</code> }}
          />
        </p>
      )}
      {error && <p className="m-0 text-[12.5px] text-danger">{t("settings.conditionBuilder.invalid", { error })}</p>}
      {!error && <Count condition={value} type={type} count={count} noun={noun} />}
      {value.trim() && !error && <Tester condition={value} sample={sampleKey} />}
    </div>
  );
}

/** «Oggi lo soddisfano 5 elementi su 40: DEM-1 …», sempre visibile e aggiornato mentre si scrive. */
function Count({
  condition,
  type,
  count,
  noun,
}: {
  condition: string;
  type?: string;
  count?: (c: string) => Promise<CondCount>;
  noun?: string;
}) {
  const t = useT();
  const wanted = useDebounced(condition.trim());
  const active = !!count || type !== undefined;
  const r = useQuery({
    queryKey: ["cond-count", type ?? "", wanted, !!count],
    queryFn: () => (count ? count(wanted) : homeApi.count(wanted, type ?? "")),
    enabled: active && conditionError(wanted) === null,
    staleTime: 30_000,
    placeholderData: (prev) => prev,
  });
  if (!active) return null;
  if (r.isError || !r.data)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="cond-conteggio">
        {r.isError ? t("configHub.cond.countFailed") : t("configHub.cond.counting")}
      </p>
    );
  const d = r.data;
  if (!d.ok) return null;
  const word = noun ?? t("configHub.cond.items");
  return (
    <p className="m-0 text-[12.5px]" data-testid="cond-conteggio" aria-live="polite">
      <span className="font-semibold">
        {t("configHub.cond.today", { matched: d.matched, total: d.total, noun: word })}
      </span>
      {d.truncated && <span className="text-muted"> {t("configHub.cond.truncated")}</span>}
      {d.items.length > 0 && d.matched > 0 && (
        <span className="text-muted">
          {" "}
          {t("configHub.cond.examples", {
            list: d.items.map((i) => (i.key ? `${i.key} ${i.title}` : i.title)).join(" · "),
          })}
        </span>
      )}
    </p>
  );
}

function Row({
  row,
  fact,
  facts,
  advanced,
  extra,
  onChange,
  onRemove,
}: {
  row: CondRow;
  fact: FactInfo | undefined;
  facts: FactInfo[];
  advanced: boolean;
  extra?: string[];
  onChange: (r: Partial<CondRow>) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const ops = opsFor(fact?.kind);
  if (!ops.includes(row.op)) ops.push(row.op);
  const need = OPS.find((o) => o.op === row.op)?.values ?? 0;
  const suggestions = [...new Set([...(fact?.values ?? []), ...(extra ?? [])])];
  // Un confronto può essere con un altro dato dello stesso genere (stima massima ≤ budget approvato).
  const compare = row.op === "gt" || row.op === "ge" || row.op === "lt" || row.op === "le";
  const other = compare ? refOf(row.values[0] ?? "") : null;
  const candidates = facts.filter((f) => f.key !== row.fact && f.kind === fact?.kind && (advanced || !f.advanced));
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex gap-1.5">
        <Select
          aria-label={t("settings.conditionBuilder.value")}
          className="field min-w-0 flex-1 py-1.5"
          value={row.fact}
          onChange={(e) => {
            const f = facts.find((x) => x.key === e.target.value);
            onChange({ fact: e.target.value, op: defaultOp(f?.kind), values: [] });
          }}
        >
          {!fact && <option value={row.fact}>{row.fact || t("settings.conditionBuilder.chooseAField")}</option>}
          {SOURCES.map((s) => {
            const fs = facts.filter((f) => f.source === s.key && (advanced || !f.advanced || f.key === row.fact));
            return fs.length ? (
              <optgroup key={s.key} label={s.label}>
                {fs.map((f) => (
                  <option key={f.key} value={f.key}>
                    {advanced && f.name !== f.key ? `${f.name} · ${f.key}` : f.name}
                  </option>
                ))}
              </optgroup>
            ) : null;
          })}
        </Select>
        <button
          type="button"
          className="btn px-2.5 py-1"
          aria-label={t("settings.conditionBuilder.dropRow")}
          title={t("settings.conditionBuilder.dropRow")}
          onClick={onRemove}
        >
          ×
        </button>
      </div>
      <div className="flex flex-wrap items-start gap-1.5">
        <Select
          aria-label={t("settings.conditionBuilder.operatore")}
          className="field w-auto py-1.5"
          value={row.op}
          onChange={(e) => onChange({ op: e.target.value as Op, values: [] })}
        >
          {ops.map((o) => (
            <option key={o} value={o}>
              {OPS.find((x) => x.op === o)?.label}
            </option>
          ))}
        </Select>
        {need === 1 && compare && (
          <Select
            aria-label={t("rules.cond.compare")}
            className="field w-auto py-1.5"
            value={other !== null ? "fact" : "value"}
            onChange={(e) => onChange({ values: e.target.value === "fact" ? [refText(candidates[0]?.key ?? "")] : [] })}
          >
            <option value="value">{t("rules.cond.aValue")}</option>
            <option value="fact" disabled={candidates.length === 0 && other === null}>
              {t("rules.cond.anotherField")}
            </option>
          </Select>
        )}
        {need === 1 && other !== null && (
          <Select
            aria-label={t("rules.cond.otherData")}
            className="field min-w-0 flex-1 py-1.5"
            value={other}
            onChange={(e) => onChange({ values: [refText(e.target.value)] })}
          >
            {!candidates.some((f) => f.key === other) && (
              <option value={other}>{facts.find((f) => f.key === other)?.name ?? humanFact(other)}</option>
            )}
            {candidates.map((f) => (
              <option key={f.key} value={f.key}>
                {advanced && f.name !== f.key ? `${f.name} · ${f.key}` : f.name}
              </option>
            ))}
          </Select>
        )}
        {need === 1 && other === null && (
          <input
            aria-label={t("settings.conditionBuilder.valore")}
            className="field w-40 py-1.5 font-mono text-[12.5px]"
            type={fact?.kind === "date" ? "date" : "text"}
            inputMode={fact?.kind === "number" ? "decimal" : undefined}
            placeholder={fact?.kind === t("settings.conditionBuilder.date") ? "AAAA-MM-GG" : (fact?.example ?? "50000")}
            value={row.values[0] ?? ""}
            onChange={(e) => onChange({ values: [e.target.value] })}
          />
        )}
        {need === 1 && compare && <Explain>{t("rules.cond.aiuto")}</Explain>}
        {need === "n" && (
          <Values
            values={row.values}
            suggestions={suggestions}
            names={fact?.value_names}
            onChange={(values) => onChange({ values })}
          />
        )}
      </div>
      {fact?.example && (
        <span className="text-[11.5px] text-muted">
          {t("settings.conditionBuilder.example", { example: fact.example })}
        </span>
      )}
    </div>
  );
}

/**
 * Valori di "è" / "non è": quelli scelti, più i suggeriti da aggiungere con un clic. `names` dà il
 * nome leggibile dei valori che sono codici: si mostra il nome, nella condizione resta il codice.
 */
function Values({
  values,
  suggestions,
  names,
  onChange,
}: {
  values: string[];
  suggestions: string[];
  names?: Record<string, string>;
  onChange: (v: string[]) => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState("");
  const listId = useId();
  const label = (v: string) => names?.[v] ?? names?.[v.toLowerCase()] ?? v;
  // Chi scrive il nome («dati personali») ottiene il codice, come se l'avesse scelto dall'elenco.
  const codeOf = (v: string) =>
    Object.entries(names ?? {}).find(([, n]) => n.toLowerCase() === v.toLowerCase())?.[0] ?? v;
  const add = (v: string) => {
    const t = codeOf(v.trim());
    if (t && !values.some((x) => x.toLowerCase() === t.toLowerCase())) onChange([...values, t]);
    setDraft("");
  };
  const rest = suggestions.filter((s) => !values.some((v) => v.toLowerCase() === s.toLowerCase())).slice(0, 10);
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1.5">
      <div className="flex flex-wrap gap-1">
        {values.map((v) => (
          <span
            key={v}
            className="inline-flex min-w-0 max-w-full items-center gap-1 border border-rule px-1.5 py-0.5 text-[12.5px]"
          >
            <span className="min-w-0 [overflow-wrap:anywhere]">{label(v)}</span>
            <button
              type="button"
              className="touch-44 shrink-0 text-muted hover:text-danger"
              aria-label={t("settings.common.removeNamed", { name: label(v) })}
              onClick={() => onChange(values.filter((x) => x !== v))}
            >
              ×
            </button>
          </span>
        ))}
        <input
          aria-label={t("settings.conditionBuilder.addAValue")}
          className="field w-32 flex-1 py-1 text-[12.5px]"
          list={listId}
          value={draft}
          placeholder={values.length ? t("settings.conditionBuilder.otherValue") : t("settings.common.valore")}
          onChange={(e) => {
            if (e.target.value.endsWith(",")) add(e.target.value.slice(0, -1));
            else setDraft(e.target.value);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              add(draft);
            }
          }}
          onBlur={() => draft && add(draft)}
        />
        <datalist id={listId}>
          {suggestions.map((s) => (
            <option key={s} value={s} label={label(s) === s ? undefined : label(s)} />
          ))}
        </datalist>
      </div>
      {rest.length > 0 && (
        <div className="flex flex-wrap gap-x-2 gap-y-0.5 text-[12px]">
          {rest.map((s) => (
            <button key={s} type="button" className="text-accent hover:underline" onClick={() => add(s)}>
              + {label(s)}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** Prova della condizione sui fatti di un elemento (POST /conditions/check). */
function Tester({ condition, sample }: { condition: string; sample?: string }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [el, setEl] = useState(sample ?? "");
  const check = useMutation({ mutationFn: () => api.checkCondition(condition, el.trim() || undefined) });
  // Una condizione diversa invalida l'esito della prova precedente.
  useEffect(() => check.reset(), [condition]);
  if (!open) {
    return (
      <div>
        <button type="button" className="text-[12px] text-accent hover:underline" onClick={() => setOpen(true)}>
          {t("settings.conditionBuilder.testOnElement")}
        </button>
      </div>
    );
  }
  const r = check.data;
  const used = r?.facts ? r.keys.map((k) => [k, r.facts![k] ?? []] as const) : [];
  return (
    <div className="flex flex-col gap-1.5 border-l-2 border-hair pl-2.5">
      <div className="flex items-center gap-1.5">
        <input
          aria-label={t("settings.conditionBuilder.elementToTest")}
          className="field w-28 py-1 font-mono text-[12.5px]"
          value={el}
          placeholder="DEM-12"
          onChange={(e) => setEl(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              check.mutate();
            }
          }}
        />
        <button
          type="button"
          className="btn px-2.5 py-1"
          disabled={!el.trim() || check.isPending}
          onClick={() => check.mutate()}
        >
          {t("settings.common.prova")}
        </button>
      </div>
      <ErrorNote error={check.error} />
      {r && !r.ok && <p className="m-0 text-[12.5px] text-danger">{r.error}</p>}
      {r?.result !== undefined && (
        <p className="m-0 text-[12.5px]">
          Su <span className="font-mono">{el.toUpperCase()}</span> è{" "}
          <span className={`font-semibold ${r.result ? "text-ok" : "text-danger"}`}>
            {r.result ? t("settings.processes.true") : t("settings.processes.false")}
          </span>
        </p>
      )}
      {used.length > 0 && (
        <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-3 text-[12px]">
          {used.map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="font-mono text-muted">{k}</dt>
              <dd className="m-0">
                {v.length ? (
                  v.map(String).join(", ")
                ) : (
                  <span className="text-muted">{t("settings.common.assente")}</span>
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </div>
  );
}
