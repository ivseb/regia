import { useHistoryPage, useHistorySearch } from "../../components/HistoryPages";
// Triage delle vulnerabilità (dichiarazioni VEX; internal/modules/devsecops/vulns/vulnvex.go): il modulo
// «Triage: ci riguarda?», l'elenco delle dichiarazioni di una CVE con il ritiro e il registro di
// tutte le dichiarazioni. Una dichiarazione vale anche per i report che arriveranno, fino alla scadenza.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { ErrorNote, SectionTitle, ago } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { vulnApi, type CVEDetail, type Statement, type StatementResult } from "../../api/vulnApi";
import { GIORNI_PREDEFINITI, declarationBody, missingInModule, moreDays, type Modulo } from "./vulnTriage";
import { JUSTIFICATION, day, scopeText, answerText } from "./parts";
import { Markdown } from "../../components/markdown";
import { Advisory } from "./Advisory";

/** Dopo una modifica: tutte le viste delle vulnerabilità si ricaricano. */
function useRicarica() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-item"] });
  };
}

/** Il nome di ciò che manca nel modulo, per dire perché «Dichiara» è spento. */
const MANCA: Record<ReturnType<typeof missingInModule>[number], () => string> = {
  status: () => tr("vulnerabilities.triageView.missing_status"),
  scope: () => tr("vulnerabilities.triageView.missing_scope"),
  justification: () => tr("vulnerabilities.triageView.missing_justification"),
  note: () => tr("vulnerabilities.triageView.missing_note"),
  until: () => tr("vulnerabilities.triageView.missing_until"),
};

const STATE_NAME: Record<Statement["state"], string> = {
  get active() {
    return tr("vulnerabilities.stato.active");
  },
  get expired() {
    return tr("vulnerabilities.stato.expired");
  },
  get revoked() {
    return tr("vulnerabilities.stato.revoked");
  },
};

/** Il messaggio dopo una dichiarazione o un ritiro: quante vulnerabilità sono uscite o tornate. */
export function esito(r: StatementResult, ritiro = false): string {
  const code = r.statement.code;
  if (ritiro)
    return r.ended > 0
      ? tr("vulnerabilities.esito.returned", { code, count: r.ended })
      : tr("vulnerabilities.esito.ritirata", { code });
  if (r.statement.status === "affected") return tr("vulnerabilities.esito.affected", { code });
  if (r.waiting > 0) return tr("vulnerabilities.esito.waiting", { code, count: r.waiting });
  return r.applied > 0
    ? tr("vulnerabilities.esito.uscite", { code, count: r.applied })
    : tr("vulnerabilities.esito.nessuna", { code });
}

