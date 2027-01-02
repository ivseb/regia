// Il rischio del registro a cui legare un'eccezione: il menu ha i più recenti, gli altri si trovano cercandoli.
import { useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { vulnApi } from "../../api/vulnApi";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { useDebounced } from "../../lib/useDebounced";
import { ErrorNote } from "../../components/ui";

/** Quanti rischi manda il server per volta: arrivati qui ce ne possono essere altri. */
const MOST = 100;

export function RiskChoice({
  label,
  value,
  title,
  onChange,
}: {
  label: string;
  value: string;
  /** Il titolo del rischio già legato, che tra i più recenti può non esserci. */
  title?: string | null;
  onChange: (key: string) => void;
}) {
  const [text, setText] = useState("");
  const wanted = useDebounced(text.trim(), 300);
  const [chosen, setChosen] = useState(value ? { key: value, name: title ?? "" } : null);
  const q = useQuery({
    queryKey: ["vuln-risks", wanted],
    queryFn: () => vulnApi.risks(wanted),
    placeholderData: keepPreviousData,
  });
  const found = q.data?.items ?? [];
  const searchable = !!text || found.length >= MOST;
  return (
    <div className="flex flex-col gap-1">
      <label className="flex flex-col gap-1">
        <span className="label">{label}</span>
        <Select
          className="field"
          value={value}
          onChange={(e) => {
            const key = e.target.value;
            const r = found.find((x) => x.key === key);
            if (r) setChosen({ key, name: r.name });
            onChange(key);
          }}
        >
          <option value="">{tr("governance.devsecops.nessuno")}</option>
          {chosen && !found.some((r) => r.key === chosen.key) && (
            <option value={chosen.key}>
              {chosen.key} · {chosen.name}
            </option>
          )}
          {found.map((r) => (
            <option key={r.id} value={r.key}>
              {r.key} · {r.name}
            </option>
          ))}
        </Select>
      </label>
      {searchable && (
        <input
          type="search"
          className="field"
          aria-label={tr("vulnerabilities.risk.search")}
          placeholder={tr("vulnerabilities.risk.search")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
      )}
      {!!wanted && !q.isFetching && found.length === 0 && (
        <span role="status" className="text-[12.5px] text-muted">
          {tr("vulnerabilities.risk.none")}
        </span>
      )}
      <ErrorNote error={q.error} />
    </div>
  );
}
