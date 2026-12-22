// Scheda dell'applicazione: «Installazioni» (un servizio in un ambiente, con indirizzo, esposizione, chi ha
// autorizzato la versione e la dismissione) e «Versioni» (che cosa è stato pubblicato, e dove gira).
// Due fatti separati: una versione può non girare da nessuna parte, e la stessa può girare in più posti
// (internal/modules/devsecops/devboard/installations.go).
import { useId, useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  envApi,
  type ExposureBlock,
  type Installation,
  type InstallationInput,
  environmentName,
  needsProductionLabel,
} from "../../components/environments";
import { tr } from "../../i18n/core";
import { grantorNames, releasesApi, type ReleaseRow } from "../../api/releasesApi";
import { Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { day } from "../vulnerabilities/parts";

export const ESPOSIZIONI: ExposureBlock[] = ["", "internal", "internet"];
export const exposureText = (e: ExposureBlock) =>
  e === "internet"
    ? tr("environments.installazioni.esposizione.internet")
    : e === "internal"
      ? tr("environments.installazioni.esposizione.internal")
      : tr("environments.installazioni.esposizione.ignota");

/** Dopo una modifica cambia ciò che gira: si ricarica tutto il DevSecOps. */
export function useRicarica() {
  const qc = useQueryClient();
  return () => {
    for (const k of ["devsecops", "dso-panel", "dso-overview", "releases", "vuln"])
      qc.invalidateQueries({ queryKey: [k] });
  };
}

export function ApplicationInstallations({
  application,
  services,
}: {
  application: string;
  services: { id: string; name: string }[];
}) {
  const q = useQuery({
    queryKey: ["devsecops", "installazioni", application],
    queryFn: () => envApi.installations(application),
  });
  const [adding, setAdding] = useState(false);
  if (q.isPending) return <Loading className="m-0 text-muted" rows={2} />;
  if (!q.data) return <ErrorNote error={q.error} />;
  const { items, can_manage } = q.data;
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={tr("environments.installazioni.titolo")}
      data-testid="installazioni"
    >
      <SectionTitle aside={<span className="text-[12px] text-muted">{tr("environments.installazioni.aside")}</span>}>
        {tr("environments.installazioni.titolo")}
      </SectionTitle>
      {items.length === 0 && <p className="m-0 max-w-2xl text-muted">{tr("environments.installazioni.nessuna")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((i) => (
          <Riga key={i.id} i={i} manyServices={services.length > 1} canManage={can_manage} />
        ))}
      </ul>
      {can_manage && services.length > 0 && !adding && (
        <button type="button" className="btn self-start py-1.5" onClick={() => setAdding(true)}>
          {tr("environments.installazioni.add")}
        </button>
      )}
      {adding && <Nuova services={services} onClose={() => setAdding(false)} />}
      {!can_manage && (
        <p className="m-0 max-w-2xl text-[12.5px] text-muted">
          {tr("environments.installazioni.no_role", {
            nomi: grantorNames(q.data.grantors, tr("environments.installazioni.amministratore")),
          })}
        </p>
      )}
    </section>
  );
}

function Riga({ i, manyServices, canManage }: { i: Installation; manyServices: boolean; canManage: boolean }) {
  const [mode, setMode] = useState<"" | "edit" | "retire">("");
  const ricarica = useRicarica();
  const save = useMutation({
    mutationFn: (in_: InstallationInput) => envApi.updateInstallation(i.id, in_),
    onSuccess: () => {
      setMode("");
      ricarica();
    },
  });
  const retired = !!i.retired_at;
  return (
    <li
      className="flex min-w-0 flex-col gap-2 border-b border-hair py-2.5"
      data-testid={`installazione-${i.service}-${i.environment}`}
    >
      <div className="flex min-w-0 flex-wrap items-start justify-between gap-x-4 gap-y-2">
        <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-0.5">
          <span className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-[14px]">
            <span className={retired ? "text-muted" : "font-semibold"}>{environmentName(i.environment)}</span>
            {needsProductionLabel(i.environment, i.production) && (
              <span className="text-[12px] text-muted">{tr("environments.installazioni.produzione")}</span>
            )}
            {manyServices && <span className="break-all text-muted">{i.service}</span>}
            <span className={`tabular ${retired ? "text-muted" : ""}`}>
              {retired
                ? tr("environments.installazioni.ran", { version: i.version, day: day(i.retired_at!) })
                : tr("environments.installazioni.gira", { version: i.version, day: day(i.since) })}
            </span>
            {i.ignored && (
              <span
                className="border border-hair px-1 text-[11px] text-muted"
                title={tr("environments.installazioni.ignored_title")}
              >
                {tr("environments.installazioni.ignored")}
              </span>
            )}
          </span>
          {retired ? (
            <span className="text-[12.5px] text-muted">
              {tr("environments.installazioni.decommissioned_by", {
                day: day(i.retired_at!),
                nome: i.retired_by || "—",
                motivo: i.retired_note,
              })}
            </span>
          ) : (
            <span className="flex flex-wrap gap-x-3 gap-y-0.5 text-[12.5px]">
              {i.url ? (
                <a href={i.url} target="_blank" rel="noreferrer" className="break-all">
                  {i.url}
                </a>
              ) : (
                <span className="text-muted">{tr("environments.installazioni.no_address")}</span>
              )}
              {i.exposure && (
                <span className={i.exposure === "internet" ? "font-semibold" : "text-muted"}>
                  {exposureText(i.exposure)}
                </span>
              )}
              {i.change && (
                <Link to="/change/$number/certification" params={{ number: i.change }}>
                  {tr("environments.installazioni.change", { number: i.change })}
                </Link>
              )}
              {i.requested_by && (
                <span className="text-muted">{tr("environments.installazioni.chiesta", { nome: i.requested_by })}</span>
              )}
              {i.approved_by && <span>{tr("environments.installazioni.approvata", { nome: i.approved_by })}</span>}
              {i.source === "manual" && <span className="text-muted">{tr("environments.installazioni.a_mano")}</span>}
            </span>
          )}
          {i.note && <span className="max-w-2xl text-[12.5px] text-muted">{i.note}</span>}
        </div>
        {canManage && mode === "" && (
          <span className="flex flex-wrap gap-2">
            {retired ? (
              <button
                type="button"
                className="btn py-1 text-[12.5px]"
                disabled={save.isPending}
                onClick={() => save.mutate({ retired: false })}
              >
                {tr("environments.installazioni.reactivate")}
              </button>
            ) : (
              <>
                <button type="button" className="btn py-1 text-[12.5px]" onClick={() => setMode("edit")}>
                  {tr("environments.installazioni.modifica")}
                </button>
                <button type="button" className="btn py-1 text-[12.5px]" onClick={() => setMode("retire")}>
                  {tr("environments.installazioni.decommission")}
                </button>
              </>
            )}
          </span>
        )}
      </div>
      {mode === "edit" && (
        <Dettagli i={i} pending={save.isPending} onSave={(x) => save.mutate(x)} onClose={() => setMode("")} />
      )}
      {mode === "retire" && (
        <Decommission
          pending={save.isPending}
          onSave={(reason) => save.mutate({ retired: true, reason })}
          onClose={() => setMode("")}
        />
      )}
      <ErrorNote error={save.error} />
    </li>
  );
}

function Fields({
  url,
  setUrl,
  exposure,
  setExposure,
  note,
  setNote,
}: {
  url: string;
  setUrl: (s: string) => void;
  exposure: ExposureBlock;
  setExposure: (e: ExposureBlock) => void;
  note: string;
  setNote: (s: string) => void;
}) {
  return (
    <>
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.indirizzo")}</span>
        <input
          className="field"
          type="url"
          maxLength={2000}
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="https://"
        />
      </label>
      <label className="flex min-w-0 flex-[0_1_220px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.esposizione")}</span>
        <Select className="field" value={exposure} onChange={(e) => setExposure(e.target.value as ExposureBlock)}>
          {ESPOSIZIONI.map((e) => (
            <option key={e} value={e}>
              {exposureText(e)}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.nota")}</span>
        <input className="field" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <p className="m-0 basis-full text-[12px] text-muted">{tr("environments.installazioni.exposure_help")}</p>
    </>
  );
}

export function Dettagli({
  i,
  pending,
  onSave,
  onClose,
}: {
  i: Installation;
  pending: boolean;
  onSave: (x: InstallationInput) => void;
  onClose: () => void;
}) {
  const [url, setUrl] = useState(i.url ?? "");
  const [exposure, setExposure] = useState<ExposureBlock>(i.exposure);
  const [note, setNote] = useState(i.note);
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave({ url: url.trim(), exposure, note: note.trim() });
      }}
    >
      <Fields {...{ url, setUrl, exposure, setExposure, note, setNote }} />
      <button className="btn btn-primary" disabled={pending}>
        {tr("environments.installazioni.salva")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {tr("environments.installazioni.annulla")}
      </button>
    </form>
  );
}

