// Ciò che la mappa dice dell'elemento scelto: di un'applicazione che cosa fa, con che cosa gira, chi ne risponde e con
// chi parla; di un asset logico le applicazioni che lo compongono; di un servizio esterno chi lo usa.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { eaApi, type Graph, type GraphNode, type LandscapeApp } from "../../api/eaApi";
import { Criticality, date } from "../../components/ui";
import { tr, type Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { dataText } from "./ApplicationData";
import { CatalogId } from "./catalogId";
import { daysTo } from "./canvas";
import type { Adjacency } from "./graphModel";
import { ImpactList } from "./ImpactList";
import { externalId, type MapExternal, type Membership } from "./landscapeModel";
import { answersText } from "./landscapeTone";

export type PanelProps = {
  id: string;
  graph: Graph;
  byID: Map<string, GraphNode>;
  info: Map<string, LandscapeApp>;
  members: Membership;
  externals: MapExternal[];
  adj: Adjacency;
  /** Chi risente del fermo; null finché non lo si chiede. */
  hit: Map<string, number> | null;
  onTrace: (on: boolean) => void;
  onPick: (id: string) => void;
  onClose: () => void;
};

const Row = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="flex flex-col gap-0.5">
    <dt className="text-[12px] text-muted">{label}</dt>
    <dd className="m-0 break-words">{children}</dd>
  </div>
);

function Names({
  items,
  onPick,
}: {
  items: { id: string; name: string; note?: string }[];
  onPick: (id: string) => void;
}) {
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((x) => (
        <li key={`${x.id}${x.note ?? ""}`} className="border-b border-hair py-1.5">
          {x.note && <span className="text-[12px] text-muted">{x.note} </span>}
          <button className="text-left text-accent hover:underline" onClick={() => onPick(x.id)}>
            {x.name}
          </button>
        </li>
      ))}
    </ul>
  );
}

export function LandscapePanel(p: PanelProps) {
  const t = useT();
  const node = p.byID.get(p.id);
  const external = p.externals.find((e) => externalId(e.id) === p.id);
  const name = external?.name ?? node?.name ?? "";
  const kind = external ? t("ea.landscape.kind.external") : (node?.type_name ?? "");
  const actions = (
    <div className="flex flex-wrap gap-2">
      <button className={`btn ${p.hit ? "" : "btn-primary"}`} aria-pressed={!!p.hit} onClick={() => p.onTrace(!p.hit)}>
        {p.hit ? t("ea.landscape.traceOff") : t("ea.landscape.trace")}
      </button>
      {external ? (
        <Link to="/external-services/$id" params={{ id: external.id }} className="btn no-underline">
          {t("ea.landscape.open")}
        </Link>
      ) : (
        node && (
          <Link to="/e/$key" params={{ key: node.key }} className="btn no-underline">
            {t("ea.landscape.open")}
          </Link>
        )
      )}
    </div>
  );
  return (
    <aside
      aria-label={name}
      data-testid="map-panel"
      className="flex min-w-0 flex-col gap-4 border-t border-hair px-4 py-4 text-[13.5px] md:px-7 lg:w-[380px] lg:shrink-0 lg:overflow-y-auto lg:border-t-0 lg:border-l lg:px-5"
    >
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <p className="m-0 text-[12px] text-muted">{kind}</p>
          <h2 className="m-0 text-[20px] leading-tight font-bold break-words">{name}</h2>
        </div>
        <button className="btn px-2 py-0.5" aria-label={t("ea.map.closeSelection")} onClick={p.onClose}>
          ×
        </button>
      </div>
      {external && <ExternalFacts {...p} external={external} />}
      {node?.type === "application" && <ApplicationFacts {...p} node={node} actions={actions} />}
      {node?.type === "logical_asset" && <AssetFacts {...p} node={node} />}
      {node?.type !== "application" && actions}
      {p.hit && (
        <ImpactList
          title={t("ea.landscape.affected")}
          hint={t("ea.landscape.affectedHint")}
          levels={p.hit}
          next={p.adj.dependencies}
          byID={p.byID}
          onPick={p.onPick}
          csv={node ? eaApi.impactCsvUrl(node.key || node.id, "dependents") : undefined}
        />
      )}
    </aside>
  );
}

