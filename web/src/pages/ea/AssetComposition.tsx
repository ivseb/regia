// Nella pagina di un asset logico: il tipo, le applicazioni che lo compongono e ciò di cui hanno bisogno fuori da qui.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Asset } from "../../api";
import { canReadMap, canWriteEA, eaApi, type Graph, type LandscapeApp } from "../../api/eaApi";
import { EntitySelect, Select } from "../../components/select";
import { Criticality, ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { ASSET_KINDS, assetKindName } from "./assetKinds";
import { adjacency } from "./graphModel";
import { membership } from "./landscapeModel";

type Component = Asset["components"][number];

export function AssetComposition({ id }: { id: string }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  const all = canReadMap(perms);
  const qc = useQueryClient();
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets });
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000, enabled: all });
  const about = useQuery({ queryKey: ["ea", "landscape"], queryFn: eaApi.landscape, staleTime: 30_000, enabled: all });
  const [adding, setAdding] = useState(false);
  const done = () => {
    for (const key of ["assets", "applications", "ea", "element"]) qc.invalidateQueries({ queryKey: [key] });
  };
  const remove = useMutation({ mutationFn: (app: string) => api.removeComponent(id, app), onSuccess: done });
  const change = useMutation({
    mutationFn: (v: { kind?: string; owner_unit_id?: string }) => api.updateAsset(id, v),
    onSuccess: done,
  });
  const asset = assets.data?.items.find((a) => a.id === id);
  if (!asset) return <ErrorNote error={assets.error} />;
  const info = new Map(about.data?.items.map((a) => [a.id, a]));
  const elsewhere = othersOf(graph.data, id);
  const needs = needsOf(graph.data, asset);
  return (
    <section className="flex min-w-0 flex-col gap-2" data-testid="asset-composition">
      <SectionTitle
        aside={
          <span className="flex flex-wrap items-center gap-3 text-[12.5px]">
            {/* Il tipo si cambia dove si legge: prodotto, servizio, canale… */}
            {canWrite ? (
              <Select
                aria-label={t("governance.compliance.tipo")}
                className="field touch-44 !w-auto !py-0.5 text-[12.5px]"
                value={asset.kind}
                disabled={change.isPending}
                onChange={(e) => change.mutate({ kind: e.target.value })}
              >
                {ASSET_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {assetKindName(k)}
                  </option>
                ))}
              </Select>
            ) : (
              <span className="text-muted">{assetKindName(asset.kind)}</span>
            )}
            {all && (
              <Link to="/architecture/map" search={{ node: asset.key }} className="text-accent underline">
                {t("ea.catalog.assets.onMap")}
              </Link>
            )}
          </span>
        }
      >
        {t("ea.catalog.assets.composed")}
      </SectionTitle>
      <Answers
        asset={asset}
        canWrite={canWrite}
        busy={change.isPending}
        onPick={(unit) => change.mutate({ owner_unit_id: unit })}
      />
      {asset.components.length === 0 && <p className="m-0 text-muted">{t("ea.catalog.assets.empty")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {asset.components.map((c) => (
          <ComponentRow
            key={c.application_id + c.relation}
            c={c}
            info={info.get(c.application_id)}
            shared={elsewhere.get(c.application_id)}
            onRemove={canWrite ? () => remove.mutate(c.application_id) : undefined}
            busy={remove.isPending}
          />
        ))}
      </ul>
      {needs.length > 0 && (
        <p className="m-0 text-[13.5px]" data-testid="asset-needs">
          <span className="text-muted">{t("ea.catalog.assets.needs")}</span>{" "}
          {needs.map((n, i) => (
            <span key={n.id}>
              {i > 0 && ", "}
              <Link to="/e/$key" params={{ key: n.key }} className="text-accent no-underline hover:underline">
                {n.name}
              </Link>
            </span>
          ))}
        </p>
      )}
      {canWrite &&
        (adding ? (
          <AddApplication asset={asset} onDone={done} onClose={() => setAdding(false)} />
        ) : (
          <button className="btn self-start" onClick={() => setAdding(true)}>
            {t("ea.catalog.assets.addApp")}
          </button>
        ))}
      <ErrorNote error={remove.error ?? change.error} />
    </section>
  );
}

/** Chi ne risponde: l'unità si sceglie qui; una persona con un ruolo sull'asset, se c'è, viene prima. */
function Answers({
  asset,
  canWrite,
  busy,
  onPick,
}: {
  asset: Asset;
  canWrite: boolean;
  busy: boolean;
  onPick: (unit: string) => void;
}) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  if (editing)
    return (
      <div className="flex flex-wrap items-center gap-2">
        <EntitySelect
          kind="branch"
          className="field max-w-sm"
          aria-label={t("ea.catalog.assets.ownerLabel", { name: asset.name })}
          noneLabel={t("ea.catalog.assets.nobody")}
          value={asset.owner_unit_id ?? ""}
          hints={asset.owner_unit_id && asset.owner_unit ? { [asset.owner_unit_id]: asset.owner_unit } : undefined}
          onChange={(unit) => (onPick(unit), setEditing(false))}
        />
        <button className="btn" onClick={() => setEditing(false)}>
          {t("governance.compliance.close")}
        </button>
      </div>
    );
  return (
    <p className="m-0" data-testid="asset-answers">
      {asset.answers ? (
        t("ea.catalog.assets.answers", { name: asset.answers })
      ) : (
        <span className="text-flag">{t("ea.catalog.assets.nobody")}</span>
      )}{" "}
      {canWrite && (
        <button className="text-[12.5px] text-accent underline" disabled={busy} onClick={() => setEditing(true)}>
          {t("ea.sections.edit")}
        </button>
      )}
    </p>
  );
}

