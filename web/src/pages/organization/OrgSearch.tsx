import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { orgApi, type OrgUnitNode } from "../../api";
import { useT } from "../../i18n/react";
import { useDebounced } from "../../lib/useDebounced";
import { matching } from "./orgTree";

// Risultati scritti sotto il campo; nell'organigramma si evidenziano tutti.
const LISTED = 6;
// Quante persone si chiedono: il massimo che il server dà, perché il loro reparto si evidenzi anche se non sono in elenco.
const ASKED = 200;

/** Cerca un'unità o una persona e la evidenzia nell'organigramma. */
export function OrgSearch({
  items,
  onSearch,
  onFound,
  onOpen,
}: {
  items: OrgUnitNode[];
  onSearch: () => void;
  onFound: (ids: Set<string>) => void;
  onOpen: (id: string) => void;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const q = useDebounced(text.trim(), 250);
  const people = useQuery({
    queryKey: ["org", "people", q],
    queryFn: () => orgApi.people({ q, limit: ASKED }),
    enabled: q.length >= 2,
  });
  const units = useMemo(() => matching(items, q), [items, q]);
  const persons = useMemo(() => (q.length >= 2 ? (people.data?.items ?? []) : []), [people.data, q]);
  useEffect(() => {
    onFound(new Set([...units.map((u) => u.id), ...persons.flatMap((p) => p.units.map((u) => u.unit_id))]));
  }, [units, persons, onFound]);
  const nothing = q.length >= 2 && people.isSuccess && units.length + persons.length === 0;
  return (
    <div className="grid w-full min-w-0 gap-2 sm:max-w-sm">
      <input
        type="search"
        className="field min-h-11 w-full"
        aria-label={t("organization.chart.search")}
        placeholder={t("organization.chart.search")}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
          onSearch();
        }}
      />
      {nothing && (
        <p role="status" className="m-0 text-[13px] text-muted">
          {t("organization.chart.notFound")}
        </p>
      )}
      {persons.length > 0 && (
        <ul aria-label={t("organization.nav.people")} className="m-0 grid list-none gap-1 p-0 text-[13px]">
          {persons.slice(0, LISTED).map((p) => (
            <li key={p.member_id}>
              <strong>{p.name}</strong>
              {p.units.length === 0 && <span className="text-muted"> · {t("budget.org.noUnits")}</span>}
              {p.units.map((u) => (
                <button
                  key={u.unit_id}
                  type="button"
                  className="touch-44 ml-2 text-accent underline"
                  onClick={() => onOpen(u.unit_id)}
                >
                  {u.name}
                </button>
              ))}
            </li>
          ))}
        </ul>
      )}
      {persons.length > LISTED && (
        <p className="m-0 text-[13px] text-muted">{t("organization.chart.morePeople", { count: LISTED })}</p>
      )}
    </div>
  );
}
