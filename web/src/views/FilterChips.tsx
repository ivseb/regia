// Filtri visuali accanto alla query testuale (piano, passo 16): ogni clausola della query è
// un chip che si modifica con le proposte del server (le stesse dell'autocompletamento), e
// ogni modifica a un chip riscrive la query. Chi non conosce il linguaggio filtra qui; chi lo
// conosce scrive nella barra, e i chip si aggiornano.
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { queryApi, type QueryField, type Suggestion } from "../api";
import { useT } from "../i18n/react";
import { useTypeNames } from "../api/typesApi";
import { tr } from "../i18n/core";
import { parseAmount } from "../lib/money";
import {
  addClause,
  clausesOf,
  newClauseIndex,
  quoteValue,
  replaceClause,
  sameValue,
  typedValue,
  unquote,
  type Clause,
  type TypedKind,
} from "./filters";

/** Il nome mostrato di un campo di sistema o di modulo, per chiave: nella query il nome è italiano, qui segue la lingua. */
const TITLES: Record<string, () => string> = {
  type: () => tr("views.field.type"),
  state: () => tr("views.col.state"),
  space: () => tr("views.col.space"),
  key: () => tr("views.col.key"),
  number: () => tr("views.field.number"),
  assignee: () => tr("views.col.assignee"),
  reporter: () => tr("views.col.reporter"),
  parent: () => tr("views.field.parent"),
  updated: () => tr("views.col.updated"),
  created: () => tr("views.col.created"),
  resolved: () => tr("views.col.resolved"),
  start: () => tr("views.col.start"),
  end: () => tr("views.col.end"),
  watched: () => tr("views.field.watched"),
  unit: () => tr("views.field.unit"),
  driver: () => tr("views.field.driver"),
  sla_due: () => tr("views.field.slaDue"),
  deadline: () => tr("keyboard.field.deadline"),
  desired: () => tr("keyboard.field.desired"),
  mandatory: () => tr("keyboard.field.mandatory"),
  rag: () => tr("keyboard.field.rag"),
  next_report: () => tr("keyboard.field.nextReport"),
  review_team: () => tr("keyboard.field.reviewTeam"),
  approved_budget: () => tr("keyboard.field.approvedBudget"),
  costs: () => tr("keyboard.field.withCosts"),
  application: () => tr("keyboard.field.application"),
  request: () => tr("keyboard.field.request"),
  team: () => tr("views.field.team"),
  asset: () => tr("views.field.asset"),
  sprint: () => tr("views.field.sprint"),
  label: () => tr("work.etichette.col"),
  vuln_due: () => tr("views.field.vulnDue"),
  revisione: () => tr("views.field.review"),
};
const SIGLE = new Set(["sla", "kpi", "cve", "id", "nis2", "dora"]);
/** Un campo con il nome che la lista gli dà (le richieste chiamano l'assegnatario «Responsabile», come la scheda). */
type Titled = QueryField & { title?: string };
export function fieldTitle(f: Titled): string {
  if (f.title) return f.title;
  if (f.source === "custom") return f.label;
  const known = TITLES[f.key];
  if (known) return known();
  const words = f.name.split("_").map((w) => (SIGLE.has(w) ? w.toUpperCase() : w));
  const t = words.join(" ");
  return t.charAt(0).toUpperCase() + t.slice(1);
}

// I campi che quasi tutti cercano per primi, nell'ordine in cui compaiono nel menu.
const MAIN = ["state", "assignee", "type", "space", "updated", "created", "reporter", "watched", "end", "resolved"];

const DATE_PRESETS = [
  { value: "oggi", label: "views.preset.today" },
  { value: "settimana", label: "views.preset.week" },
  { value: "mese", label: "views.preset.month" },
  { value: "-7g", label: "views.preset.last7" },
  { value: "-30g", label: "views.preset.last30" },
  { value: "+7g", label: "views.preset.next7" },
  { value: "+30g", label: "views.preset.next30" },
  { value: "vuoto", label: "views.preset.empty" },
  { value: "presente", label: "views.preset.set" },
] as const;

