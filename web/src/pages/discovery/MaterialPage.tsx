import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { discoveryNotebookApi, type SourceKind } from "../../api/discoveryNotebookApi";
import { fmtDate } from "../../i18n/format";
import { useDebounced } from "../../lib/useDebounced";
import { AddMaterial } from "./AddMaterial";
import { AssistantSettings } from "./AssistantSettings";
import { LookupLine } from "./Lookups";
import type { Desk, Source } from "./model";
import { materialOf, useN } from "./notebook";
import { ReadAll } from "./ReadAll";
import { SourceLine, sourceDate } from "./SourceLine";

const PAGE = 40;
const kinds: SourceKind[] = ["interview", "note", "document", "minutes", "code"];

/** Tutto il materiale in un'unica linea del tempo, con la ricerca dentro i testi. */
export function MaterialPage({ d }: { d: Desk }) {
  const t = useN();
  const [text, search] = useState("");
  const [kind, setKind] = useState("");
  const [person, setPerson] = useState("");
  const [shown, show] = useState(PAGE);
  const query = useDebounced(text.trim(), 300);
  const hits = useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, "search", d.view.space.rev, query],
    enabled: query.length > 1,
    queryFn: ({ signal }) => discoveryNotebookApi.search(d.view.space.id, query, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
  const { sources } = d.view;
  // Le risposte già trovate nel codice stanno nella linea del tempo; qui restano quelle in corso o non riuscite.
  const lookups = d.view.lookups.filter((l) => l.state !== "done");
  const looking = !!lookups.length && (
    <section>
      {lookups.map((l) => (
        <LookupLine key={l.id} d={d} lookup={l} />
      ))}
    </section>
  );
  if (!sources.length)
    return (
      <div className="ds-stack dn-page">
        <p>{t("list.empty")}</p>
        <AddMaterial d={d} />
        {looking}
        <AssistantSettings d={d} />
      </div>
    );
  const people = [...new Set(sources.flatMap((s) => [materialOf(d, s.id).people, s.name]).filter(Boolean))].sort(
    (a, b) => a.localeCompare(b),
  );
  const passages = new Map((hits.data?.hits ?? []).map((h) => [h.id, h.passage]));
  const rows = sources
    .filter((s) => !kind || s.kind === kind)
    .filter((s) => !person || s.name === person || materialOf(d, s.id).people === person)
    .filter((s) => query.length < 2 || passages.has(s.id))
    .sort((a, b) => sourceDate(d, b).localeCompare(sourceDate(d, a)));
  const now = new Date(d.now).toISOString();
  const planned = rows.filter((s) => s.kind === "interview" && sourceDate(d, s) > now).reverse();
  const past = rows.filter((s) => !planned.includes(s));
  const months = new Map<string, Source[]>();
  for (const s of past.slice(0, shown)) {
    const month = fmtDate(sourceDate(d, s), { month: "long", year: "numeric" });
    months.set(month, [...(months.get(month) ?? []), s]);
  }
  const line = (s: Source) => (
    <SourceLine key={s.id} d={d} source={s} passage={query.length > 1 ? passages.get(s.id) : undefined} />
  );
  return (
    <div className="ds-stack dn-page">
      <AddMaterial d={d} />
      <ReadAll d={d} />
      <input
        type="search"
        className="field"
        aria-label={t("list.search")}
        placeholder={t("list.search")}
        value={text}
        onChange={(ev) => search(ev.target.value)}
      />
      <div className="ds-flex dn-filters">
        <Select className="field" aria-label={t("list.kind")} value={kind} onChange={(ev) => setKind(ev.target.value)}>
          <option value="">{t("list.all")}</option>
          {kinds
            .filter((k) => k !== "code" || sources.some((s) => s.kind === k))
            .map((k) => (
              <option key={k} value={k}>
                {t(`kind.${k}`)}
              </option>
            ))}
        </Select>
        <Select
          className="field"
          aria-label={t("list.person")}
          value={person}
          onChange={(ev) => setPerson(ev.target.value)}
        >
          <option value="">{t("list.everyone")}</option>
          {people.map((p) => (
            <option key={p} value={p}>
              {p}
            </option>
          ))}
        </Select>
      </div>
      <ErrorNote error={hits.error} />
      {looking}
      {!!planned.length && (
        <section>
          <h2>{t("list.planned")}</h2>
          {planned.map(line)}
        </section>
      )}
      {[...months].map(([month, list]) => (
        <section key={month}>
          <h2 className="dn-month">{month}</h2>
          {list.map(line)}
        </section>
      ))}
      {!rows.length && !hits.isFetching && <p role="status">{t("list.none")}</p>}
      {past.length > shown && (
        <button type="button" className="btn ds-fit" onClick={() => show(shown + PAGE)}>
          {t("list.more")}
        </button>
      )}
      <AssistantSettings d={d} />
    </div>
  );
}
