// «Pianifica un rilascio» di un asset (internal/modules/devsecops/assetplans.go): le sue applicazioni con un solo
// change e una sola data. Regia le elenca con la versione che gira e quella pronta, già spuntate; le altre si
// aggiungono o restano fuori. Lo stesso modulo modifica un rilascio già pianificato.
import { useState, type FormEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { releasesApi, type AssetReleaseForm, type AssetReleaseRow } from "../../releasesApi";
import { ErrorNote, Loading } from "../../ui";
import { EntitySelect, Select } from "../../select";
import { Mono } from "./parts";
import { ChangeField } from "./ChangeField";
import { environmentName } from "../../environments";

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
  const [chosen, setChosenOne] = useState(asset ?? "");
  const [env, setEnv] = useState("");
  const q = useQuery({
    queryKey: ["releases", "asset-form", id ?? chosen, env],
    queryFn: () => releasesApi.assetForm(id ? { id } : { asset: chosen, environment: env }),
    enabled: !!(id || chosen),
    gcTime: 0,
  });
  const f = q.data;
  return (
    <>
      <p className="m-0 max-w-[75ch] text-[13.5px] text-muted">{tr("panels.ril.asset.aiuto")}</p>
      {!id && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className={campo}>
            <span className="label">{tr("panels.ril.asset.asset")}</span>
            <EntitySelect
              kind="element"
              types={["logical_asset"]}
              memory="rilascio-asset"
              value={chosen}
              onChange={setChosenOne}
              hints={f ? { [chosen]: f.asset.title } : undefined}
              placeholder={tr("panels.ril.asset.cerca")}
            />
          </label>
          <label className={campo}>
            <span className="label">{tr("releases.manage.piano.ambiente")}</span>
            <Select className="field" value={env || f?.environment || ""} onChange={(e) => setEnv(e.target.value)}>
              {!f && <option value="">{tr("releases.manage.piano.ambiente_produzione")}</option>}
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
      {f && f.rows.length === 0 && <p className="m-0 text-muted">{tr("panels.ril.asset.vuoto")}</p>}
      {f && f.rows.length > 0 && <Entries key={`${f.id}|${f.asset.key}|${f.environment}`} f={f} onClose={onClose} />}
      {!(f && f.rows.length > 0) && (
        <button type="button" className="btn self-start" onClick={onClose}>
          {tr("selectors.annulla")}
        </button>
      )}
    </>
  );
}

function Entries({ f, onClose }: { f: AssetReleaseForm; onClose: () => void }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const nuovo = !f.id;
  // Di partenza escono quelle con una versione pronta; se non ce n'è nessuna, tutte, e si scrivono le versioni.
  const qualcuna = f.rows.some((r) => !r.shared && r.proposed);
  const [exits, setExit] = useState<Record<string, boolean>>(() =>
    Object.fromEntries(f.rows.map((r) => [chiave(r), nuovo ? !r.shared && (!!r.proposed || !qualcuna) : !!r.status])),
  );
  const [versioni, setVersions] = useState<Record<string, string>>(() =>
    Object.fromEntries(f.rows.map((r) => [chiave(r), r.version || r.proposed])),
  );
  const [change, setChange] = useState("");
  const [request, setRequest] = useState("");
  // In modifica il change si cambia finché nessuna voce è uscita (assetplans.go, changeAssetRelease).
  const [cambia, setCambia] = useState(false);
  const [day, setDay] = useState(f.planned_for ?? "");
  const inside = f.rows.filter((r) => r.status === "released" || exits[chiave(r)]);
  const fuori = f.rows.length - inside.length;
  const senza = inside.filter((r) => r.status !== "released" && !versioni[chiave(r)]?.trim());
  const salva = useMutation({
    mutationFn: () => {
      const items = inside
        .filter((r) => r.status !== "released")
        .map((r) => ({
          application: r.application_id,
          service: r.service_id || undefined,
          version: versioni[chiave(r)]!.trim(),
        }));
      return nuovo
        ? releasesApi.planAsset({
            asset: f.asset.key,
            environment: f.environment,
            change: change.trim() || undefined,
            request: request || undefined,
            planned_for: day || undefined,
            items,
          })
        : releasesApi.updateAsset(f.id, {
            planned_for: day || undefined,
            items,
            reason: tr("panels.ril.asset.tolta"),
            change: cambia ? change.trim() || undefined : undefined,
            request: cambia ? request || undefined : undefined,
          });
    },
    onSuccess: (r) => fatto(r.change_id),
  });
  const fatto = (rilascio?: string) => {
    void qc.invalidateQueries({ queryKey: ["releases"] });
    void qc.invalidateQueries({ queryKey: ["pannelli"] });
    void navigate({ to: "/releases", search: { rilascio } });
  };
  const pronto =
    inside.length > 0 &&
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
              <span className="label">{tr("releases.manage.piano.richiesta")}</span>
              <EntitySelect
                kind="element"
                types={["business_request"]}
                memory="change-richiesta"
                value={request}
                onChange={setRequest}
                noneLabel={tr("releases.manage.piano.nessuna")}
                placeholder={tr("selectors.change.cerca")}
              />
            </label>
          </>
        ) : (
          <div className="flex min-w-0 flex-col gap-1.5 self-end pb-2">
            <p className="m-0">
              <b>{f.asset.title}</b>, {tr("panels.ril.change")} <Mono>{f.change}</Mono>,{" "}
              {environmentName(f.environment)}
            </p>
            {f.request && (
              <p className="m-0 text-[13px] text-muted">
                {tr("panels.ril.asset.richiesta_attuale", { key: f.request, title: f.request_title })}
              </p>
            )}
            {f.change_locked ? (
              <p className="m-0 text-[12.5px] text-muted" data-testid="change-bloccato">
                {tr("panels.ril.asset.change_bloccato")}
              </p>
            ) : (
              !cambia && (
                <button
                  type="button"
                  className="touch-44 self-start text-[12.5px] text-accent underline"
                  onClick={() => setCambia(true)}
                  data-testid="cambia-change-asset"
                >
                  {tr("panels.ril.asset.cambia_change")}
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
              <span className="label">{tr("releases.correggi.richiesta")}</span>
              <EntitySelect
                kind="element"
                types={["business_request"]}
                memory="change-richiesta"
                value={request}
                onChange={setRequest}
                noneLabel={tr("releases.manage.piano.nessuna")}
                placeholder={tr("selectors.change.cerca")}
              />
            </label>
            <p className="m-0 text-[12.5px] text-muted">{tr("panels.ril.asset.cambia_change_nota")}</p>
            <button
              type="button"
              className="btn touch-44 self-start"
              onClick={() => {
                setCambia(false);
                setChange("");
                setRequest("");
              }}
            >
              {tr("panels.ril.asset.cambia_change_no")}
            </button>
          </div>
        )}
        <label className={campo}>
          <span className="label">{tr("releases.manage.piano.data")}</span>
          <input className="field" type="date" value={day} onChange={(e) => setDay(e.target.value)} />
        </label>
        {nuovo && <p className="m-0 self-end pb-1 text-[12.5px] text-muted">{tr("panels.ril.asset.change_o")}</p>}
      </div>
      <table className="tab-schede" data-testid="voci-asset">
        <thead>
          <tr>
            <th scope="col" className="w-[44%]">
              {tr("panels.ril.asset.col.esce")}
            </th>
            <th scope="col">{tr("panels.ril.asset.col.gira")}</th>
            <th scope="col" className="w-[34%]">
              {tr("panels.ril.asset.col.versione")}
            </th>
          </tr>
        </thead>
        <tbody>
          {f.rows.map((r) => {
            const k = chiave(r);
            const arrived = r.status === "released";
            const si = arrived || !!exits[k];
            return (
              <tr key={k} data-testid="voce-asset">
                <td className="intera">
                  <label className="flex cursor-pointer items-start gap-2.5">
                    <input
                      type="checkbox"
                      checked={si}
                      disabled={arrived}
                      aria-label={tr("panels.ril.asset.esce_di", { name: nome(r) })}
                      onChange={(e) => setExit((x) => ({ ...x, [k]: e.target.checked }))}
                    />
                    <span className="min-w-0">
                      <b className={si ? "" : "font-normal text-muted"}>{nome(r)}</b>
                      {(r.service || r.shared) && (
                        <span className="block text-[13px] text-muted">
                          {[r.service && r.name, r.shared && tr("panels.ril.asset.condivisa")]
                            .filter(Boolean)
                            .join(". ")}
                        </span>
                      )}
                    </span>
                  </label>
                </td>
                <td data-l={tr("panels.ril.asset.col.gira")}>
                  {r.running ? (
                    <Mono>{r.running}</Mono>
                  ) : (
                    <span className="text-muted">{tr("panels.ril.asset.niente")}</span>
                  )}
                </td>
                <td data-l={tr("panels.ril.asset.col.versione")}>
                  {arrived ? (
                    <div>
                      <Mono>{r.version}</Mono>
                      <span className="block text-[13px] text-ok">{tr("panels.ril.asset.arrivata")}</span>
                    </div>
                  ) : si ? (
                    <input
                      className="field w-full font-mono"
                      maxLength={200}
                      value={versioni[k] ?? ""}
                      aria-label={tr("panels.ril.asset.versione_di", { name: nome(r) })}
                      onChange={(e) => setVersions((x) => ({ ...x, [k]: e.target.value }))}
                    />
                  ) : (
                    <span className="text-muted">{tr("panels.ril.asset.resta_fuori")}</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <p className="m-0" aria-live="polite" data-testid="conto-asset">
        <b>
          {tr("panels.ril.asset.escono", { count: inside.length })}, {tr("panels.ril.asset.fuori", { count: fuori })}.
        </b>
        {senza.length > 0 && (
          <span className="block text-flag">
            {tr("panels.ril.asset.manca_versione", { names: senza.map(nome).join(", ") })}
          </span>
        )}
      </p>
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={!pronto || salva.isPending} data-testid="conferma-asset">
          {tr(nuovo ? "panels.ril.asset.pianifica" : "panels.ril.asset.salva")}
        </button>
        <button type="button" className="btn" onClick={nuovo ? onClose : () => fatto(f.change_id)}>
          {tr("selectors.annulla")}
        </button>
      </div>
      <ErrorNote error={salva.error} />
      {!nuovo && <CancelRelease id={f.id} onDone={() => fatto()} />}
    </form>
  );
}

function CancelRelease({ id, onDone }: { id: string; onDone: () => void }) {
  const [reason, setReason] = useState("");
  const m = useMutation({ mutationFn: () => releasesApi.cancelAsset(id, reason.trim()), onSuccess: onDone });
  return (
    <details className="border-t border-hair pt-3">
      <summary className="cursor-pointer text-muted">{tr("panels.ril.asset.annulla")}</summary>
      <div className="mt-2 flex flex-wrap items-end gap-2">
        <label className="flex min-w-[220px] flex-1 flex-col gap-1">
          <span className="label">{tr("releases.manage.annulla_motivo")}</span>
          <input className="field" maxLength={1000} value={reason} onChange={(e) => setReason(e.target.value)} />
        </label>
        <button type="button" className="btn" disabled={!reason.trim() || m.isPending} onClick={() => m.mutate()}>
          {tr("panels.ril.asset.annulla")}
        </button>
        <p className="m-0 basis-full text-[13px] text-muted">{tr("panels.ril.asset.annulla_nota")}</p>
        <div className="basis-full">
          <ErrorNote error={m.error} />
        </div>
      </div>
    </details>
  );
}
