// Configurazione → Come funzionano gli elementi: gli elementi dei moduli accesi, con il loro percorso in
// una riga. Da qui si apre il pannello di ciascuno.
import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api, ApiError, type ProcessInfo } from "../../api";
import { typesApi, TypeMark, type TypeName } from "../../api/typesApi";
import { ErrorNote, Loading } from "../../components/ui";
import { getLang } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { moduleOfType, typeOn, type ModuleKey } from "../../modules";
import { MODULE_NAMES, PageHeader, useMe } from "../../shell";

/** La strada principale del lavoro, nell'ordine in cui un elemento porta al successivo. */
export const CHAIN = ["business_request", "project", "work_package", "epic"];

export type ElementEntry = { type: TypeName; processes: ProcessInfo[] };

/** Gli elementi che si possono configurare: con un processo, non archiviati, di un modulo acceso. */
export function useElements() {
  const me = useMe();
  const processes = useQuery({ queryKey: ["processes"], queryFn: api.processes });
  const names = useQuery({ queryKey: ["type-names", getLang()], queryFn: () => typesApi.names(getLang()) });
  const items = useMemo<ElementEntry[]>(
    () =>
      (names.data?.items ?? [])
        .filter((x) => !x.archived && typeOn(me.data, x.key))
        .map((type) => ({
          type,
          processes: (processes.data?.items ?? []).filter((p) => p.type === type.key && !p.archived),
        }))
        .filter((x) => x.processes.length > 0),
    [names.data, processes.data, me.data],
  );
  return { items, loading: processes.isPending || names.isPending, error: processes.error ?? names.error };
}

export function ElementsHome() {
  const t = useT();
  const { items, loading, error } = useElements();
  const chain = CHAIN.flatMap((k) => items.filter((x) => x.type.key === k));
  const rest = items.filter((x) => !CHAIN.includes(x.type.key));
  const groups = [
    { key: "chain", title: t("elementPanel.home.chain"), items: chain },
    ...(Object.keys(MODULE_NAMES) as ModuleKey[]).map((m) => ({
      key: m,
      title: t(MODULE_NAMES[m]),
      items: rest.filter((x) => moduleOfType(x.type.key) === m),
    })),
    {
      key: "other",
      title: t("elementPanel.home.other"),
      items: rest.filter((x) => !moduleOfType(x.type.key)),
    },
  ].filter((g) => g.items.length > 0);
  return (
    <>
      <PageHeader
        path={t("elementPanel.home.path")}
        title={t("elementPanel.home.title")}
        aiuto={t("elementPanel.home.help")}
      />
      <div className="flex max-w-[1100px] flex-col gap-7 px-4 pb-12 md:px-7">
        {loading && <Loading />}
        <PanelError error={error} />
        {groups.map((g) => (
          <section key={g.key} aria-label={g.title}>
            <h2 className="m-0 border-b-2 border-rule pb-1.5 text-[17px] font-bold">{g.title}</h2>
            <ul className="m-0 list-none p-0">
              {g.items.map((x) => (
                <ElementRow key={x.type.key} item={x} />
              ))}
            </ul>
          </section>
        ))}
      </div>
    </>
  );
}

function ElementRow({ item }: { item: ElementEntry }) {
  const t = useT();
  const proc = [...item.processes].sort((a, b) => a.priority - b.priority)[0];
  const phases = proc.phases ?? [];
  const draft = item.processes.some((p) => p.versions.some((v) => v.status === "draft"));
  const more = item.processes.length;
  return (
    <li className="border-b border-hair">
      <Link
        to="/settings/elements/$type"
        params={{ type: item.type.key }}
        className="flex min-h-14 items-center gap-3 px-1 py-2.5 text-fg no-underline hover:bg-sel/50"
        data-testid={`elemento-${item.type.key}`}
      >
        <TypeMark icon={item.type.icon} color={item.type.color} name={item.type.name} size={26} />
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="font-semibold">{item.type.name}</span>
          {phases.length > 0 && (
            <span className="text-[13px] text-muted [overflow-wrap:anywhere]">{phases.join(" → ")}</span>
          )}
        </span>
        <span className="flex flex-none flex-col items-end text-[13px] text-muted">
          {more > 1 && <span>{t("elementPanel.home.variants", { count: more })}</span>}
          {draft && <span className="text-flag">{t("elementPanel.home.draft")}</span>}
        </span>
      </Link>
    </li>
  );
}

/** Chi non configura i processi non trova un errore: legge a chi serve la pagina. */
export function PanelError({ error }: { error: unknown }) {
  const t = useT();
  if (error instanceof ApiError && error.status === 403)
    return <p className="m-0 text-muted">{t("elementPanel.home.denied")}</p>;
  return <ErrorNote error={error} />;
}

/** Il processo di tutti; quelli con una condizione sono i casi particolari. */
export function mainProcess(x: ElementEntry) {
  const ordered = [...x.processes].sort((a, b) => a.priority - b.priority);
  return ordered.find((p) => !p.applies_when) ?? ordered[0];
}