const isDate = (f?: QueryField) => f?.kind === "date" || f?.data_type === "date" || f?.data_type === "datetime";
const isNumber = (f?: QueryField) => f?.kind === "number";
/** Come leggere ciò che si scrive nel pannello: testi e indirizzi si cercano per contenuto, il resto ha i suoi nomi. */
const typedKind = (f?: QueryField): TypedKind =>
  f?.data_type === "duration"
    ? "duration"
    : isNumber(f)
      ? "number"
      : isDate(f)
        ? "date"
        : f?.source === "custom" && f.kind === "text"
          ? "text"
          : "name";

/** Un valore come lo legge una persona: senza virgolette, «contiene acme» al posto di *acme*. */
function showValue(v: string): string {
  const bare = unquote(v);
  const word = /^\*(.+)\*$/.exec(bare)?.[1];
  return word ? tr("views.contains", { text: word }) : bare;
}

/** `name`: il nome mostrato di un valore (per il tipo, «Richiesta» al posto di business_request). */
function summary(c: Clause, name: (v: string) => string = (v) => v): string {
  const vs = c.values.map(showValue).map(name);
  return vs.length > 2 ? `${vs.slice(0, 2).join(", ")} +${vs.length - 2}` : vs.join(", ");
}

/** `typeKey`: il tipo della lista; i campi di quel tipo si propongono per primi (e quelli di altri tipi restano nascosti). */
export function FilterChips({
  query,
  onQuery,
  fields: all,
  typeKey,
}: {
  query: string;
  onQuery: (q: string) => void;
  fields: QueryField[];
  typeKey?: string;
}) {
  const t = useT();
  const fields: Titled[] = useMemo(
    () =>
      typeKey === "business_request"
        ? all.map((f) => (f.key === "assignee" ? { ...f, title: t("views.col.owner") } : f))
        : all,
    [all, typeKey, t],
  );
  const clauses = useMemo(() => clausesOf(query), [query]);
  // Chip aperto: la sua posizione tra le clausole, il nome del campo per un filtro nuovo, null = nessuno.
  const [open, setOpen] = useState<number | string | null>(null);
  const byName = useMemo(() => {
    // Tutti i nomi che il server accetta per ogni campo, italiani e inglesi.
    const m = new Map<string, QueryField>();
    for (const f of fields) for (const n of f.names) m.set(n, f);
    return m;
  }, [fields]);
  const field = (c: Clause) => byName.get(c.field.toLowerCase());
  return (
    <div className="mx-4 mt-2 flex flex-wrap items-center gap-1.5 md:mx-7" role="group" aria-label={t("views.filters")}>
      {clauses.map((c, i) => (
        <Chip
          key={`${i}:${c.field.toLowerCase()}`}
          index={i}
          clause={c}
          field={field(c)}
          query={query}
          open={open === i}
          onOpen={(on) => setOpen(on ? i : null)}
          // Tolto l'ultimo valore il chip sparisce: il pannello resta aperto, pronto per il valore nuovo.
          onEmptied={() => setOpen(field(c) ? c.field.toLowerCase() : null)}
          onQuery={onQuery}
        />
      ))}
      <AddFilter
        fields={fields}
        typeKey={typeKey}
        used={
          new Set(
            clauses
              .filter((c) => !c.neg)
              .map((c) => byName.get(c.field.toLowerCase())?.name.toLowerCase() ?? c.field.toLowerCase()),
          )
        }
        onPick={(f) => {
          // Un campo già filtrato si modifica sul suo chip.
          const ex = clauses.findIndex((c) => !c.neg && byName.get(c.field.toLowerCase()) === f);
          setOpen(ex >= 0 ? ex : f.name.toLowerCase());
        }}
      />
      {typeof open === "string" && (
        <span className="relative">
          <Editor
            key={open}
            initial={{ kind: "clause", field: open, neg: false, values: [] }}
            index={null}
            field={byName.get(open)}
            query={query}
            onQuery={onQuery}
            onClose={() => setOpen(null)}
          />
        </span>
      )}
    </div>
  );
}

