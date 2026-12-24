// Risultati della ricerca di Configurazione dentro i contenuti (configHub/contents.ts). Ogni risultato dice cos'è
// e dove sta, e porta al punto giusto; a chi non può aprire la pagina o modificarla dice chi lo gestisce.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { projectConfigApi } from "../../api/configProjectApi";
import { destinazione, dove, searchContents } from "../../configHub/contents";
import type { ConfigEntry } from "../../configHub/configIndex";
import { useT } from "../../i18n/react";
import { approvalOn } from "../../modules";
import { useMe } from "../../shell";

/** Cerca nei contenuti; `enabled` è falso finché non c'è nulla da cercare (nessuna chiamata al server). */
export function useContents(query: string) {
  const q = query.trim();
  const list = useQuery({
    queryKey: ["config-contenuti"],
    queryFn: projectConfigApi.contents,
    enabled: q.length >= 2,
    staleTime: 60_000,
  });
  const t = useT();
  // La lingua entra nella dipendenza: le etichette dei risultati cambiano con lei.
  const me = useMe().data;
  // Un iter di un modulo spento non si vede in «Chi approva»: trovarlo qui porterebbe a una pagina senza di lui.
  const items = useMemo(
    () => (list.data?.items ?? []).filter((c) => c.kind !== "policy" || approvalOn(me, { area: c.area })),
    [list.data, me],
  );
  const hits = useMemo(() => (q.length >= 2 ? searchContents(items, q) : []), [items, q, t]);
  return { hits, loading: q.length >= 2 && list.isLoading, active: q.length >= 2 };
}

export function ContentResults({
  hits,
  entries,
}: {
  hits: ReturnType<typeof useContents>["hits"];
  entries: ConfigEntry[];
}) {
  const t = useT();
  if (hits.length === 0) return null;
  return (
    <section className="flex flex-col" aria-labelledby="config-nei-contenuti" data-testid="config-contenuti">
      <div className="flex flex-wrap items-baseline gap-x-3 border-b-2 border-rule pb-1.5">
        <h2 id="config-nei-contenuti" className="m-0 text-[18px] font-bold">
          {t("config.cerca.title")}
        </h2>
        <span className="text-[12.5px] text-muted">{t("config.cerca.intro")}</span>
      </div>
      <ul className="m-0 grid list-none grid-cols-1 gap-x-8 p-0 md:grid-cols-2">
        {hits.map((c) => {
          const d = destinazione(c, entries);
          const body = (
            <>
              <span className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-semibold">{c.name}</span>
                {!c.can_edit && (
                  <span className="border border-rule px-1.5 text-[11.5px] font-semibold text-muted">
                    {t("config.cerca.sola")}
                  </span>
                )}
              </span>
              <span className="text-[12.5px] text-muted">{dove(c)}</span>
              {!c.can_edit && (
                <span className="text-[12.5px] text-muted" data-testid="contenuto-gestisce">
                  {c.owners.length > 0
                    ? t("config.cerca.managesIt", { names: c.owners.join(", ") })
                    : t("config.cerca.adminsManageIt")}
                </span>
              )}
            </>
          );
          return (
            <li key={`${c.kind}:${c.id}`} className="border-b border-hair" data-testid={`contenuto-${c.kind}`}>
              {d.entry ? (
                <Link
                  to={d.entry.to}
                  search={d.entry.search as never}
                  hash={d.hash}
                  className="flex min-h-11 flex-col gap-0.5 py-2.5 text-fg no-underline hover:text-accent"
                  aria-label={`${c.can_edit ? t("config.cerca.open") : t("config.cerca.openReadOnly")}: ${c.name}`}
                >
                  {body}
                </Link>
              ) : (
                <div className="flex min-h-11 flex-col gap-0.5 py-2.5">{body}</div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