function ApplicationFacts({
  node,
  graph,
  byID,
  info,
  members,
  externals,
  onPick,
  actions,
}: PanelProps & { node: GraphNode; actions: ReactNode }) {
  const t = useT();
  const about = info.get(node.id);
  const who = answersText(node, about);
  const nobody = who === t("ea.landscape.owner.missing");
  const assets = (members.get(node.id) ?? []).map((m) => byID.get(m.id)).filter((n) => !!n);
  const verbs = new Map(graph.edge_types.filter((x) => x.category === "dependency").map((x) => [x.key, x]));
  const talks = graph.edges.flatMap((e) => {
    const verb = verbs.get(e.type);
    if (!verb || (e.source !== node.id && e.target !== node.id)) return [];
    const out = e.source === node.id;
    const other = byID.get(out ? e.target : e.source);
    return other ? [{ id: other.id, name: other.name, note: out ? verb.inward_name : verb.outward_name }] : [];
  });
  const uses = externals.filter((x) => x.applications.includes(node.id));
  return (
    <>
      <p className="m-0 text-[12px]">
        <CatalogId code={node.code} itemKey={node.key} />
      </p>
      {about?.joined && <p className="m-0 text-flag">{t("ea.landscape.joined")}</p>}
      <p className={`m-0 ${about?.summary ? "" : "text-muted"}`}>{about?.summary || t("ea.landscape.noSummary")}</p>
      {actions}
      <dl className="m-0 flex flex-col gap-3">
        <Row label={t("ea.landscape.tech")}>
          {about?.technologies.length ? (
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
              {about.technologies.map((x) => (
                <li key={x.name + x.version}>
                  {x.name} {x.version} <SupportNote ends={x.ends} />
                </li>
              ))}
            </ul>
          ) : (
            <span className="text-muted">{t("ea.landscape.noTech")}</span>
          )}
        </Row>
        <Row label={t("ea.landscape.answers")}>
          <span className={nobody ? "text-flag" : ""}>{who}</span>
          {node.team && !who.includes(node.team) && <span className="text-muted"> · {node.team}</span>}
        </Row>
        <Row label={t("ea.map.criticality")}>
          <Criticality value={node.criticality ?? null} critical={node.dora} wrap />
        </Row>
        {about?.data_classification && <Row label={t("summary.app.data")}>{dataText(about)}</Row>}
        {about?.exposure && (
          <Row label={t("ea.landscape.reached")}>{tr(`ea.landscape.exposure.${about.exposure}` as Key)}</Row>
        )}
        {assets.length > 0 && (
          <Row label={t("ea.landscape.partOf")}>
            <Names items={assets} onPick={onPick} />
          </Row>
        )}
        {(talks.length > 0 || uses.length > 0) && (
          <Row label={t("ea.landscape.talks")}>
            <Names
              items={[
                ...talks,
                ...uses.map((x) => ({ id: externalId(x.id), name: x.name, note: t("ea.landscape.usesExternal") })),
              ]}
              onPick={onPick}
            />
          </Row>
        )}
      </dl>
    </>
  );
}

function SupportNote({ ends }: { ends: string }) {
  const t = useT();
  const left = daysTo(ends);
  if (left === null) return null;
  return (
    <span className={left < 0 ? "font-semibold text-danger" : left <= 180 ? "font-semibold text-flag" : "text-muted"}>
      {t(left < 0 ? "ea.landscape.supportEnded" : "ea.landscape.supportUntil", { day: date(ends) })}
    </span>
  );
}

function AssetFacts({ node, byID, members, onPick }: PanelProps & { node: GraphNode }) {
  const t = useT();
  const apps = [...members.entries()]
    .filter(([, list]) => list.some((m) => m.id === node.id))
    .map(([id, list]) => ({ node: byID.get(id), shared: list.length > 1 }))
    .filter((x): x is { node: GraphNode; shared: boolean } => !!x.node)
    .sort((a, b) => a.node.name.localeCompare(b.node.name));
  if (apps.length === 0) return <p className="m-0 text-muted">{t("ea.landscape.assetEmpty")}</p>;
  return (
    <section className="flex flex-col gap-1">
      <h3 className="m-0 text-[12px] font-normal text-muted">{t("ea.landscape.assetApps", { count: apps.length })}</h3>
      <ul className="m-0 flex list-none flex-col p-0">
        {apps.map((a) => (
          <li key={a.node.id} className="border-b border-hair py-1.5">
            <button className="text-left text-accent hover:underline" onClick={() => onPick(a.node.id)}>
              {a.node.name}
            </button>
            {a.shared && <span className="text-[12px] text-muted"> · {t("ea.landscape.sharedNote")}</span>}
          </li>
        ))}
      </ul>
    </section>
  );
}

function ExternalFacts({ external, byID, onPick }: PanelProps & { external: MapExternal }) {
  const t = useT();
  const apps = external.applications.map((id) => byID.get(id)).filter((n) => !!n);
  return (
    <section className="flex flex-col gap-1">
      <h3 className="m-0 text-[12px] font-normal text-muted">
        {t("ea.landscape.externalUsers", { count: apps.length })}
      </h3>
      <Names items={apps} onPick={onPick} />
    </section>
  );
}