function Chip({
  index,
  clause,
  field,
  query,
  open,
  onOpen,
  onEmptied,
  onQuery,
}: {
  /** Posizione tra le clausole della query. */
  index: number;
  clause: Clause;
  field?: QueryField;
  query: string;
  open: boolean;
  onOpen: (on: boolean) => void;
  onEmptied: () => void;
  onQuery: (q: string) => void;
}) {
  const t = useT();
  const tn = useTypeNames();
  const title = field ? fieldTitle(field) : clause.field;
  const isType = field?.key === "type";
  const remove = () => {
    onQuery(replaceClause(query, index, null));
    onOpen(false);
  };
  return (
    <span className="relative inline-flex w-max max-w-full shrink-0 items-stretch border-[1.5px] border-rule bg-bg text-[12.5px]">
      <button
        className="flex min-w-0 flex-wrap items-baseline gap-1.5 px-2 py-1 text-left hover:bg-sel max-md:min-h-9 max-md:items-center"
        aria-expanded={open}
        aria-haspopup="dialog"
        title={t("views.filterEdit", { title })}
        onClick={() => onOpen(!open)}
      >
        <span className="min-w-0 font-semibold [overflow-wrap:anywhere]">{title}</span>
        <span className="text-muted">{clause.neg ? t("views.isNot") : t("views.is")}</span>
        <span className="min-w-0 [overflow-wrap:anywhere]">
          {summary(clause, isType ? (v) => tn.name(v, v) : undefined)}
        </span>
      </button>
      <button
        className="touch-44 shrink-0 border-l border-hair px-1.5 text-muted hover:bg-sel hover:text-fg"
        aria-label={t("views.removeFilterOf", { title })}
        onClick={remove}
      >
        ×
      </button>
      {open && (
        <Editor
          initial={clause}
          index={index}
          field={field}
          query={query}
          onQuery={onQuery}
          onClose={() => onOpen(false)}
          onEmptied={onEmptied}
        />
      )}
    </span>
  );
}

