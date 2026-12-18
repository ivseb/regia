import { useFilteredPages } from "../../components/Pages";
// Configurazione → Vulnerabilità → Azioni consentite (DevSecOps, passo 4; internal/modules/devsecops/ops.go):
// il catalogo delle azioni che Regia può avviare nel CI, fuori produzione. Per ognuna la sicurezza
// fissa il motore, il file del workflow e il ramo, imposta la credenziale di avvio (che non torna
// mai indietro: si vede solo se c'è) e approva il contenuto del file per SHA: se il file cambia,
// l'azione si ferma finché non lo riapprova. In fondo i limiti di frequenza.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { ErrorNote, SectionTitle, ago } from "../../ui";
import {
  OP_KINDS,
  daApprovare,
  limitiNonValidi,
  shaBreve,
  type ActionState,
  type Limiti,
  type OpKind,
} from "../../vulnOps";
import { opsApi, type ActionInput, type ActionView, type Catalog } from "../../vulnOpsApi";
import { OP_KIND_NAME } from "./Operations";
import { Markdown } from "../../markdown";

export const STATE_NAME: Record<ActionState, string> = {
  get ready() {
    return tr("vulnerabilities.op.azione.stato.ready");
  },
  get read_only() {
    return tr("vulnerabilities.op.azione.stato.read_only");
  },
  get unapproved() {
    return tr("vulnerabilities.op.azione.stato.unapproved");
  },
  get blocked() {
    return tr("vulnerabilities.op.azione.stato.blocked");
  },
  get disabled() {
    return tr("vulnerabilities.op.azione.stato.disabled");
  },
};
const STATE_MARK: Record<string, string> = {
  ready: "bg-ok",
  read_only: "bg-hair",
  unapproved: "bg-flag",
  blocked: "bg-danger",
  disabled: "bg-hair",
};

/** Che cosa vuol dire lo stato, per chi gestisce il catalogo. */
const STATE_HINT: Record<ActionState, (n: number) => string> = {
  ready: () => tr("vulnerabilities.op.azione.spiega.ready"),
  read_only: () => tr("vulnerabilities.op.azione.spiega.read_only"),
  unapproved: () => tr("vulnerabilities.op.azione.spiega.unapproved"),
  blocked: (n) => tr("vulnerabilities.op.azione.spiega.blocked", { count: n }),
  disabled: () => tr("vulnerabilities.op.azione.spiega.disabled"),
};

const ENGINE_NAME: Record<string, string> = {
  github: "GitHub Actions", // i18n-ok: nome del prodotto
  gitlab: "GitLab CI", // i18n-ok: nome del prodotto
  get gitea() {
    return tr("gitea.operazioni.motore");
  },
  get simulated() {
    return tr("vulnerabilities.op.motore.simulated");
  },
};
const FILE_ESEMPIO: Record<string, string> = {
  github: ".github/workflows/regia.yml", // i18n-ok: percorso di file
  gitlab: ".gitlab-ci.yml", // i18n-ok: percorso di file
  gitea: ".gitea/workflows/regia-rescan.yml", // i18n-ok: percorso di file
  simulated: "regia.yml",
};

const KEY = ["ops-catalog"];

/** La spiegazione della credenziale di avvio: su Gitea un token con scrittura sul repository. */
const credenzialeHint = (engine: string | undefined) =>
  engine === "gitea" ? tr("gitea.operazioni.credenziale_hint") : tr("vulnerabilities.op.azione.credenziale_hint");

export function AllowedActions() {
  const q = useQuery({ queryKey: KEY, queryFn: opsApi.catalog });
  const title = tr("vulnerabilities.op.azioni.titolo");
  return (
    <section className="flex flex-col gap-4" aria-label={title} data-testid="azioni-consentite">
      <SectionTitle>{title}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{tr("vulnerabilities.op.azioni.spiega")}</p>
      <ErrorNote error={q.error} />
      {q.data && <Contenuto c={q.data} />}
    </section>
  );
}

/** Che cosa riceve il workflow, per le azioni nuove (ops.go, opsInputs). */
const INGRESSI: Partial<Record<OpKind, string>> = {
  rerun: "regia_operation, branch, commit",
  rebuild_image: "regia_operation, version",
  close_update: "regia_operation, branch, pull_request",
  merge_update: "regia_operation, branch, commit, pull_request",
  prepare_release: "regia_operation, branch, version",
  remove_environment: "regia_operation, environment, branch",
};