function Decommission({
  pending,
  onSave,
  onClose,
}: {
  pending: boolean;
  onSave: (reason: string) => void;
  onClose: () => void;
}) {
  const [reason, setReason] = useState("");
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        onSave(reason.trim());
      }}
    >
      <label className="flex min-w-0 flex-[1_1_320px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.motivo")}</span>
        <input
          className="field"
          required
          maxLength={2000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          autoFocus
        />
      </label>
      <button className="btn btn-danger" disabled={pending || !reason.trim()}>
        {tr("environments.installazioni.confirm_decommission")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {tr("environments.installazioni.annulla")}
      </button>
      <p className="m-0 basis-full text-[12px] text-muted">{tr("environments.installazioni.reason_help")}</p>
    </form>
  );
}

function Nuova({ services, onClose }: { services: { id: string; name: string }[]; onClose: () => void }) {
  const envs = useQuery({ queryKey: ["devsecops", "envs"], queryFn: envApi.envs, staleTime: 60_000 });
  const listId = useId();
  const [service, setService] = useState(services[0].id);
  const [environment, setEnvironment] = useState("");
  const [version, setVersion] = useState("");
  const [url, setUrl] = useState("");
  const [exposure, setExposure] = useState<ExposureBlock>("");
  const [note, setNote] = useState("");
  const ricarica = useRicarica();
  const create = useMutation({
    mutationFn: () =>
      envApi.newInstallation({
        service,
        environment: environment.trim(),
        version: version.trim(),
        ...(url.trim() && { url: url.trim() }),
        ...(exposure && { exposure }),
        ...(note.trim() && { note: note.trim() }),
      }),
    onSuccess: () => {
      ricarica();
      onClose();
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-3 border border-hair p-3"
      data-testid="nuova-installazione"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      {services.length > 1 && (
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("environments.installazioni.servizio")}</span>
          <Select className="field" value={service} onChange={(e) => setService(e.target.value)}>
            {services.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex min-w-0 flex-[1_1_180px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.ambiente")}</span>
        <input
          className="field"
          required
          maxLength={60}
          list={listId}
          value={environment}
          onChange={(e) => setEnvironment(e.target.value)}
          title={tr("environments.installazioni.environment_help")}
        />
        <datalist id={listId}>
          {(envs.data?.items ?? []).map((e) => (
            <option key={e.name} value={e.name} />
          ))}
        </datalist>
      </label>
      <label className="flex min-w-0 flex-[1_1_180px] flex-col gap-1">
        <span className="label">{tr("environments.installazioni.versione")}</span>
        <input
          className="field"
          required
          maxLength={200}
          value={version}
          onChange={(e) => setVersion(e.target.value)}
        />
      </label>
      <Fields {...{ url, setUrl, exposure, setExposure, note, setNote }} />
      <button className="btn btn-primary" disabled={create.isPending}>
        {tr("environments.installazioni.salva")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {tr("environments.installazioni.annulla")}
      </button>
      <div className="basis-full">
        <ErrorNote error={create.error} />
      </div>
    </form>
  );
}

type Versione = { id: string; service: string; version: string; at: string | null; envs: string[] };

/** Una riga per servizio e versione: lo stesso rilascio può essere registrato in più ambienti. */
function versioni(rows: ReleaseRow[]): Versione[] {
  const out = new Map<string, Versione>();
  for (const r of rows) {
    if (r.kind !== "release") continue;
    const k = `${r.service}\n${r.version.toLowerCase()}`;
    const v = out.get(k) ?? { id: r.id, service: r.service, version: r.version, at: r.at, envs: [] };
    const here = r.environment ? (r.current ? [r.environment] : []) : (r.running_in ?? []);
    for (const e of here) if (!v.envs.includes(e)) v.envs.push(e);
    out.set(k, v);
  }
  return [...out.values()];
}

const MAX_VERSIONI = 8;

export function ApplicationVersions({ application, manyServices }: { application: string; manyServices: boolean }) {
  const q = useQuery({
    queryKey: ["devsecops", "versioni", application],
    queryFn: () => releasesApi.list({ application }),
  });
  if (q.isPending) return <Loading className="m-0 text-muted" rows={2} />;
  if (!q.data) return <ErrorNote error={q.error} />;
  const list = versioni(q.data.items);
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={tr("environments.versioni.titolo")}
      data-testid="versioni"
    >
      <SectionTitle aside={<span className="text-[12px] text-muted">{tr("environments.versioni.aside")}</span>}>
        {tr("environments.versioni.titolo")}
      </SectionTitle>
      {list.length === 0 && <p className="m-0 text-muted">{tr("environments.versioni.nessuna")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {list.slice(0, MAX_VERSIONI).map((v) => (
          <li
            key={v.id}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13.5px]"
          >
            <Link to="/releases/$id" params={{ id: v.id }} className="min-w-[90px] break-all font-mono tabular">
              {v.version}
            </Link>
            {manyServices && <span className="break-all text-muted">{v.service}</span>}
            {v.at && <span className="tabular text-muted">{day(v.at)}</span>}
            <span className={v.envs.length ? "" : "text-muted"}>
              {v.envs.length
                ? tr("environments.versioni.runs_in", { ambienti: v.envs.join(", ") })
                : tr("environments.versioni.does_not_run")}
            </span>
          </li>
        ))}
      </ul>
      {list.length > 0 && (
        <Link to="/releases" search={{ app: application }} className="self-start text-[12.5px]">
          {tr("environments.versioni.tutte")}
        </Link>
      )}
    </section>
  );
}