/** Il modulo «Triage: ci riguarda?». Non c'è se l'utente non può dichiarare su nessuna applicazione. */
export function TriageForm({ d, onDone }: { d: CVEDetail; onDone: (msg: string) => void }) {
  const ricarica = useRicarica();
  const apps = d.declarable_applications;
  const empty = (): Modulo => ({
    // Nessuna risposta preselezionata: chi dichiara la sceglie dopo aver letto la descrizione.
    status: "",
    // Con una sola applicazione possibile l'ambito è già scelto; altrimenti si sceglie apposta.
    scope: !d.can_declare_all && apps.length === 1 ? apps[0].id : "",
    justification: "",
    note: "",
    until: moreDays(GIORNI_PREDEFINITI),
  });
  const [m, setM] = useState<Modulo>(empty);
  const [pkg, setPkg] = useState("");
  const set = (p: Partial<Modulo>) => setM((x) => ({ ...x, ...p }));
  const packages = d.packages.filter(Boolean);
  const mut = useMutation({
    mutationFn: () => vulnApi.createStatement(declarationBody(d.cve, pkg, m)),
    onSuccess: (r) => {
      ricarica();
      setM(empty());
      setPkg("");
      onDone(esito(r));
    },
  });
  if (!d.can_declare_all && apps.length === 0) {
    return (
      <p className="m-0 max-w-md text-[12.5px] text-muted" data-testid="triage-non-puoi">
        {tr("vulnerabilities.triageView.you_cannot")}
      </p>
    );
  }
  const missing = missingInModule(m, d.max_days);
  const app = apps.find((a) => a.id === m.scope);
  const preview = m.scope ? scopeText({ application: app?.name, application_key: app?.key, package: pkg }) : null;
  const exampleNote =
    m.status === "not_affected"
      ? tr("vulnerabilities.triage.note_example_na")
      : m.status === "affected"
        ? tr("vulnerabilities.triage.note_example_a")
        : "";
  const title = tr("vulnerabilities.triage.titolo");
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle>{title}</SectionTitle>
      <Advisory items={[{ description: d.advisory }, ...d.urls.map((url) => ({ url }))]} />
      <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.triage.spiega")}</p>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (missing.length === 0) mut.mutate();
        }}
      >
        <fieldset className="m-0 flex flex-wrap gap-x-5 gap-y-1.5 border-0 p-0">
          <legend className="label mb-1 p-0">{tr("vulnerabilities.triage.risposta")}</legend>
          <label className="flex items-center gap-2 text-[13px]">
            <input
              type="radio"
              name={`triage-${d.cve}`}
              className="size-4"
              checked={m.status === "not_affected"}
              onChange={() => set({ status: "not_affected" })}
            />
            {tr("vulnerabilities.triage.not_our_concern")}
          </label>
          <label className="flex items-center gap-2 text-[13px]">
            <input
              type="radio"
              name={`triage-${d.cve}`}
              className="size-4"
              checked={m.status === "affected"}
              onChange={() => set({ status: "affected", justification: "" })}
            />
            {tr("vulnerabilities.triage.concerns_us")}
          </label>
        </fieldset>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.triage.applicazione")}</span>
            <Select className="field" value={m.scope} onChange={(e) => set({ scope: e.target.value })}>
              <option value="">{tr("vulnerabilities.triage.choose")}</option>
              {d.can_declare_all && <option value="*">{tr("vulnerabilities.triage.tutte")}</option>}
              {apps.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name || a.key}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.triage.package")}</span>
            <Select className="field" value={pkg} onChange={(e) => setPkg(e.target.value)}>
              <option value="">{tr("vulnerabilities.triage.all_packages")}</option>
              {packages.map((p) => (
                <option key={p} value={p}>
                  {p}
                </option>
              ))}
            </Select>
          </label>
        </div>
        {m.status === "not_affected" && (
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.triage.motivo")}</span>
            <Select className="field" value={m.justification} onChange={(e) => set({ justification: e.target.value })}>
              <option value="">{tr("vulnerabilities.triage.choose_reason")}</option>
              {d.justifications.map((j) => (
                <option key={j} value={j}>
                  {JUSTIFICATION[j] ?? j}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.triage.nota")}</span>
          <textarea
            className="field min-h-20"
            required
            value={m.note}
            onChange={(e) => set({ note: e.target.value })}
            placeholder={exampleNote}
          />
        </label>
        <label className="flex flex-col gap-1 sm:max-w-[16rem]">
          <span className="label">{tr("vulnerabilities.triage.until_date")}</span>
          <input
            className="field"
            type="date"
            required
            min={moreDays(1)}
            max={moreDays(d.max_days)}
            value={m.until}
            onChange={(e) => set({ until: e.target.value })}
          />
          <span className="text-[12px] text-muted">{tr("vulnerabilities.triage.at_most", { days: d.max_days })}</span>
        </label>
        {preview && (
          <p className="m-0 text-[12.5px]">
            <span className="label text-muted">{tr("vulnerabilities.triage.vale_per")}</span> {preview}
          </p>
        )}
        <ErrorNote error={mut.error} />
        <div className="flex flex-col items-start gap-1.5">
          <button
            className="btn btn-primary"
            disabled={mut.isPending || missing.length > 0}
            aria-describedby={missing.length > 0 ? `manca-${d.cve}` : undefined}
          >
            {tr("vulnerabilities.triage.declare")}
          </button>
          {missing.length > 0 && (
            <span id={`manca-${d.cve}`} className="text-[12px] text-muted" data-testid="triage-manca">
              {tr("vulnerabilities.triageView.manca", { cosa: missing.map((x) => MANCA[x]()).join(", ") })}
            </span>
          )}
        </div>
      </form>
    </section>
  );
}

/** Una dichiarazione: codice, risposta, ambito, motivo, nota, scadenza, chi e quando; «Ritira» se si può. */
function StatementLine({
  st,
  onRevoke,
  showCve,
}: {
  st: Statement;
  onRevoke: (st: Statement) => void;
  showCve?: boolean;
}) {
  return (
    <li
      className="grid grid-cols-1 gap-x-4 gap-y-1 border-b border-hair py-2.5 text-[12.5px] md:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]"
      data-testid="dichiarazione"
    >
      <span className="min-w-0">
        <span className="font-mono font-semibold">{st.code}</span>
        {showCve && (
          <>
            {" · "}
            <span className="font-mono">{st.cve}</span>
          </>
        )}
        {" · "}
        <span className={`font-semibold ${st.status === "not_affected" ? "text-ok" : ""}`}>
          {answerText(st.status)}
        </span>
        <span className="block">
          <span className="text-muted">{tr("vulnerabilities.triage.vale_per")}</span> {scopeText(st)}
        </span>
        {st.justification && (
          <span className="block text-muted">{JUSTIFICATION[st.justification] ?? st.justification}</span>
        )}
        {st.note && <Markdown text={st.note} />}
        <span className="block text-muted">
          {tr("vulnerabilities.dichiarazione.da", { who: st.created_by ?? "—", when: ago(st.created_at) })}
        </span>
      </span>
      <span className="md:text-right">
        <span className={`font-semibold ${st.state === "active" ? "" : "text-muted"}`}>{STATE_NAME[st.state]}</span>
        <span className="block text-muted tabular">
          {tr("vulnerabilities.dichiarazione.until_date", { day: day(st.until) })}
        </span>
        <span className="block text-muted tabular">
          {tr("vulnerabilities.dichiarazione.segue", { count: st.findings })}
        </span>
        {st.state === "revoked" && (
          <span className="block text-muted">
            {tr("vulnerabilities.dichiarazione.withdrawn_by", { who: st.revoked_by ?? "—", day: day(st.revoked_at) })}
            {st.revoke_note ? `: ${st.revoke_note}` : ""}
          </span>
        )}
        {st.can_revoke && (
          <button
            type="button"
            className="text-[12px] text-muted underline hover:text-danger"
            onClick={() => onRevoke(st)}
          >
            {tr("vulnerabilities.dichiarazione.ritira")}
          </button>
        )}
      </span>
    </li>
  );
}

/** Le dichiarazioni di una CVE, le più recenti in alto e le ritirate in fondo. */
export function StatementList({ d, onDone }: { d: CVEDetail; onDone: (msg: string) => void }) {
  const history = useHistoryPage(d.cve);
  const first = !history.params.offset;
  const more = useQuery({
    queryKey: ["vuln", "statements", "related", d.cve, history.params],
    queryFn: () => vulnApi.statements("", history.params, d.cve),
    enabled: !first,
  });
  const items = first ? d.statements : (more.data?.items ?? []);
  const [revoking, setRevoking] = useState<Statement | null>(null);
  return (
    <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilities.declarations.titolo")}>
      <SectionTitle>{tr("vulnerabilities.declarations.titolo")}</SectionTitle>
      <ErrorNote error={more.error} />
      {history.controls(first ? d.statement_page?.total : more.data?.page.total, more.isFetching)}
      {first && items.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.declarations.nessuna")}</p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((st) => (
          <StatementLine key={st.id} st={st} onRevoke={setRevoking} />
        ))}
      </ul>
      {revoking && (
        <RevokeDialog
          st={revoking}
          onClose={() => setRevoking(null)}
          onDone={(msg) => {
            setRevoking(null);
            onDone(msg);
          }}
        />
      )}
    </section>
  );
}

function RevokeDialog({ st, onClose, onDone }: { st: Statement; onClose: () => void; onDone: (msg: string) => void }) {
  const ricarica = useRicarica();
  const [note, setNote] = useState("");
  const m = useMutation({
    mutationFn: () => vulnApi.revokeStatement(st.id, note.trim()),
    onSuccess: (r) => {
      ricarica();
      onDone(esito(r, true));
    },
  });
  return (
    <Dialog title={tr("vulnerabilities.ritiro.titolo", { code: st.code })} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (note.trim()) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.ritiro.spiega", { count: st.findings })}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.ritiro.why")}</span>
          <textarea className="field min-h-20" required value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || !note.trim()}>
            {tr("vulnerabilities.ritiro.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Il registro di tutte le dichiarazioni di triage, filtrabile per stato. */
export function StatementsRegistry({ canAct }: { canAct: boolean }) {
  const [state, setState] = useState("active");
  const [msg, setMsg] = useState("");
  const [revoking, setRevoking] = useState<Statement | null>(null);
  const pager = useHistorySearch(state);
  const q = useQuery({
    queryKey: ["vuln", "statements", state, pager.params],
    queryFn: () => vulnApi.statements(state, pager.params),
  });
  const items = q.data?.items ?? [];
  const title = tr("vulnerabilities.registro.titolo");
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle
        aside={
          <Select
            aria-label={tr("vulnerabilities.registro.stato")}
            className="field w-auto py-1 text-[12.5px]"
            value={state}
            onChange={(e) => setState(e.target.value)}
          >
            <option value="">{tr("governance.risks.tutte")}</option>
            {(Object.keys(STATE_NAME) as Statement["state"][]).map((k) => (
              <option key={k} value={k}>
                {STATE_NAME[k]}
              </option>
            ))}
          </Select>
        }
      >
        {title}
      </SectionTitle>
      <ErrorNote error={q.error} />
      {msg && (
        <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
          {msg}
        </p>
      )}
      {pager.controls(q.data?.page.total, q.isFetching)}
      {q.data && !pager.params.search && items.length === 0 && (
        <p className="m-0 text-muted">
          {tr(
            state
              ? "vulnerabilities.registro.none_in_state"
              : canAct
                ? "vulnerabilities.registro.nessuna"
                : "vulnerabilities.registro.none",
          )}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((st) => (
          <StatementLine key={st.id} st={st} onRevoke={setRevoking} showCve />
        ))}
      </ul>
      {revoking && (
        <RevokeDialog
          st={revoking}
          onClose={() => setRevoking(null)}
          onDone={(m) => {
            setRevoking(null);
            setMsg(m);
          }}
        />
      )}
    </section>
  );
}
