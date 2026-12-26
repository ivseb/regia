// «Con chi parla»: a sinistra chi usa questa applicazione, a destra che cosa usa, servizi esterni compresi. Un
// collegamento si aggiunge e si toglie qui; gli effetti di un fermo si guardano sulla mappa.
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { eaApi, type C4Level, type Profile, type Relation } from "../../../api/eaApi";
import { Collapsible } from "../../../components/Collapsible";
import { ErrorNote, SectionTitle } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { ExternalsOfApplication } from "../../externals/OfApplication";
import { NewDependency, attrLabel } from "../DependenciesPage";
import { RelatedDiagrams } from "../Proposal";

/** Oltre questo numero i collegamenti di un lato si aprono a richiesta. */
const FOLD = 8;

export function Talks({ profile, canWrite }: { profile: Profile; canWrite: boolean }) {
  const t = useT();
  const n = profile.node;
  const [adding, setAdding] = useState(false);
  const qc = useQueryClient();
  const remove = useMutation({
    mutationFn: (id: string) => eaApi.deleteRelation(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ea"] });
      qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  // Asset e funzioni aziendali hanno le loro voci in «Responsabili e importanza»: qui solo chi parla con chi.
  const links = profile.relations.filter((r) => r.category === "dependency");
  const users = links.filter((r) => r.target_id === n.id);
  const used = links.filter((r) => r.source_id === n.id);
  const none = links.length === 0;
  const side = { profile, onRemove: canWrite ? (id: string) => remove.mutate(id) : undefined };
  return (
    <section
      className="@container/talks flex min-w-0 flex-col gap-3"
      aria-label={t("ea.landscape.talks")}
      data-testid="application-talks"
    >
      <SectionTitle
        aside={
          <Link to="/architecture/map" search={{ node: n.key, stop: true }} className="text-[12.5px]">
            {t("ea.application.talks.stop")}
          </Link>
        }
      >
        {t("ea.landscape.talks")}
      </SectionTitle>
      {none ? (
        <p className="m-0 text-muted" data-testid="senza-dipendenze">
          {t("ea.application.talks.none")}
        </p>
      ) : (
        <div className="grid grid-cols-1 items-center gap-3 @2xl/talks:grid-cols-[minmax(0,1fr)_minmax(0,11rem)_minmax(0,1fr)]">
          <Side title={t("ea.application.talks.users")} items={users} inward {...side} />
          <p className="m-0 border-2 border-fg px-3 py-2 text-center font-semibold break-words @max-2xl/talks:hidden">
            {n.name}
          </p>
          <Side title={t("ea.application.talks.uses")} items={used} {...side} />
        </div>
      )}
      <ErrorNote error={remove.error} />
      {canWrite &&
        (adding ? (
          <NewDependency
            types={profile.relation_types.filter((x) => x.category === "dependency")}
            from={n.id}
            onDone={() => setAdding(false)}
          />
        ) : (
          <button className="btn self-start" onClick={() => setAdding(true)}>
            {t("ea.application.talks.add")}
          </button>
        ))}
      <ExternalsOfApplication application={n.key} id={n.id} card />
      <Drawings profile={profile} canWrite={canWrite} />
    </section>
  );
}

function Side({
  title,
  items,
  profile,
  inward,
  onRemove,
}: {
  title: string;
  items: Relation[];
  profile: Profile;
  inward?: boolean;
  onRemove?: (id: string) => void;
}) {
  const t = useT();
  const [all, setAll] = useState(false);
  const types = new Map(profile.relation_types.map((x) => [x.key, x]));
  const shown = all ? items : items.slice(0, FOLD);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <h3 className="label m-0">{title}</h3>
      {items.length === 0 && (
        <p className="m-0 text-muted">{t(inward ? "ea.application.talks.nobody" : "ea.application.talks.nothing")}</p>
      )}
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
        {shown.map((r) => {
          const [key, name] = inward ? [r.source_key, r.source_name] : [r.target_key, r.target_name];
          const type = types.get(r.type);
          // Il soggetto è chi sta nel riquadro: «Portale clienti: chiama le API di», «Archivio: espone API a».
          const verb = (inward ? type?.outward_name : type?.inward_name) ?? r.type_name;
          const facts = (type?.attrs_schema?.fields ?? []).flatMap((f) => {
            const value = attrLabel(f, r.attrs[f.key]);
            // «media» da sola non dice di che cosa: la criticità porta il suo nome.
            return !value ? [] : f.key === "criticality" ? [`${f.name.toLowerCase()} ${value}`] : [value];
          });
          return (
            <li key={r.id} className="flex min-w-0 items-start gap-2 border border-hair px-2.5 py-1.5">
              <span className="flex min-w-0 flex-1 flex-col">
                <Link to="/e/$key" params={{ key }} className="font-semibold break-words no-underline hover:underline">
                  {name}
                </Link>
                <span className="text-[12.5px] text-muted">{[verb, ...facts].join(" · ")}</span>
              </span>
              {onRemove && (
                <button
                  className="text-[12px] text-muted underline hover:text-danger"
                  aria-label={t("ea.application.talks.remove", { name })}
                  onClick={() => onRemove(r.id)}
                >
                  {t("ea.application.remove")}
                </button>
              )}
            </li>
          );
        })}
      </ul>
      {items.length > shown.length && (
        <button className="self-start text-[12.5px] text-accent underline" onClick={() => setAll(true)}>
          {t("summary.more", { count: items.length - shown.length })}
        </button>
      )}
    </div>
  );
}

/** I disegni in cui l'applicazione compare e quelli che si possono generare dai suoi collegamenti. */
function Drawings({ profile, canWrite }: { profile: Profile; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const make = useMutation({
    mutationFn: (level: C4Level) => eaApi.generateC4(profile.node.id, level),
    onSuccess: (d) => {
      qc.invalidateQueries({ queryKey: ["ea", "diagrams"] });
      nav({ to: "/architecture/diagrams/$id", params: { id: d.id } });
    },
  });
  return (
    <>
      <RelatedDiagrams refKey={profile.node.key} />
      {canWrite && (
        <Collapsible title={t("ea.application.talks.draw")}>
          <div className="flex flex-wrap items-center gap-2">
            <button className="btn" disabled={make.isPending} onClick={() => make.mutate("context")}>
              {t("ea.sections.genContext")}
            </button>
            <button className="btn" disabled={make.isPending} onClick={() => make.mutate("container")}>
              {t("ea.sections.genContainer")}
            </button>
            <ErrorNote error={make.error} />
          </div>
        </Collapsible>
      )}
    </>
  );
}