function Contenuto({ c }: { c: Catalog }) {
  const [adding, setAdding] = useState(false);
  return (
    <>
      {c.items.length === 0 && <p className="m-0 text-muted">{tr("vulnerabilities.op.azioni.nessuna")}</p>}
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {c.items.map((a) => (
          <Azione key={a.id} a={a} c={c} />
        ))}
      </ul>
      {c.can_manage &&
        (adding ? (
          <NuovaAzione c={c} onClose={() => setAdding(false)} />
        ) : (
          <button type="button" className="btn self-start" onClick={() => setAdding(true)}>
            {tr("vulnerabilities.op.azioni.aggiungi")}
          </button>
        ))}
      {!c.can_manage && <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.op.azioni.sola_lettura")}</p>}
      <LimitiForm c={c} />
    </>
  );
}

function useSalva() {
  const qc = useQueryClient();
  return (a: ActionView) => {
    qc.setQueryData<Catalog>(KEY, (old) =>
      old ? { ...old, items: old.items.map((x) => (x.id === a.id ? a : x)) } : old,
    );
    qc.invalidateQueries({ queryKey: ["ops-availability"] });
  };
}

function Azione({ a, c }: { a: ActionView; c: Catalog }) {
  const salva = useSalva();
  const ro = !c.can_manage;
  const [token, setToken] = useState("");
  const [note, setNote] = useState("");
  const [rev, setRev] = useState(String(a.revision));
  const check = useMutation({ mutationFn: () => opsApi.check(a.id), onSuccess: salva });
  const upd = useMutation({
    mutationFn: (x: ActionInput) => opsApi.updateAction(a.id, x),
    onSuccess: (r) => {
      salva(r);
      setToken("");
    },
  });
  const approve = useMutation({
    mutationFn: (sha: string) => opsApi.approve(a.id, sha, note.trim()),
    onSuccess: (r) => {
      salva(r);
      setNote("");
    },
  });
  const revoke = useMutation({ mutationFn: (sha: string) => opsApi.revoke(a.id, sha), onSuccess: salva });
  const nuovi = daApprovare(a.files, a.approved);
  const errori = a.files.filter((f) => f.error);
  const senzaFile = a.files.filter((f) => f.missing);
  const approvals = useFilteredPages(nuovi, (n) => [n.sha, ...n.services], 20);
  const missing = useFilteredPages(senzaFile, (f) => [f.service], 20);
  const errors = useFilteredPages(errori, (f) => [f.service, f.error], 20);
  return (
    <li
      className="flex flex-col gap-3 border border-hair px-3 py-3 md:px-4"
      data-testid="azione-consentita"
      data-stato={a.state}
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="font-semibold">{a.name}</span>
        <span className="text-[12.5px] text-muted">{OP_KIND_NAME[a.kind] ?? a.kind}</span>
        <span className="ml-auto inline-flex items-center gap-1.5 text-[12.5px] font-semibold">
          <span aria-hidden="true" className={`inline-block size-2.5 ${STATE_MARK[a.state] ?? "bg-hair"}`} />
          {STATE_NAME[a.state] ?? a.state}
        </span>
      </div>
      <p className="m-0 text-[12.5px] text-muted">{STATE_HINT[a.state]?.(a.blocked)}</p>
      <dl className="m-0 grid grid-cols-[max-content_minmax(0,1fr)] gap-x-3 gap-y-1 text-[12.5px]">
        <dt className="label text-muted">{tr("vulnerabilities.op.azione.motore")}</dt>
        <dd className="m-0">
          {ENGINE_NAME[a.engine] ?? a.engine}
          {a.integration ? ` · ${a.integration}` : ""}
        </dd>
        <dt className="label text-muted">{tr("vulnerabilities.op.azione.file")}</dt>
        <dd className="m-0 font-mono break-all">{a.workflow}</dd>
        <dt className="label text-muted">{tr("vulnerabilities.op.azione.ramo")}</dt>
        <dd className="m-0 font-mono">{a.ref}</dd>
        <dt className="label text-muted">{tr("vulnerabilities.op.azione.credenziale")}</dt>
        <dd className="m-0" data-testid="credenziale">
          {a.trigger_set
            ? tr("vulnerabilities.op.azione.credenziale_si", { when: a.trigger_set_at ? ago(a.trigger_set_at) : "" })
            : a.trigger_via === "app"
              ? tr("gitea.operazioni.credenziale_app")
              : tr("vulnerabilities.op.azione.credenziale_no")}
        </dd>
      </dl>

      <div className="flex flex-col gap-1.5">
        <span className="label text-muted">{tr("vulnerabilities.op.azione.approvati")}</span>
        {a.approved.length === 0 && (
          <span className="text-[12.5px] text-muted">{tr("vulnerabilities.op.azione.nessuno_approvato")}</span>
        )}
        {a.approved.map((s) => (
          <span key={s.sha} className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
            <span className="font-mono font-semibold" title={s.sha}>
              {shaBreve(s.sha)}
            </span>
            <span className="text-muted">{ago(s.approved_at)}</span>
            {!ro && (
              <button
                type="button"
                className="text-[12px] text-muted underline"
                disabled={revoke.isPending}
                onClick={() => revoke.mutate(s.sha)}
              >
                {tr("vulnerabilities.op.azione.togli")}
              </button>
            )}
            {s.note && (
              <div className="basis-full text-muted">
                <Markdown text={s.note} />
              </div>
            )}
          </span>
        ))}
      </div>

      {nuovi.length > 0 && (
        <div className="flex flex-col gap-1.5" data-testid="da-approvare">
          <span className="label text-muted">{tr("vulnerabilities.op.azione.da_approvare")}</span>
          {approvals.controls}
          {approvals.items.map((n) => (
            <span key={n.sha} className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
              <span className="font-mono font-semibold" title={n.sha}>
                {shaBreve(n.sha)}
              </span>
              <span className="text-muted">{n.services.join(", ")}</span>
              {!ro && (
                <button
                  type="button"
                  className="btn px-2 py-0.5 text-[12px]"
                  disabled={approve.isPending}
                  onClick={() => approve.mutate(n.sha)}
                >
                  {tr("vulnerabilities.op.azione.approva")}
                </button>
              )}
            </span>
          ))}
          {!ro && (
            <label className="flex max-w-md flex-col gap-1 text-[12.5px]">
              <span className="text-muted">{tr("vulnerabilities.op.azione.nota")}</span>
              <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
            </label>
          )}
        </div>
      )}

      {senzaFile.length > 0 && (
        <div className="flex flex-col gap-1 border-l-2 border-hair pl-3" data-testid="senza-file">
          <span className="label text-muted">{tr("vulnerabilities.op.azione.senza_file")}</span>
          {missing.controls}
          <span className="text-[12.5px] font-medium">{missing.items.map((f) => f.service).join(", ")}</span>
          <span className="max-w-3xl text-[12.5px] text-muted">
            {tr("vulnerabilities.op.azione.senza_file_spiega", { file: a.workflow, ramo: a.ref })}
          </span>
        </div>
      )}

      {errori.length > 0 && (
        <div className="flex flex-col gap-1 border-l-2 border-danger pl-3" data-testid="non-letti">
          <span className="label text-danger">{tr("vulnerabilities.op.azione.non_letti")}</span>
          {errors.controls}
          {errors.items.map((f) => (
            <span key={f.service_id} className="text-[12.5px] break-words">
              <span className="font-medium">{f.service}</span>: <span className="text-muted">{f.error}</span>
            </span>
          ))}
          <span className="max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.op.azione.non_letti_spiega")}</span>
        </div>
      )}

      {!ro && (
        <details className="text-[12.5px]">
          <summary className="cursor-pointer text-muted">{tr("vulnerabilities.op.azione.modifica")}</summary>
          <div className="mt-2 flex flex-col gap-3">
            <label className="flex max-w-md flex-col gap-1">
              <span className="label">
                {a.trigger_set
                  ? tr("vulnerabilities.op.azione.sostituisci_credenziale")
                  : tr("vulnerabilities.op.azione.imposta_credenziale")}
              </span>
              <input
                className="field font-mono"
                type="password"
                autoComplete="off"
                value={token}
                onChange={(e) => setToken(e.target.value)}
              />
              <span className="text-[12px] text-muted">{credenzialeHint(a.engine)}</span>
              {a.trigger_via === "app" && !a.trigger_set && (
                <span className="text-[12px] text-muted">{tr("gitea.operazioni.credenziale_app_hint")}</span>
              )}
            </label>
            {a.engine === "simulated" && (
              <label className="flex max-w-xs flex-col gap-1">
                <span className="label">{tr("vulnerabilities.op.azione.revisione")}</span>
                <input
                  className="field w-24 text-right font-mono"
                  type="number"
                  min={1}
                  value={rev}
                  onChange={(e) => setRev(e.target.value)}
                />
                <span className="text-[12px] text-muted">{tr("vulnerabilities.op.azione.revisione_hint")}</span>
              </label>
            )}
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                className="btn btn-primary"
                disabled={upd.isPending || (!token.trim() && rev === String(a.revision))}
                onClick={() =>
                  upd.mutate({
                    ...(token.trim() ? { trigger_token: token.trim() } : {}),
                    ...(rev !== String(a.revision) ? { revision: Number(rev) } : {}),
                  })
                }
              >
                {tr("vulnerabilities.op.azione.salva")}
              </button>
              {a.trigger_set && (
                <button
                  type="button"
                  className="btn"
                  disabled={upd.isPending}
                  onClick={() => upd.mutate({ remove_trigger_token: true })}
                >
                  {tr("vulnerabilities.op.azione.togli_credenziale")}
                </button>
              )}
              <button
                type="button"
                className="btn"
                disabled={upd.isPending}
                onClick={() => upd.mutate({ enabled: !a.enabled })}
              >
                {a.enabled ? tr("vulnerabilities.op.azione.spegni") : tr("vulnerabilities.op.azione.accendi")}
              </button>
            </div>
            <ErrorNote error={upd.error} />
          </div>
        </details>
      )}

      {!ro && (
        <div className="flex flex-wrap items-center gap-3 border-t border-hair pt-2">
          <button type="button" className="btn" disabled={check.isPending} onClick={() => check.mutate()}>
            {tr("vulnerabilities.op.azione.verifica")}
          </button>
          <span className="text-[12px] text-muted">{tr("vulnerabilities.op.azione.verifica_hint")}</span>
        </div>
      )}
      <ErrorNote error={check.error ?? approve.error ?? revoke.error} />
    </li>
  );
}

