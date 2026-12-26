// Gli asset logici con la loro composizione: ciò che le richieste citano.
import { EntitySelect, Select } from "../../components/select";
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type Asset } from "../../api";
import { CatalogId } from "./catalogId";
import { Criticality, ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { tr } from "../../i18n/core";

export function Assets({ canWrite }: { canWrite: boolean }) {
  const qc = useQueryClient();
  const assets = useQuery({ queryKey: ["assets"], queryFn: api.assets });
  const [name, setName] = useState("");
  const [kind, setKind] = useState("product");
  const create = useSingleSubmission({
    mutationFn: () => api.createAsset({ name, kind }),
    onSuccess: () => {
      setName("");
      qc.invalidateQueries({ queryKey: ["assets"] });
    },
  });
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("governance.architecture.a_logical_asset_and_that")}</p>
      {canWrite && (
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <label className="flex min-w-0 flex-[1_1_280px] flex-col gap-1">
            <span className="label">{tr("governance.architecture.new_logical_asset")}</span>
            <input
              className="field"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={tr("governance.architecture.ex_private_area")}
            />
          </label>
          <label className="flex w-40 flex-col gap-1">
            <span className="label">{tr("governance.compliance.tipo")}</span>
            <Select className="field" value={kind} onChange={(e) => setKind(e.target.value)}>
              {Object.entries(KINDS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </Select>
          </label>
          <button className="btn btn-primary" disabled={create.isPending}>
            {tr("governance.compliance.add")}
          </button>
        </form>
      )}
      <ErrorNote error={create.error ?? assets.error} />
      {assets.data?.items.length === 0 && (
        <p className="text-muted">{tr("governance.architecture.no_logical_asset_add_one")}</p>
      )}
      {assets.data?.items.map((a) => (
        <AssetBlock key={a.id} asset={a} canWrite={canWrite} />
      ))}
    </>
  );
}

const KINDS: Record<string, string> = {
  get product() {
    return tr("governance.architecture.prodotto");
  },
  get service() {
    return tr("governance.architecture.servizio");
  },
  get channel() {
    return tr("governance.architecture.canale");
  },
  get capability() {
    return tr("governance.architecture.capacita");
  },
  get other() {
    return tr("governance.architecture.altro");
  },
};

function AssetBlock({ asset, canWrite }: { asset: Asset; canWrite: boolean }) {
  const qc = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [appId, setAppId] = useState("");
  const [rel, setRel] = useState("composed_of");
  const done = () => {
    qc.invalidateQueries({ queryKey: ["assets"] });
    qc.invalidateQueries({ queryKey: ["applications"] });
  };
  const add = useSingleSubmission({
    mutationFn: () => api.addComponent(asset.id, appId, rel),
    onSuccess: () => {
      setAppId("");
      done();
    },
  });
  const remove = useMutation({ mutationFn: (app: string) => api.removeComponent(asset.id, app), onSuccess: done });
  // Il tipo si cambia dove si legge: prodotto, servizio, canale...
  const setKind = useMutation({ mutationFn: (kind: string) => api.setAssetKind(asset.id, kind), onSuccess: done });
  const linked = new Set(asset.components.map((c) => c.application_id));
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={
          <span className="flex items-center gap-3 text-[12px] text-muted">
            <span className="font-mono">{asset.key}</span>
            {canWrite ? (
              <Select
                aria-label={tr("governance.compliance.tipo")}
                className="field touch-44 !w-auto !py-0.5 text-[12px]"
                value={asset.kind}
                disabled={setKind.isPending}
                onChange={(e) => setKind.mutate(e.target.value)}
              >
                {Object.entries(KINDS).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            ) : (
              <span>{KINDS[asset.kind] ?? asset.kind}</span>
            )}
            {asset.state !== "Attivo" && <span className="text-flag">{asset.state}</span>}
            {canWrite && !adding && (
              <button className="text-accent underline" onClick={() => setAdding(true)}>
                {tr("governance.architecture.link_application")}
              </button>
            )}
          </span>
        }
      >
        {asset.name}
      </SectionTitle>
      {asset.components.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{tr("governance.riskdetail.no_application_linked")}</p>
      )}
      {asset.components.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse">
            <tbody>
              {asset.components.map((c) => (
                <tr key={c.application_id} className="border-b border-hair">
                  <td className="w-32 py-1.5 pr-3 font-mono text-[12px] text-accent">
                    <Link to="/e/$key" params={{ key: c.code ?? c.key }} className="no-underline">
                      <CatalogId code={c.code} itemKey={c.key} />
                    </Link>
                  </td>
                  <td className="px-3 py-1.5 font-medium">{c.name}</td>
                  <td className="px-3 py-1.5 text-[12.5px] text-muted">
                    {c.relation === "uses"
                      ? tr("governance.architecture.usa")
                      : tr("governance.architecture.made_up_of")}
                  </td>
                  <td className="px-3 py-1.5">
                    {c.team ?? <span className="text-flag">{tr("governance.vulnerabilities.no_team")}</span>}
                  </td>
                  <td className="px-3 py-1.5">
                    <Criticality value={c.criticality} />
                  </td>
                  <td className="py-1.5 pl-3 text-right">
                    {canWrite && (
                      <button
                        className="text-[12px] text-muted underline hover:text-danger"
                        disabled={remove.isPending}
                        onClick={() => remove.mutate(c.application_id)}
                      >
                        {tr("governance.riskui.unlink")}
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <EntitySelect
            kind="application"
            aria-label={tr("governance.requirements.applicazione")}
            className="field max-w-sm"
            required
            noneLabel={tr("governance.riskdetail.choose_an_application")}
            filter={(o) => !linked.has(o.value)}
            value={appId}
            onChange={setAppId}
          />
          <Select
            aria-label={tr("governance.architecture.relazione")}
            className="field w-40"
            value={rel}
            onChange={(e) => setRel(e.target.value)}
          >
            <option value="composed_of">{tr("governance.architecture.made_up_of")}</option>
            <option value="uses">{tr("governance.architecture.usa")}</option>
          </Select>
          <button className="btn btn-primary" disabled={add.isPending}>
            {tr("governance.riskdetail.collega")}
          </button>
          <button type="button" className="btn" onClick={() => setAdding(false)}>
            {tr("governance.compliance.close")}
          </button>
        </form>
      )}
      <ErrorNote error={add.error ?? remove.error ?? setKind.error} />
    </section>
  );
}
