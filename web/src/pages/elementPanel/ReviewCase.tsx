// Un caso in cui una valutazione si apre: per quali elementi e quando.
import { useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { homeApi, useTypeFacts } from "../../api/configHubApi";
import type { FactInfo } from "../../api";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { useDebounced } from "../../lib/useDebounced";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { valueName, type CondRow } from "../processEditor/model";
import type { Panel } from "./context";
import { mainPath } from "./model";
import { Line, TextButton } from "./parts";
import {
  casesOf,
  declaredFacts,
  openedTypes,
  openingsBefore,
  perItem,
  setOpening,
  whenOf,
  type Opening,
  type ReviewState,
} from "./reviews";
import { whenOpens } from "./reviewWords";
import { writing } from "./reviewWriting";

/** Un dato con più valori di così non si sceglie a caselle: serve il costruttore completo. */
const MANY_VALUES = 12;

export function ReviewCase({ p, x, o, n }: { p: Panel; x: ReviewState; o: Opening; n: number }) {
  const t = useT();
  const each = perItem(x.scope);
  const group = useId();
  const [picking, setPicking] = useState(false);
  const some = o.when !== "" || picking;
  const loaded = useTypeFacts(each ? x.scope : undefined).facts;
  const facts = each ? loaded : p.meta.facts;
  const fields = p.meta.fields ?? [];
  const write = (next: { moment: string; when: string } | null) =>
    p.edit((s) => setOpening(s.def, x.key, each, o, next, writing(t, p)));
  const setWhen = (when: string) => {
    let moment = o.moment;
    const facts = each ? [] : declaredFacts(when, fields);
    // Un dato si può dichiarare anche dopo la nascita: senza dirlo, la valutazione non si aprirebbe più.
    if (moment === "create" && !o.when && facts.length) moment = "declared";
    if (moment === "declared" && !facts.length) moment = "create";
    write({ moment, when });
  };
  const moments = [
    ...(each ? [] : ["create"]),
    ...(!each && declaredFacts(o.when, fields).length ? ["declared"] : []),
    ...openedTypes(p.s.def)
      .filter((k) => k !== x.key && p.s.reviews.some((y) => y.key === k && !perItem(y.scope)))
      .map((k) => `review:${k}`),
    ...mainPath(p.s.def)
      .slice(1)
      .map((ph) => `enter:${ph.name}`),
  ];
  const radio = (on: boolean, name: string, pick: () => void) => (
    <label className="flex min-h-11 cursor-pointer items-center gap-2.5">
      <input
        type="radio"
        name={group}
        className="size-4 flex-none accent-[var(--accent)]"
        checked={on}
        disabled={!p.canPath}
        onChange={pick}
      />
      {name}
    </label>
  );
  return (
    <div data-testid="caso">
      {n > 0 && (
        <div className="flex flex-wrap items-center gap-x-5 border-t border-hair">
          <h4 className="m-0 text-[15px] font-semibold">{t("elementPanel.reviews.case", { n })}</h4>
          {p.canPath && <TextButton onClick={() => write(null)}>{t("elementPanel.reviews.removeCase")}</TextButton>}
        </div>
      )}
      <Line label={t(`elementPanel.reviews.which.${x.scope}`)}>
        {radio(!some, t(`elementPanel.reviews.all.${x.scope}`), () => {
          setPicking(false);
          setWhen("");
        })}
        {radio(some, t("elementPanel.reviews.some"), () => setPicking(true))}
        {some && (
          <div className="pl-7">
            <Cases when={o.when} facts={facts} readOnly={!p.canPath} onChange={setWhen} />
            {!o.when && <p className="m-0 pb-1 text-[13px] text-flag">{t("elementPanel.reviews.stillAll")}</p>}
          </div>
        )}
        {!n && p.canPath && radio(false, t("elementPanel.reviews.noMore"), () => write(null))}
        {o.outer && <p className="m-0 text-[13px] text-muted">{t("elementPanel.reviews.outer")}</p>}
        <Effect p={p} x={x} o={o} />
      </Line>
      <Line label={t("elementPanel.reviews.col.when")}>
        <Select
          className="field my-1 max-w-[420px]"
          aria-label={t("elementPanel.reviews.col.when")}
          disabled={!p.canPath}
          value={o.moment}
          onChange={(e) => write({ moment: e.target.value, when: o.when })}
        >
          {(moments.includes(o.moment) ? moments : [o.moment, ...moments]).map((m) => (
            <option key={m} value={m}>
              {whenOpens(t, p, m)}
            </option>
          ))}
        </Select>
      </Line>
    </div>
  );
}

/** Quanti elementi riguarda adesso, e quanti ne riguardava prima della modifica. */
function Effect({ p, x, o }: { p: Panel; x: ReviewState; o: Opening }) {
  const t = useT();
  const each = perItem(x.scope);
  const before = openingsBefore(p.s, p.base, x.key, each);
  const was = before.length === 1 && before[0].when !== o.when ? before[0].when : undefined;
  const when = useDebounced(o.when, 400);
  const count = (c: string | undefined) => ({
    queryKey: ["cond-count", x.scope, c],
    queryFn: () => homeApi.count(c!, x.scope === "request" ? "business_request" : x.scope),
    enabled: c !== undefined,
    staleTime: 60_000,
  });
  const now = useQuery(count(when)).data;
  const old = useQuery(count(was)).data;
  if (!now?.ok || !now.total) return null;
  return (
    <p className="m-0 py-1 text-[13px] text-muted">
      {t(`elementPanel.reviews.effect.${x.scope}`, { matched: now.matched, total: now.total })}
      {old?.ok && old.matched !== now.matched && ` ${t("elementPanel.reviews.effectWas", { matched: old.matched })}`}
    </p>
  );
}

/** «Solo in certi casi»: un dato e i suoi valori, oppure un altro. Le condizioni composte usano il costruttore. */
function Cases({
  when,
  facts,
  readOnly,
  onChange,
}: {
  when: string;
  facts: FactInfo[];
  readOnly: boolean;
  onChange: (when: string) => void;
}) {
  const t = useT();
  const [rows, setRows] = useState<CondRow[] | null>(() => {
    const r = casesOf(when);
    return r && !r.length ? [EMPTY] : r;
  });
  // Rimettendo la valutazione com'era, la condizione cambia da fuori e le righe la seguono.
  const [seen, setSeen] = useState(when);
  if (seen !== when) {
    setSeen(when);
    if (rows && whenOf(rows) !== when) {
      const r = casesOf(when);
      setRows(r && !r.length ? [EMPTY] : r);
    }
  }
  if (!rows) return <ConditionBuilder value={when} facts={facts} onChange={onChange} />;
  const set = (next: CondRow[]) => {
    setRows(next);
    if (whenOf(next) !== when) onChange(whenOf(next));
  };
  const change = (i: number, r: CondRow) => set(rows.map((y, j) => (j === i ? r : y)));
  const pickable = facts.filter(
    (f) => !f.advanced && (f.kind === "bool" || ((f.values?.length ?? 0) > 1 && f.values!.length <= MANY_VALUES)),
  );
  return (
    <div className="flex flex-col gap-1">
      {rows.map((r, i) => {
        const f = facts.find((y) => y.key.toLowerCase() === r.fact);
        const list = f && !pickable.includes(f) ? [f, ...pickable] : pickable;
        const values = [...new Set([...(f?.values ?? []), ...r.values])];
        return (
          <div key={i} className="flex flex-wrap items-center gap-x-4" data-testid="condizione">
            {i > 0 && <span className="w-full pt-1 text-[13px] text-muted">{t("elementPanel.reviews.orElse")}</span>}
            <span className="w-full max-w-[280px]">
              <Select
                className="field"
                aria-label={t("elementPanel.reviews.fact")}
                disabled={readOnly}
                value={f?.key ?? r.fact}
                onChange={(e) => {
                  const next = facts.find((y) => y.key === e.target.value);
                  change(i, {
                    fact: e.target.value.toLowerCase(),
                    op: next?.kind === "bool" ? "yes" : "is",
                    values: [],
                  });
                }}
              >
                <option value="">{t("elementPanel.reviews.chooseFact")}</option>
                {!f && r.fact && <option value={r.fact}>{r.fact}</option>}
                {list.map((y) => (
                  <option key={y.key} value={y.key}>
                    {y.name}
                  </option>
                ))}
              </Select>
            </span>
            {r.op === "is"
              ? values.map((v) => (
                  <label key={v} className="flex min-h-11 cursor-pointer items-center gap-2">
                    <input
                      type="checkbox"
                      className="size-4 flex-none accent-[var(--accent)]"
                      checked={r.values.includes(v)}
                      disabled={readOnly}
                      onChange={() =>
                        change(i, {
                          ...r,
                          values: r.values.includes(v) ? r.values.filter((y) => y !== v) : [...r.values, v],
                        })
                      }
                    />
                    {valueName(f?.value_names ? { [f.key]: f.value_names } : undefined, f?.key ?? r.fact, v)}
                  </label>
                ))
              : (["yes", "no"] as const).map((v) => (
                  <label key={v} className="flex min-h-11 cursor-pointer items-center gap-2">
                    <input
                      type="radio"
                      className="size-4 flex-none accent-[var(--accent)]"
                      checked={r.op === v}
                      disabled={readOnly}
                      onChange={() => change(i, { ...r, op: v })}
                    />
                    {t(`elementPanel.reviews.${v}`)}
                  </label>
                ))}
            {rows.length > 1 && !readOnly && (
              <TextButton onClick={() => set(rows.filter((_, j) => j !== i))}>{t("elementPanel.remove")}</TextButton>
            )}
          </div>
        );
      })}
      {!readOnly && (
        <div className="flex flex-wrap gap-x-6">
          <TextButton onClick={() => setRows([...rows, EMPTY])}>+ {t("elementPanel.reviews.orAlso")}</TextButton>
          <TextButton onClick={() => setRows(null)}>{t("elementPanel.reviews.precise")}</TextButton>
        </div>
      )}
    </div>
  );
}

const EMPTY: CondRow = { fact: "", op: "is", values: [] };