function NuovaAzione({ c, onClose }: { c: Catalog; onClose: () => void }) {
  const qc = useQueryClient();
  const engines = c.engines.length ? c.engines : ["github"];
  const [x, setX] = useState<ActionInput & { kind: OpKind }>({
    kind: "rescan",
    name: OP_KIND_NAME.rescan,
    engine: engines[0],
    workflow: "",
    ref: "main",
    integration_id: "",
    trigger_token: "",
  });
  const integrations = c.integrations.filter((i) => i.kind === x.engine);
  const set = (p: Partial<typeof x>) => setX((o) => ({ ...o, ...p }));
  const m = useMutation({
    mutationFn: () =>
      opsApi.createAction({
        ...x,
        trigger_token: x.trigger_token?.trim() || undefined,
        integration_id: x.engine === "simulated" ? undefined : x.integration_id,
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: KEY });
      onClose();
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border border-hair px-3 py-3 md:px-4"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
      data-testid="nuova-azione"
    >
      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.op.azione.tipo")}</span>
          <Select
            className="field"
            value={x.kind}
            onChange={(e) => {
              const k = e.target.value as OpKind;
              set({ kind: k, name: OP_KIND_NAME[k] });
            }}
          >
            {OP_KINDS.map((k) => (
              <option key={k} value={k}>
                {OP_KIND_NAME[k]}
              </option>
            ))}
          </Select>
          {x.kind === "renovate" && (
            <span className="text-[12px] text-muted" data-testid="aiuto-renovate">
              {tr("vulnerabilities.op.azione.aiuto.renovate")}
            </span>
          )}
          {INGRESSI[x.kind] && (
            <span className="text-[12px] text-muted">{tr("panels.az.ingressi", { inputs: INGRESSI[x.kind]! })}</span>
          )}
          {(x.kind === "merge_update" || x.kind === "prepare_release") && (
            <span className="text-[12px] text-muted">{tr("panels.az.a_parte")}</span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.op.azione.nome")}</span>
          <input className="field" required value={x.name} onChange={(e) => set({ name: e.target.value })} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.op.azione.motore")}</span>
          <Select
            className="field"
            value={x.engine}
            onChange={(e) => set({ engine: e.target.value, integration_id: "" })}
          >
            {engines.map((e) => (
              <option key={e} value={e}>
                {ENGINE_NAME[e] ?? e}
              </option>
            ))}
          </Select>
        </label>
        {x.engine !== "simulated" && (
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.op.azione.integrazione")}</span>
            <Select
              className="field"
              value={x.integration_id}
              onChange={(e) => set({ integration_id: e.target.value })}
            >
              <option value="">—</option>
              {integrations.map((i) => (
                <option key={i.id} value={i.id}>
                  {i.name}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.op.azione.file")}</span>
          <input
            className="field font-mono"
            required
            value={x.workflow}
            placeholder={FILE_ESEMPIO[x.engine ?? ""] ?? ""}
            onChange={(e) => set({ workflow: e.target.value })}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.op.azione.ramo")}</span>
          <input className="field font-mono" required value={x.ref} onChange={(e) => set({ ref: e.target.value })} />
        </label>
        <label className="flex flex-col gap-1 md:col-span-2">
          <span className="label">{tr("vulnerabilities.op.azione.imposta_credenziale")}</span>
          <input
            className="field font-mono"
            type="password"
            autoComplete="off"
            value={x.trigger_token}
            onChange={(e) => set({ trigger_token: e.target.value })}
          />
          <span className="text-[12px] text-muted">{credenzialeHint(x.engine)}</span>
        </label>
      </div>
      <ErrorNote error={m.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={m.isPending}>
          {tr("vulnerabilities.op.azioni.crea")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {tr("governance.compliance.annulla")}
        </button>
      </div>
    </form>
  );
}

function LimitiForm({ c }: { c: Catalog }) {
  const qc = useQueryClient();
  const ro = !c.can_manage;
  const start: Limiti = {
    per_service_hour: c.settings.per_service_hour,
    per_tenant_hour: c.settings.per_tenant_hour,
    window_minutes: c.settings.window_minutes,
  };
  const [l, setL] = useState<Limiti>(start);
  const dirty = JSON.stringify(l) !== JSON.stringify(start);
  const bad = limitiNonValidi(l);
  const m = useMutation({
    mutationFn: () => opsApi.saveSettings(l),
    onSuccess: (s) => qc.setQueryData<Catalog>(KEY, (old) => (old ? { ...old, settings: s } : old)),
  });
  const field = (k: keyof Limiti, label: string, hint: string, max: number) => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <input
        className={`field w-28 text-right font-mono ${bad.includes(k) ? "border-danger" : ""}`}
        type="number"
        min={k === "window_minutes" ? 0 : 1}
        max={max}
        disabled={ro}
        value={l[k]}
        onChange={(e) => setL((o) => ({ ...o, [k]: e.target.value === "" ? 0 : Number(e.target.value) }))}
      />
      <span className="text-[12px] text-muted">{hint}</span>
    </label>
  );
  return (
    <div className="flex flex-col gap-3 border-t border-hair pt-4" data-testid="limiti-operazioni">
      <span className="font-semibold">{tr("vulnerabilities.op.limiti.titolo")}</span>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        {field(
          "per_service_hour",
          tr("vulnerabilities.op.limiti.servizio"),
          tr("vulnerabilities.op.limiti.servizio_hint"),
          1000,
        )}
        {field(
          "per_tenant_hour",
          tr("vulnerabilities.op.limiti.organizzazione"),
          tr("vulnerabilities.op.limiti.organizzazione_hint"),
          10000,
        )}
        {field(
          "window_minutes",
          tr("vulnerabilities.op.limiti.finestra"),
          tr("vulnerabilities.op.limiti.finestra_hint"),
          1440,
        )}
      </div>
      {!ro && (
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            className="btn btn-primary"
            disabled={m.isPending || !dirty || bad.length > 0}
            onClick={() => m.mutate()}
          >
            {tr("vulnerabilities.op.limiti.salva")}
          </button>
          {m.isSuccess && !dirty && (
            <span className="text-[12.5px] text-ok" role="status">
              {tr("vulnerabilities.op.limiti.salvati")}
            </span>
          )}
          <ErrorNote error={m.error} />
        </div>
      )}
    </div>
  );
}