function ComponentRow({
  c,
  info,
  shared,
  onRemove,
  busy,
}: {
  c: Component;
  info?: LandscapeApp;
  shared?: string[];
  onRemove?: () => void;
  busy: boolean;
}) {
  const t = useT();
  const notes = [
    c.relation === "uses" ? t("ea.catalog.assets.usedOnly") : "",
    shared?.length ? t("ea.catalog.assets.sharedWith", { names: shared.join(", ") }) : "",
  ].filter(Boolean);
  return (
    <li className="grid grid-cols-1 items-baseline gap-x-5 gap-y-0.5 border-b border-hair py-2.5 md:grid-cols-[minmax(0,1.1fr)_minmax(0,1.9fr)_minmax(0,1fr)_auto_auto]">
      <span className="min-w-0">
        <Link
          to="/e/$key"
          params={{ key: c.key }}
          className="font-semibold text-accent no-underline hover:underline [overflow-wrap:anywhere]"
        >
          {c.name}
        </Link>
        {notes.length > 0 && <span className="block text-[12.5px] text-muted">{notes.join(" · ")}</span>}
      </span>
      <span className="line-clamp-2 min-w-0 text-[13.5px]">{info?.summary || c.team || ""}</span>
      <span className="min-w-0 text-[12.5px] text-muted">
        {info &&
          (info.technologies.map((x) => `${x.name} ${x.version}`.trim()).join(", ") || t("ea.catalog.assets.noTech"))}
      </span>
      <Criticality value={c.criticality} />
      {onRemove && (
        <button
          className="justify-self-start text-[12.5px] text-muted underline hover:text-danger"
          disabled={busy}
          onClick={onRemove}
        >
          {t("governance.riskui.unlink")}
        </button>
      )}
    </li>
  );
}

function AddApplication({ asset, onDone, onClose }: { asset: Asset; onDone: () => void; onClose: () => void }) {
  const t = useT();
  const [app, setApp] = useState("");
  const [relation, setRelation] = useState("composed_of");
  const linked = new Set(asset.components.map((c) => c.application_id));
  const add = useSingleSubmission({
    mutationFn: () => api.addComponent(asset.id, app, relation),
    onSuccess: () => {
      setApp("");
      onDone();
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <EntitySelect
        kind="application"
        aria-label={t("governance.requirements.applicazione")}
        className="field max-w-sm"
        required
        noneLabel={t("governance.riskdetail.choose_an_application")}
        filter={(o) => !linked.has(o.value)}
        value={app}
        onChange={setApp}
      />
      <Select
        aria-label={t("governance.architecture.relazione")}
        className="field w-40"
        value={relation}
        onChange={(e) => setRelation(e.target.value)}
      >
        <option value="composed_of">{t("governance.architecture.made_up_of")}</option>
        <option value="uses">{t("governance.architecture.usa")}</option>
      </Select>
      <button className="btn btn-primary" disabled={add.isPending || !app}>
        {t("governance.riskdetail.collega")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {t("governance.compliance.close")}
      </button>
      <ErrorNote error={add.error} />
    </form>
  );
}

/** Gli altri asset in cui sta ogni applicazione. */
function othersOf(graph: Graph | undefined, asset: string): Map<string, string[]> {
  if (!graph) return new Map();
  const names = new Map(graph.nodes.map((n) => [n.id, n.name]));
  return new Map(
    [...membership(graph)].map(([app, list]) => [
      app,
      list.filter((m) => m.id !== asset).map((m) => names.get(m.id) ?? ""),
    ]),
  );
}

/** Le applicazioni di cui quelle dell'asset hanno bisogno e che stanno altrove. */
function needsOf(graph: Graph | undefined, asset: Asset) {
  if (!graph) return [];
  const inside = new Set(asset.components.map((c) => c.application_id));
  const dependency = new Set(graph.edge_types.filter((x) => x.category === "dependency").map((x) => x.key));
  const { dependencies } = adjacency(
    graph.edges.filter((e) => dependency.has(e.type)),
    graph.edge_types,
  );
  const out = new Set([...inside].flatMap((id) => dependencies.get(id) ?? []).filter((id) => !inside.has(id)));
  return graph.nodes.filter((n) => n.type === "application" && out.has(n.id));
}
