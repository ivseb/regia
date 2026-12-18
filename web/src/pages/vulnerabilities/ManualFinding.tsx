// Inserire a mano un rilievo: quello che esce da un penetration test o da un audit e che nessuno
// scanner manda. Da quel momento sta nell'elenco con le altre vulnerabilità, con scadenza e team
// dell'applicazione. Solo chi fa sicurezza lo vede.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { SEVERITIES, SEV_NAME, type Detail, type Sev } from "../../vulnApi";
import { MANUAL_KINDS, rilieviApi, type ManualInfo, type ManualKind } from "../../findingsApi";
import { Select } from "../../select";
import { ErrorNote } from "../../ui";
import { Dialog } from "../work-ui";
import { tr } from "../../i18n/core";

const KIND_NAME: Record<string, string> = {
  get pentest() {
    return tr("findings.tipo.pentest");
  },
  get audit() {
    return tr("findings.tipo.audit");
  },
  get other() {
    return tr("findings.tipo.other");
  },
};

/** Il pulsante che apre il dialogo; `onDone` riceve il rilievo appena registrato. */
export function NuovoRilievo({ onDone }: { onDone: (d: Detail) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn" data-testid="nuovo-rilievo" onClick={() => setOpen(true)}>
        {tr("findings.nuovo")}
      </button>
      {open && (
        <RilievoDialog
          onClose={() => setOpen(false)}
          onDone={(d) => {
            setOpen(false);
            onDone(d);
          }}
        />
      )}
    </>
  );
}

