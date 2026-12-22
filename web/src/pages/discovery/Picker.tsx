import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Member } from "../../api";
import { ErrorNote } from "../../components/ui";
import { useD } from "./model";

export function Picker({
  select,
  busy,
  exclude,
}: {
  select: (person: string) => void;
  busy: boolean;
  exclude: string[];
}) {
  const t = useD();
  const [value, set] = useState(""),
    [query, search] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => search(value.trim()), 230);
    return () => clearTimeout(timer);
  }, [value]);
  const result = useQuery({
    queryKey: ["discovery-people", query],
    enabled: query.length >= 2,
    gcTime: 0,
    retry: false,
    queryFn: () => call<{ items: Member[] }>("GET", "/members?limit=30&q=" + encodeURIComponent(query)),
  });
  const options = result.data?.items
    ?.filter((p) => p.member_type === "standard" && !p.service && !exclude.includes(p.id))
    .slice(0, 10);
  return (
    <div className="ds-stack">
      <label>
        {t("member")}
        <input className="field" value={value} onChange={(e) => set(e.target.value)} />
      </label>
      {query === value.trim() &&
        options?.map((p) => (
          <button
            type="button"
            className="btn ds-fit"
            key={p.id}
            disabled={busy}
            onClick={() => {
              select(p.id);
              set("");
            }}
          >
            + {p.display_name}
          </button>
        ))}
      {options?.length === 0 && <small>{t("noMatch")}</small>}
      <ErrorNote error={result.error} />
    </div>
  );
}