/** Pannello di un chip: valori proposti dal server, valori liberi, date relative, esclusione. */
function Editor({
  initial,
  index,
  field,
  query,
  onQuery,
  onClose,
  onEmptied,
}: {
  initial: Clause;
  /** Posizione tra le clausole della query; null per un filtro nuovo. */
  index: number | null;
  field?: QueryField;
  query: string;
  onQuery: (q: string) => void;
  onClose: () => void;
  onEmptied?: () => void;
}) {
  const t = useT();
  const id = useId();
  const box = useRef<HTMLDivElement>(null);
  const [text, setText] = useState("");
  // La clausola in modifica; per un chip nuovo vive qui finché non ha un valore.
  const [draft, setDraft] = useState<Clause>(initial);
  // Dove sta la clausola: un filtro nuovo prende posto quando riceve il primo valore.
  const [at, setAt] = useState(index);
  const title = field ? fieldTitle(field) : initial.field;
  const date = isDate(field);
  const number = isNumber(field);
  // «Senza data» e «Con una data» solo dove la data può mancare: un elemento è sempre stato creato e aggiornato.
  const offered = (p: { value: string }) => field?.nullable || !["vuoto", "presente"].includes(p.value);
  const typed = typedKind(field);
  // Nelle proposte del filtro per tipo il nome del tipo, non la chiave tecnica (business_request).
  const tn = useTypeNames();
  const isTypeField = field?.key === "type";

  useEffect(() => {
    const out = (e: MouseEvent) => !box.current?.contains(e.target as Node) && onClose();
    window.addEventListener("mousedown", out);
    return () => window.removeEventListener("mousedown", out);
  }, [onClose]);
  useEffect(() => box.current?.querySelector("input")?.focus(), []);

  // La query senza questo chip: contesto per le proposte (le fasi dipendono dal tipo).
  const base = useMemo(() => (at == null ? query : replaceClause(query, at, null)), [query, at]);
  const fname = /[\s:,"]/.test(initial.field) ? `"${initial.field}"` : initial.field;
  // Un testo con gli spazi («Mario Ro») va dopo una virgoletta aperta, altrimenti conta solo la prima parola.
  const probe = `${base ? base + " " : ""}${fname}: ${/\s/.test(text.trim()) ? '"' : ""}${text.trimStart()}`;
  const sugg = useQuery({
    queryKey: ["chip-suggest", probe],
    queryFn: ({ signal }) => queryApi.suggest(probe, probe.length, signal),
    staleTime: 30_000,
    placeholderData: (p) => p,
  });
  const items: Suggestion[] = (sugg.data?.context === "value" ? sugg.data.items : []).filter(
    (s) => s.kind === "value" || s.kind === "keyword",
  );

  // Applica la clausola alla query. Un chip nuovo senza valori non cambia nulla.
  const apply = (next: Clause) => {
    setDraft(next);
    let q = query;
    if (at != null) {
      q = replaceClause(query, at, next);
      if (!next.values.length) {
        setAt(null);
        onEmptied?.();
      }
    } else if (next.values.length) {
      setAt(newClauseIndex(query));
      q = addClause(query, next);
    }
    if (q !== query) onQuery(q);
  };
  const has = (v: string) => draft.values.some((x) => sameValue(x, v));
  const toggle = (v: string) => {
    const raw = quoteValue(v);
    apply({
      ...draft,
      values: has(raw) ? draft.values.filter((x) => !sameValue(x, raw)) : [...draft.values, raw],
    });
  };
  // Un testo che per quel campo non ha senso («abc» su un importo) si dice qui, senza rompere l'elenco.
  const [wrong, setWrong] = useState(false);
  const addText = () => {
    if (!text.trim()) return;
    const v = typedValue(typed, text, parseAmount);
    setWrong(v == null);
    if (v == null) return;
    if (!has(v)) apply({ ...draft, values: [...draft.values, v] });
    setText("");
  };
  // Date e numeri a intervallo: da / a.
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const range = () => {
    if (!from && !to) return;
    const v = typedValue(typed, `${from}..${to}`, parseAmount);
    setWrong(v == null);
    if (v != null) apply({ ...draft, values: [v] });
  };
  const wrongText = wrong && (
    <p role="alert" className="m-0 text-[12px] text-danger">
      {t(typed === "duration" ? "views.notDuration" : number ? "views.notNumber" : "views.notDate")}
    </p>
  );

  return (
    <div
      ref={box}
      role="dialog"
      aria-label={t("views.filterTitle", { title })}
      onKeyDown={(e) => e.key === "Escape" && onClose()}
      className={`z-40 flex w-[340px] max-w-[calc(100vw-32px)] flex-col border-[1.5px] border-rule bg-bg max-md:fixed max-md:inset-x-4 max-md:top-16 max-md:max-h-[calc(100dvh-5rem)] max-md:overflow-y-auto md:absolute md:top-full md:left-0 mt-1`}
    >
      <div className="label flex items-center justify-between gap-2 border-b-2 border-rule px-3 py-2">
        <span className="min-w-0 [overflow-wrap:anywhere]">{title}</span>
        <label className="flex items-center gap-1.5 text-[12px] font-normal tracking-normal normal-case">
          <input type="checkbox" checked={draft.neg} onChange={(e) => apply({ ...draft, neg: e.target.checked })} />
          {t("views.exclude")}
        </label>
      </div>
      {draft.values.length > 0 && (
        <ul
          className="m-0 flex list-none flex-wrap gap-1 border-b border-hair p-2"
          aria-label={t("views.chosenValues")}
        >
          {draft.values.map((v) => (
            <li key={v} className="inline-flex items-center border border-hair bg-sel/60 text-[12px]">
              <span className="px-1.5 py-0.5">{showValue(v)}</span>
              <button
                className="px-1 text-muted hover:text-fg"
                aria-label={t("views.removeValue", { value: showValue(v) })}
                onClick={() => toggle(v)}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      {(date || number) && (
        <div className="flex flex-col gap-2 border-b border-hair p-2">
          <div className="flex flex-wrap gap-1">
            {(date ? DATE_PRESETS : []).filter(offered).map((p) => (
              <button
                key={p.value}
                className={`border px-1.5 py-0.5 text-[12px] ${has(p.value) ? "border-accent text-accent" : "border-hair hover:border-rule"}`}
                aria-pressed={has(p.value)}
                onClick={() => apply({ ...draft, values: has(p.value) ? [] : [p.value] })}
              >
                {t(p.label)}
              </button>
            ))}
          </div>
          <div className="flex items-end gap-2">
            <label className="flex min-w-0 flex-1 flex-col text-[11.5px] text-muted">
              {t(date ? "views.from" : "views.fromNumber")}
              <input
                type={date ? "date" : "text"}
                inputMode={date ? undefined : "decimal"}
                className="field py-1 text-[12.5px]"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
                onBlur={range}
              />
            </label>
            <label className="flex min-w-0 flex-1 flex-col text-[11.5px] text-muted">
              {t(date ? "views.to" : "views.toNumber")}
              <input
                type={date ? "date" : "text"}
                inputMode={date ? undefined : "decimal"}
                className="field py-1 text-[12.5px]"
                value={to}
                onChange={(e) => setTo(e.target.value)}
                onBlur={range}
              />
            </label>
          </div>
        </div>
      )}
      <div className="border-b border-hair p-2">
        <label htmlFor={`${id}-t`} className="sr-only">
          {t("views.searchOrType")}
        </label>
        <input
          id={`${id}-t`}
          className="field w-full py-1 text-[12.5px]"
          placeholder={t(
            typed === "duration"
              ? "fields.durationPlaceholder"
              : date
                ? "views.typeDatePlaceholder"
                : number
                  ? "views.typeNumberPlaceholder"
                  : "views.typePlaceholder",
          )}
          value={text}
          autoComplete="off"
          onChange={(e) => {
            setText(e.target.value);
            setWrong(false);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              // Invio sceglie l'unica proposta rimasta, altrimenti usa il testo scritto.
              if (items.length === 1) {
                toggle(items[0].insert.trim());
                setText("");
              } else addText();
            }
          }}
        />
        {wrongText}
      </div>
      {/* Per le date bastano le scelte rapide; le proposte compaiono se si scrive. */}
      <ul className={`m-0 max-h-60 list-none overflow-y-auto p-0 ${date && !text ? "hidden" : ""}`}>
        {items.map((s) => {
          const v = s.insert.trim();
          return (
            <li key={s.kind + s.label}>
              <label className="flex cursor-pointer items-center gap-2 border-b border-hair px-3 py-1.5 last:border-b-0 hover:bg-sel/60">
                <input type="checkbox" checked={has(v)} onChange={() => toggle(v)} />
                <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
                  {isTypeField ? tn.name(unquote(v), s.label) : s.label}
                </span>
                {s.detail && (
                  <span className="max-w-[40%] text-right text-[11.5px] [overflow-wrap:anywhere] text-muted">
                    {s.detail}
                  </span>
                )}
              </label>
            </li>
          );
        })}
        {items.length === 0 && !sugg.isPending && (
          <li className="px-3 py-2 text-[12.5px] text-muted">
            {text ? t("views.noSuggestions") : t("views.typeValue")}
          </li>
        )}
      </ul>
      <div className="flex items-center justify-between gap-2 border-t border-hair px-3 py-1.5">
        {index != null ? (
          <button
            className="text-[12.5px] text-muted underline hover:text-fg"
            onClick={() => {
              apply({ ...draft, values: [] });
              onClose();
            }}
          >
            {t("views.removeFilter")}
          </button>
        ) : (
          <span />
        )}
        <button className="btn py-0.5 text-[12.5px]" onClick={onClose}>
          {t("views.done")}
        </button>
      </div>
    </div>
  );
}

/** Menu "+ Filtro": cerca tra i campi e ne apre il chip. */
function AddFilter({
  fields,
  used,
  onPick,
  typeKey,
}: {
  fields: QueryField[];
  used: Set<string>;
  onPick: (f: QueryField) => void;
  typeKey?: string;
}) {
  const t = useT();
  const tn = useTypeNames();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const out = (e: MouseEvent) => !box.current?.contains(e.target as Node) && setOpen(false);
    window.addEventListener("mousedown", out);
    return () => window.removeEventListener("mousedown", out);
  }, [open]);
  const list = useMemo(() => {
    const t = text.trim().toLowerCase();
    const match = (f: QueryField) => !t || fieldTitle(f).toLowerCase().includes(t) || f.name.toLowerCase().includes(t);
    // "sort" e campi senza senso come filtro (titolo: solo per ordinare) restano fuori.
    const usable = fields.filter((f) => f.key !== "title" && match(f));
    // Campi del tipo della lista (associati al tipo o offerti dal suo modulo): in cima.
    const own = typeKey ? usable.filter((f) => f.types?.includes(typeKey)) : [];
    // Campi di altri tipi: fuori dalla vista, a meno che non si stia cercando per nome.
    const foreign = typeKey ? usable.filter((f) => f.types && !f.types.includes(typeKey)) : [];
    const ok = usable.filter((f) => !own.includes(f) && !foreign.includes(f));
    const main = MAIN.map((k) => ok.find((f) => f.key === k)).filter((f): f is QueryField => !!f);
    const custom = ok.filter((f) => f.source === "custom");
    const rest = ok.filter((f) => !main.includes(f) && f.source !== "custom");
    return { own, main, custom, rest, other: t ? foreign : [] };
  }, [fields, text, typeKey]);
  const row = (f: QueryField) => (
    <li key={f.key}>
      <button
        className="flex w-full items-baseline gap-2 border-b border-hair px-3 py-1.5 text-left hover:bg-sel/60"
        onClick={() => {
          setOpen(false);
          setText("");
          onPick(f);
        }}
      >
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{fieldTitle(f)}</span>
        {used.has(f.name.toLowerCase()) && <span className="text-[11px] text-muted">{t("views.inUse")}</span>}
        <span className="font-mono text-[11px] text-muted">{f.name}</span>
      </button>
    </li>
  );
  const section = (label: string, items: QueryField[]) =>
    items.length > 0 && (
      <>
        <li className="label border-b border-hair bg-sel/40 px-3 py-1">{label}</li>
        {items.map(row)}
      </>
    );
  return (
    <div ref={box} className="relative" onKeyDown={(e) => e.key === "Escape" && setOpen(false)}>
      <button
        className="btn py-1 text-[12.5px]"
        aria-expanded={open}
        aria-haspopup="true"
        onClick={() => setOpen((o) => !o)}
      >
        {t("views.addFilter")}
      </button>
      {open && (
        <div className="z-40 mt-1 flex w-[320px] max-w-[calc(100vw-32px)] flex-col border-[1.5px] border-rule bg-bg max-md:fixed max-md:inset-x-4 md:absolute md:top-full md:left-0">
          <div className="border-b-2 border-rule p-2">
            <input
              autoFocus
              className="field w-full py-1 text-[12.5px]"
              placeholder={t("views.searchField")}
              aria-label={t("views.searchFieldLabel")}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </div>
          <ul className="m-0 max-h-72 list-none overflow-y-auto p-0">
            {typeKey && section(t("keyboard.filter.ofType", { type: tn.name(typeKey, typeKey) }), list.own)}
            {section(t("views.main"), list.main)}
            {section(t("views.customFields"), list.custom)}
            {section(t("views.others"), list.rest)}
            {section(t("keyboard.filter.otherTypes"), list.other)}
            {list.own.length + list.main.length + list.custom.length + list.rest.length + list.other.length === 0 && (
              <li className="px-3 py-2 text-[12.5px] text-muted">{t("views.noField")}</li>
            )}
          </ul>
        </div>
      )}
    </div>
  );
}