function RilievoDialog({ onClose, onDone }: { onClose: () => void; onDone: (d: Detail) => void }) {
  const qc = useQueryClient();
  const apps = useQuery({ queryKey: ["applications", ""], queryFn: () => api.applications("") });
  const [application, setApplication] = useState("");
  const [kind, setKind] = useState<ManualKind>("pentest");
  const [severity, setSeverity] = useState<Sev | "">("");
  const [title, setTitle] = useState("");
  const [reference, setReference] = useState("");
  const [description, setDescription] = useState("");
  const [reporter, setReporter] = useState("");
  const [url, setUrl] = useState("");
  const [foundAt, setFoundAt] = useState("");
  const m = useMutation({
    mutationFn: () =>
      rilieviApi.create({
        application,
        kind,
        title: title.trim(),
        severity: severity as Sev,
        reference: reference.trim(),
        description: description.trim(),
        reporter: reporter.trim(),
        url: url.trim(),
        found_at: foundAt,
      }),
    onSuccess: (d) => {
      void qc.invalidateQueries({ queryKey: ["vuln"] });
      onDone(d);
    },
  });
  const ready = application !== "" && severity !== "" && title.trim() !== "";
  const today = new Date().toISOString().slice(0, 10);
  return (
    <Dialog title={tr("findings.titolo")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        data-testid="rilievo-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (ready) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{tr("findings.spiega")}</p>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.applicazione")}</span>
            <Select className="field" required value={application} onChange={(e) => setApplication(e.target.value)}>
              <option value="">{tr("findings.scegli")}</option>
              {(apps.data?.items ?? []).map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.da_dove")}</span>
            <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as ManualKind)}>
              {MANUAL_KINDS.map((k) => (
                <option key={k} value={k}>
                  {KIND_NAME[k]}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("findings.cosa")}</span>
          <input
            className="field"
            required
            maxLength={200}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={tr("findings.cosa_esempio")}
          />
        </label>
        <div className="grid gap-3 sm:grid-cols-3">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.gravita")}</span>
            <Select
              className="field"
              required
              value={severity}
              onChange={(e) => setSeverity(e.target.value as Sev | "")}
            >
              <option value="">{tr("findings.scegli")}</option>
              {SEVERITIES.map((s) => (
                <option key={s} value={s}>
                  {SEV_NAME[s]}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.trovato_il")}</span>
            <input
              type="date"
              className="field"
              max={today}
              value={foundAt}
              onChange={(e) => setFoundAt(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.identificativo")}</span>
            <input
              className="field"
              maxLength={60}
              value={reference}
              onChange={(e) => setReference(e.target.value)}
              placeholder="PT-2026-07"
            />
          </label>
        </div>
        <p className="m-0 -mt-1 text-[12px] text-muted">{tr("findings.nota_campi")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("findings.descrizione")}</span>
          <textarea
            className="field min-h-24"
            maxLength={4000}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </label>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.chi")}</span>
            <input className="field" maxLength={200} value={reporter} onChange={(e) => setReporter(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.collegamento")}</span>
            <input
              type="url"
              className="field"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder="https://"
            />
          </label>
        </div>
        <ErrorNote error={apps.error ?? m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || !ready}>
            {tr("findings.registra")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Nel dettaglio: da dove viene il rilievo, chi lo ha trovato e la descrizione. */
export function RilievoInfo({ manual }: { manual: ManualInfo }) {
  return (
    <section className="flex flex-col gap-1 rounded border border-hair p-3 text-[13px]" data-testid="rilievo-info">
      <p className="m-0 font-medium">
        {tr("findings.inserito_a_mano", { kind: KIND_NAME[manual.kind] ?? manual.kind })}
        {manual.reporter ? tr("findings.trovato_da", { who: manual.reporter }) : ""}
      </p>
      {manual.description && <p className="m-0 whitespace-pre-wrap">{manual.description}</p>}
      <p className="m-0 text-[12px] text-muted">
        {manual.created_by ? tr("findings.registrato_da", { who: manual.created_by }) + " " : ""}
        {tr("findings.si_chiude_a_mano")}
      </p>
    </section>
  );
}

/**
 * «Correggi»: titolo, gravità, descrizione e applicazione di un rilievo scritto a mano o venuto da un test. Non
 * c'è per i rilievi degli scanner (il prossimo report li riscrive) né per quelli chiusi; lo offre il chiamante.
 * Un rilievo di test si sposta solo fra le applicazioni del test.
 */
export function CorreggiRilievo({ x }: { x: Detail }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        className="btn touch-44 self-start"
        onClick={() => setOpen(true)}
        data-testid="correggi-rilievo"
      >
        {tr("findings.correggi")}
      </button>
      {open && <CorreggiDialog x={x} onClose={() => setOpen(false)} />}
    </>
  );
}

function CorreggiDialog({ x, onClose }: { x: Detail; onClose: () => void }) {
  const qc = useQueryClient();
  const apps = useQuery({ queryKey: ["applications", ""], queryFn: () => api.applications("") });
  const testApps = x.manual?.test_applications ?? [];
  const [title, setTitle] = useState(x.package ?? "");
  const [severity, setSeverity] = useState<Sev>(SEVERITIES.includes(x.severity as Sev) ? (x.severity as Sev) : "low");
  const [description, setDescription] = useState(x.manual?.description ?? "");
  const [application, setApplication] = useState(x.application_id ?? "");
  const options = (apps.data?.items ?? []).filter((a) => !x.manual?.from_test || testApps.includes(a.id));
  const m = useMutation({
    mutationFn: () =>
      rilieviApi.update(x.id, { title: title.trim(), severity, description: description.trim(), application }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["vuln"] });
      void qc.invalidateQueries({ queryKey: ["vuln-item", x.id] });
      onClose();
    },
  });
  return (
    <Dialog title={tr("findings.correggi_titolo")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        data-testid="correggi-rilievo-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (title.trim() && application) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{tr("findings.correggi_spiega")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("findings.cosa")}</span>
          <input className="field" required maxLength={200} value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.gravita")}</span>
            <Select className="field" value={severity} onChange={(e) => setSeverity(e.target.value as Sev)}>
              {SEVERITIES.map((s) => (
                <option key={s} value={s}>
                  {SEV_NAME[s]}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("findings.applicazione")}</span>
            <Select className="field" required value={application} onChange={(e) => setApplication(e.target.value)}>
              {options.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </Select>
            {x.manual?.from_test && <span className="text-[12px] text-muted">{tr("findings.correggi_solo_test")}</span>}
          </label>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("findings.descrizione")}</span>
          <textarea
            className="field min-h-24"
            maxLength={4000}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
          />
        </label>
        <ErrorNote error={apps.error ?? m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary touch-44" disabled={m.isPending || !title.trim() || !application}>
            {tr("findings.correggi_salva")}
          </button>
          <button type="button" className="btn touch-44" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
