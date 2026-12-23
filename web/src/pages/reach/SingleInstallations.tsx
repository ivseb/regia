// Le installazioni scelte una per una: serve quando la protezione sta davanti a un solo sito e non a tutta la piattaforma.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { envApi, environmentName } from "../../components/environments";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useDebounced } from "../../lib/useDebounced";
import type { Chosen } from "../../api/reachApi";

const SHOWN = 8;
const describe = (x: Chosen) =>
  [x.service !== x.application && x.service, environmentName(x.environment), x.url].filter(Boolean).join(" · ");

type Props = { ids: string[]; known: Chosen[]; onChange: (ids: string[]) => void };

export function SingleInstallations({ ids, known, onChange }: Props) {
  const t = useT();
  const [picked, setPicked] = useState(known);
  const rows = picked.filter((x) => ids.includes(x.id));
  // Quelle di applicazioni riservate restano scelte, ma qui si contano soltanto.
  const hidden = ids.length - rows.length;
  const add = (x: Chosen) => {
    setPicked((all) => [...all.filter((y) => y.id !== x.id), x]);
    onChange([...ids, x.id]);
  };
  return (
    <details open={ids.length > 0} className="pt-1">
      <summary className="cursor-pointer text-accent">{t("reach.pr.single")}</summary>
      <div className="flex min-w-0 flex-col gap-1 pt-2">
        {rows.map((x) => (
          <label key={x.id} className="flex min-h-[32px] items-center gap-2">
            <input type="checkbox" checked onChange={() => onChange(ids.filter((id) => id !== x.id))} />
            <span className="min-w-0 [overflow-wrap:anywhere]">
              {x.application} <span className="text-[12.5px] text-muted">{describe(x)}</span>
            </span>
          </label>
        ))}
        {hidden > 0 && <span className="text-[13px] text-muted">{t("reach.pr.kept", { count: hidden })}</span>}
        <Search ids={ids} onAdd={add} />
      </div>
    </details>
  );
}

function Search({ ids, onAdd }: { ids: string[]; onAdd: (x: Chosen) => void }) {
  const t = useT();
  const [text, setText] = useState("");
  const wanted = useDebounced(text.trim(), 300);
  const q = useQuery({
    queryKey: ["devsecops", "installations", "pick", wanted],
    queryFn: () => envApi.allInstallations({ q: wanted }),
    enabled: wanted.length > 1,
  });
  const found = (wanted.length > 1 ? (q.data?.items ?? []) : [])
    .filter((x) => !ids.includes(x.id))
    .map((x) => ({
      id: x.id,
      application: x.application ?? x.service,
      service: x.service,
      environment: x.environment,
      url: x.url ?? "",
    }));
  return (
    <>
      <label className="flex max-w-sm flex-col gap-1">
        <span className="label">{t("reach.pr.singleFind")}</span>
        <input type="search" className="field" value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <ErrorNote error={q.error} />
      <ul className="m-0 list-none p-0" aria-live="polite">
        {found.slice(0, SHOWN).map((x) => (
          <li key={x.id} className="flex flex-wrap items-center gap-x-3 py-1">
            <span className="min-w-0 flex-1 basis-60 [overflow-wrap:anywhere]">
              {x.application} <span className="text-[12.5px] text-muted">{describe(x)}</span>
            </span>
            <button
              type="button"
              className="btn btn-quiet"
              aria-label={t("reach.pr.singleAddName", { name: `${x.application}, ${describe(x)}` })}
              onClick={() => onAdd(x)}
            >
              {t("reach.pr.singleAdd")}
            </button>
          </li>
        ))}
        {q.isSuccess && wanted.length > 1 && found.length === 0 && (
          <li className="text-muted">{t("reach.pr.singleNone")}</li>
        )}
        {found.length > SHOWN && <li className="text-[13px] text-muted">{t("reach.pr.singleMore")}</li>}
      </ul>
    </>
  );
}
