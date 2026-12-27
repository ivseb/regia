// Gli asset logici: ciò che l'azienda conosce e cita nelle richieste. Di ognuno che cos'è, chi ne risponde e le
// applicazioni che lo compongono; la composizione si cambia nella sua pagina (AssetComposition.tsx).
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Asset } from "../../api";
import { canReadMap, eaApi } from "../../api/eaApi";
import { Select } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { ASSET_KINDS, assetKindName } from "./assetKinds";
import { membership } from "./landscapeModel";

export function Assets({ canWrite }: { canWrite: boolean }) {
  const t = useT();
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets });
  const items = assets.data?.items ?? [];
  // In quanti asset sta ogni applicazione: quelle in più di uno si dicono in comune.
  const uses = new Map<string, number>();
  for (const a of items)
    for (const c of a.components) uses.set(c.application_id, (uses.get(c.application_id) ?? 0) + 1);
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <p className="m-0 max-w-3xl text-muted">{t("ea.catalog.assets.why")}</p>
        {canWrite && <NewAsset />}
      </div>
      <ErrorNote error={assets.error} />
      {assets.data?.items.length === 0 && (
        <p className="m-0 text-muted">{t("governance.architecture.no_logical_asset_add_one")}</p>
      )}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" data-testid="asset-list">
          {items.map((a) => (
            <AssetRow key={a.id} asset={a} uses={uses} />
          ))}
        </ul>
      )}
      <WithoutAsset />
    </>
  );
}

function AssetRow({ asset, uses }: { asset: Asset; uses: Map<string, number> }) {
  const t = useT();
  const critical = asset.components.filter((c) => c.criticality === "critical").length;
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-4 first:pt-0">
      <div className="flex flex-wrap items-baseline gap-x-3">
        <Link
          to="/e/$key"
          params={{ key: asset.key }}
          className="touch-44 inline-flex items-center text-[18px] font-bold text-accent no-underline hover:underline"
        >
          {asset.name}
        </Link>
        <span className="text-[12.5px] text-muted">{assetKindName(asset.kind)}</span>
        {asset.state !== "Attivo" && <span className="text-[12.5px] text-flag">{asset.state}</span>}
      </div>
      <p className={`m-0 max-w-3xl ${asset.description ? "" : "text-muted"}`}>
        {asset.description || t("ea.catalog.assets.noDescription")}
      </p>
      <p className="m-0 text-[12.5px] text-muted">
        {asset.answers ? (
          t("ea.catalog.assets.answers", { name: asset.answers })
        ) : (
          <span className="text-flag">{t("ea.catalog.assets.nobody")}</span>
        )}
        {" · "}
        {asset.components.length
          ? t("ea.catalog.count", { count: asset.components.length })
          : t("ea.catalog.assets.empty")}
        {critical > 0 && `, ${t("ea.catalog.assets.critical", { count: critical })}`}
      </p>
      {asset.components.length > 0 && (
        <p className="m-0 text-[13.5px]">
          {asset.components.map((c, i) => (
            <span key={c.application_id + c.relation}>
              {i > 0 && <span className="text-muted"> · </span>}
              <Link to="/e/$key" params={{ key: c.key }} className="text-accent no-underline hover:underline">
                {c.name}
              </Link>
              {(uses.get(c.application_id) ?? 0) > 1 && (
                <span className="text-[12.5px] text-muted"> ({t("ea.catalog.assets.shared")})</span>
              )}
            </span>
          ))}
        </p>
      )}
    </li>
  );
}

/** Chi non è ancora in nessun asset, per chi legge tutto il catalogo. */
function WithoutAsset() {
  const t = useT();
  const all = canReadMap(useMe().data?.active_tenant?.permissions ?? []);
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000, enabled: all });
  if (!graph.data) return null;
  const members = membership(graph.data);
  const alone = graph.data.nodes.filter(
    (n) => n.type === "application" && n.state_category !== "done" && !members.has(n.id),
  );
  if (alone.length === 0) return null;
  return (
    <p className="m-0 text-[13.5px]" data-testid="without-asset">
      <span className="text-muted">{t("ea.catalog.assets.without")}</span>{" "}
      {alone.map((n, i) => (
        <span key={n.id}>
          {i > 0 && ", "}
          <Link to="/e/$key" params={{ key: n.key }} className="text-accent no-underline hover:underline">
            {n.name}
          </Link>
        </span>
      ))}
    </p>
  );
}

function NewAsset() {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [kind, setKind] = useState("product");
  const [description, setDescription] = useState("");
  const unit = useOwnerUnit();
  const create = useSingleSubmission({
    mutationFn: () => api.createAsset({ name, kind, description, owner_unit_id: unit.unitId }),
    onSuccess: async (made) => {
      qc.invalidateQueries({ queryKey: ["assets"] });
      qc.invalidateQueries({ queryKey: ["ea"] });
      // Un asset serve quando ha le sue applicazioni: si va dove si aggiungono.
      nav({ to: "/e/$key", params: { key: made.id }, search: { tab: "details" } });
    },
  });
  if (!open)
    return (
      <button className="btn btn-primary shrink-0" onClick={() => setOpen(true)}>
        {t("ea.catalog.assets.new")}
      </button>
    );
  return (
    <form
      className="flex w-full flex-wrap items-end gap-3 border-l-2 border-accent pl-4"
      aria-label={t("ea.catalog.assets.new")}
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
        <span className="label">{t("governance.architecture.new_logical_asset")}</span>
        <input
          className="field"
          required
          autoFocus
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={t("governance.architecture.ex_private_area")}
        />
      </label>
      <label className="flex w-40 flex-col gap-1">
        <span className="label">{t("governance.compliance.tipo")}</span>
        <Select className="field" value={kind} onChange={(e) => setKind(e.target.value)}>
          {ASSET_KINDS.map((k) => (
            <option key={k} value={k}>
              {assetKindName(k)}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex min-w-0 flex-[2_1_300px] flex-col gap-1">
        <span className="label">{t("ea.catalog.assets.what")}</span>
        <input className="field" value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      <OwnerUnitField unit={unit} className="basis-full max-w-[640px]" />
      <button className="btn btn-primary" disabled={create.isPending}>
        {t("governance.compliance.add")}
      </button>
      <button type="button" className="btn" onClick={() => setOpen(false)}>
        {t("governance.compliance.close")}
      </button>
      <ErrorNote error={create.error} />
    </form>
  );
}
