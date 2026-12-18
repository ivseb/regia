// «Pianifica un rilascio» di un asset (internal/modules/devsecops/assetplans.go): le sue applicazioni con un solo
// change e una sola data. Regia le elenca con la versione che gira e quella pronta, già spuntate; le altre si
// aggiungono o restano fuori. Lo stesso modulo modifica un rilascio già pianificato.
import { useState, type FormEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { rilasciApi, type AssetReleaseForm, type AssetReleaseRow } from "../../releasesApi";
import { ErrorNote, Loading } from "../../ui";
import { EntitySelect, Select } from "../../select";
import { Mono } from "./parts";
import { ChangeField } from "./ChangeField";
import { nomeAmbiente } from "../../environments";

const campo = "flex min-w-0 flex-col gap-1";
const chiave = (r: AssetReleaseRow) => r.service_id || r.application_id;
const nome = (r: AssetReleaseRow) => r.service || r.name;

export function FormAsset({
  environments,
  asset,
  id,
  onClose,
}: {
  environments: string[];
  asset?: string;
  id?: string;
  onClose: () => void;
}) {
  const [scelto, setScelto] = useState(asset ?? "");
  const [env, setEnv] = useState("");
  const q = useQuery({
    queryKey: ["releases", "asset-form", id ?? scelto, env],
    queryFn: () => rilasciApi.assetForm(id ? { id } : { asset: scelto, environment: env }),
    enabled: !!(id || scelto),
    gcTime: 0,
  });
  const f = q.data;
  return (
    <>
      <p className="m-0 max-w-[75ch] text-[13.5px] text-muted">{tr("pannelli.ril.asset.aiuto")}</p>
      {!id && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className={campo}>
            <span className="label">{tr("pannelli.ril.asset.asset")}</span>
            <EntitySelect
              kind="element"
              types={["logical_asset"]}
              memory="rilascio-asset"
              value={scelto}
              onChange={setScelto}
              hints={f ? { [scelto]: f.asset.title } : undefined}
              placeholder={tr("pannelli.ril.asset.cerca")}
            />
          </label>
          <label className={campo}>
            <span className="label">{tr("ondata.rilasci.piano.ambiente")}</span>
            <Select className="field" value={env || f?.environment || ""} onChange={(e) => setEnv(e.target.value)}>
              {!f && <option value="">{tr("ondata.rilasci.piano.ambiente_produzione")}</option>}
              {f && !environments.some((e) => e.toLowerCase() === f.environment) && (
                <option value={f.environment}>{f.environment}</option>
              )}
              {environments.map((e) => (
                <option key={e} value={e.toLowerCase()}>
                  {e}
                </option>
              ))}
            </Select>
          </label>
        </div>
      )}
      <ErrorNote error={q.error} />
      {q.isLoading && <Loading rows={3} />}
      {f && f.rows.length === 0 && <p className="m-0 text-muted">{tr("pannelli.ril.asset.vuoto")}</p>}
      {f && f.rows.length > 0 && <Voci key={`${f.id}|${f.asset.key}|${f.environment}`} f={f} onClose={onClose} />}
      {!(f && f.rows.length > 0) && (
        <button type="button" className="btn self-start" onClick={onClose}>
          {tr("selettori.annulla")}
        </button>
      )}
    </>
  );
}

function Voci({ f, onClose }: { f: AssetReleaseForm; onClose: () => void }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const nuovo = !f.id;
  // Di partenza escono quelle con una versione pronta; se non ce n'è nessuna, tutte, e si scrivono le versioni.
  const qualcuna = f.rows.some((r) => !r.shared && r.proposed);
  const [esce, setEsce] = useState<Record<string, boolean>>(() =>
    Object.fromEntries(f.rows.map((r) => [chiave(r), nuovo ? !r.shared && (!!r.proposed || !qualcuna) : !!r.status])),
  );
  const [versioni, setVersioni] = useState<Record<string, string>>(() =>
    Object.fromEntries(f.rows.map((r) => [chiave(r), r.version || r.proposed])),
  );
  const [change, setChange] = useState("");
  const [request, setRequest] = useState("");
  // In modifica il change si cambia finché nessuna voce è uscita (assetplans.go, changeAssetRelease).
  const [cambia, setCambia] = useState(false);
  const [day, setDay] = useState(f.planned_for ?? "");
  const dentro = f.rows.filter((r) => r.status === "released" || esce[chiave(r)]);
  const fuori = f.rows.length - dentro.length;
  const senza = dentro.filter((r) => r.status !== "released" && !versioni[chiave(r)]?.trim());
  const salva = useMutation({
    mutationFn: () => {
      const items = dentro
        .filter((r) => r.status !== "released")
        .map((r) => ({
          application: r.application_id,
          service: r.service_id || undefined,
          version: versioni[chiave(r)]!.trim(),
        }));
      return nuovo
        ? rilasciApi.planAsset({
            asset: f.asset.key,
            environment: f.environment,
            change: change.trim() || undefined,
            request: request || undefined,
            planned_for: day || undefined,
            items,
          })
        : rilasciApi.updateAsset(f.id, {
            planned_for: day || undefined,
            items,
            reason: tr("pannelli.ril.asset.tolta"),
            change: cambia ? change.trim() || undefined : undefined,
            request: cambia ? request || undefined : undefined,
          });
    },
    onSuccess: (r) => fatto(r.change_id),
  });
  const fatto = (rilascio?: string) => {
    void qc.invalidateQueries({ queryKey: ["releases"] });
    void qc.invalidateQueries({ queryKey: ["pannelli"] });
    void navigate({ to: "/rilasci", search: { rilascio } });
  };
  const pronto =
    dentro.length > 0 &&
    senza.length === 0 &&
    (!nuovo || !!change.trim() || !!request) &&
    (nuovo || !cambia || !!change.trim() || !!request);
  return (
    <form
      className="flex min-w-0 flex-col gap-4"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        if (pronto) salva.mutate();
      }}
    >
      <div className="grid grid-cols-1 items-start gap-3 sm:grid-cols-2">
        {nuovo ? (
          <>
            <div className={campo}>
              <ChangeField value={change} onChange={setChange} />
            </div>
            <label className={campo}>
              <span className="label">{tr("ondata.rilasci.piano.richiesta")}</span>
              <EntitySelect
                kind="element"
                types={["business_request"]}
                memory="change-richiesta"
                value={request}
                onChange={setRequest}
                noneLabel={tr("ondata.rilasci.piano.nessuna")}
                placeholder={tr("selettori.change.cerca")}
              />
            </label>
          </>
        ) : (
          <div className="flex min-w-0 flex-col gap-1.5 self-end pb-2">
            <p className="m-0">
              <b>{f.asset.title}</b>, {tr("pannelli.ril.change")} <Mono>{f.change}</Mono>, {nomeAmbiente(f.environment)}
            </p>
            {f.request && (
              <p className="m-0 text-[13px] text-muted">
                {tr("pannelli.ril.asset.richiesta_attuale", { key: f.request, title: f.request_title })}
              </p>
            )}
            {f.change_locked ? (
              <p className="m-0 text-[12.5px] text-muted" data-testid="change-bloccato">
                {tr("pannelli.ril.asset.change_bloccato")}
              </p>
            ) : (
              !cambia && (
                <button
                  type="button"
                  className="touch-44 self-start text-[12.5px] text-accent underline"
                  onClick={() => setCambia(true)}
                  data-testid="cambia-change-asset"
                >
                  {tr("pannelli.ril.asset.cambia_change")}
                </button>
              )
            )}
          </div>
        )}
        {!nuovo && cambia && !f.change_locked && (
          <div
            className="flex min-w-0 flex-col gap-3 border border-hair p-3 sm:col-span-2"
            data-testid="cambia-change-form"
          >
            <ChangeField value={change} onChange={setChange} />
            <label className={campo}>
              <span className="label">{tr("rilasci.correggi.richiesta")}</span>
              <EntitySelect
                kind="element"
                types={["business_request"]}
                memory="change-richiesta"
                value={request}
                onChange={setRequest}
                noneLabel={tr("ondata.rilasci.piano.nessuna")}
                placeholder={tr("selettori.change.cerca")}
              />
            </label>
            <p className="m-0 text-[12.5px] text-muted">{tr("pannelli.ril.asset.cambia_change_nota")}</p>
            <button
              type="button"
              className="btn touch-44 self-start"
              onClick={() => {
                setCambia(false);
                setChange("");
                setRequest("");
              }}
            >
              {tr("pannelli.ril.asset.cambia_change_no")}
            </button>
          </div>
        )}
        <label className={campo}>
          <span className="label">{tr("ondata.rilasci.piano.data")}</span>
          <input className="field" type="date" value={day} onChange={(e) => setDay(e.target.value)} />
        </label>
        {nuovo && <p className="m-0 self-end pb-1 text-[12.5px] text-muted">{tr("pannelli.ril.asset.change_o")}</p>}
      </div>
      <table className="tab-schede" data-testid="voci-asset">
        <thead>
          <tr>
            <th scope="col" className="w-[44%]">
              {tr("pannelli.ril.asset.col.esce")}
            </th>
            <th scope="col">{tr("pannelli.ril.asset.col.gira")}</th>
            <th scope="col" className="w-[34%]">
              {tr("pannelli.ril.asset.col.versione")}
            </th>
          </tr>
        </thead>
        <tbody>
          {f.rows.map((r) => {
            const k = chiave(r);
            const arrivata = r.status === "released";
            const si = arrivata || !!esce[k];
            return (
              <tr key={k} data-testid="voce-asset">
                <td className="intera">
                  <label className="flex cursor-pointer items-start gap-2.5">
                    <input
                      type="checkbox"
                      checked={si}
                      disabled={arrivata}
                      aria-label={tr("pannelli.ril.asset.esce_di", { name: nome(r) })}
                      onChange={(e) => setEsce((x) => ({ ...x, [k]: e.target.checked }))}
                    />
                    <span className="min-w-0">
                      <b className={si ? "" : "font-normal text-muted"}>{nome(r)}</b>
                      {(r.service || r.shared) && (
                        <span className="block text-[13px] text-muted">
                          {[r.service && r.name, r.shared && tr("pannelli.ril.asset.condivisa")]
                            .filter(Boolean)
                            .join(". ")}
                        </span>
                      )}
                    </span>
                  </label>
                </td>
                <td data-l={tr("pannelli.ril.asset.col.gira")}>
                  {r.running ? (
                    <Mono>{r.running}</Mono>
                  ) : (
                    <span className="text-muted">{tr("pannelli.ril.asset.niente")}</span>
                  )}
                </td>
                <td data-l={tr("pannelli.ril.asset.col.versione")}>
                  {arrivata ? (
                    <div>
                      <Mono>{r.version}</Mono>
                      <span className="block text-[13px] text-ok">{tr("pannelli.ril.asset.arrivata")}</span>
                    </div>
                  ) : si ? (
                    <input
                      className="field w-full font-mono"
                      maxLength={200}
                      value={versioni[k] ?? ""}
                      aria-label={tr("pannelli.ril.asset.versione_di", { name: nome(r) })}
                      onChange={(e) => setVersioni((x) => ({ ...x, [k]: e.target.value }))}
                    />
                  ) : (
                    <span className="text-muted">{tr("pannelli.ril.asset.resta_fuori")}</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <p className="m-0" aria-live="polite" data-testid="conto-asset">
        <b>
          {tr("pannelli.ril.asset.escono", { count: dentro.length })},{" "}
          {tr("pannelli.ril.asset.fuori", { count: fuori })}.
        </b>
        {senza.length > 0 && (
          <span className="block text-flag">
            {tr("pannelli.ril.asset.manca_versione", { names: senza.map(nome).join(", ") })}
          </span>
        )}
      </p>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={!pronto || salva.isPending} data-testid="conferma-asset">
          {tr(nuovo ? "pannelli.ril.asset.pianifica" : "pannelli.ril.asset.salva")}
        </button>
        <button type="button" className="btn" onClick={nuovo ? onClose : () => fatto(f.change_id)}>
          {tr("selettori.annulla")}
        </button>
      </div>
      <ErrorNote error={salva.error} />
      {!nuovo && <AnnullaRilascio id={f.id} onDone={() => fatto()} />}
    </form>
  );
}

function AnnullaRilascio({ id, onDone }: { id: string; onDone: () => void }) {
  const [reason, setReason] = useState("");
  const m = useMutation({ mutationFn: () => rilasciApi.cancelAsset(id, reason.trim()), onSuccess: onDone });
  return (
    <details className="border-t border-hair pt-3">
      <summary className="cursor-pointer text-muted">{tr("pannelli.ril.asset.annulla")}</summary>
      <div className="mt-2 flex flex-wrap items-end gap-2">
        <label className="flex min-w-[220px] flex-1 flex-col gap-1">
          <span className="label">{tr("ondata.rilasci.annulla_motivo")}</span>
          <input className="field" maxLength={1000} value={reason} onChange={(e) => setReason(e.target.value)} />
        </label>
        <button type="button" className="btn" disabled={!reason.trim() || m.isPending} onClick={() => m.mutate()}>
          {tr("pannelli.ril.asset.annulla")}
        </button>
        <p className="m-0 basis-full text-[13px] text-muted">{tr("pannelli.ril.asset.annulla_nota")}</p>
        <div className="basis-full">
          <ErrorNote error={m.error} />
        </div>
      </div>
    </details>
  );
}
