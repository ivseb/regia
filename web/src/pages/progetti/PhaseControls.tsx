// Fasi del piano e cancelli di approvazione (verifica di usabilità B3, F3, P1-P4, L3): la riga del cancello con lo
// stato, chi decide, da quando aspetta e «Chiedi l'approvazione del cancello» (solo sulla fase corrente: le altre
// dicono «dopo X»); per ogni fase un menu «Modifica» (rinomina, sposta, cancello acceso o spento con il motivo se
// lo voleva il modello, elimina) e «+ Fase». Le stesse parti nel Piano (Gantt e telefono) e nella Panoramica.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ApiError } from "../../api";
import { projectsApi, type Phase } from "../../projectsApi";
import { ConfirmButton } from "../adminUi";
import { ErrorNote, date } from "../../ui";
import { useT } from "../../i18n/react";
import { DecisionPath } from "../DecisionPath";
import { currentPhase } from "./faseCorrente";

export type Run = (fn: () => Promise<unknown>) => Promise<void>;

// La fase corrente del piano sta in faseCorrente.ts: la usa anche il portale, che non carica questa pagina.
export { currentPhase };

/** Il cancello che ferma «Chiedi l'approvazione» di una fase: l'ultimo cancello acceso e non approvato tra quelle prima,
 * cioè quello della fase che la precede nella catena («Deployment» dopo «Test e accettazione», non dopo «Sviluppo»; N6). */
export function gateBefore(phases: Phase[], phase: Phase): Phase | null {
  const sorted = [...phases].sort((a, b) => a.ordinal - b.ordinal);
  const i = sorted.findIndex((p) => p.id === phase.id);
  return (
    sorted
      .slice(0, Math.max(i, 0))
      .filter((p) => p.gate_enabled && p.gate_status !== "approved")
      .pop() ?? null
  );
}

/** Giorni interi trascorsi da un istante (0 = oggi). */
export function daysSince(iso: string): number {
  return Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
}

/** Stato del cancello in parole, con chi decide; per chi pianifica, «Chiedi l'approvazione del cancello». */
export function GateLine({
  phase,
  canEdit,
  run,
  busy,
  after,
}: {
  phase: Phase;
  canEdit: boolean;
  run: Run;
  busy: boolean;
  after?: string;
}) {
  const t = useT();
  // L'errore della richiesta sta prima di ogni uscita anticipata: gli hook non cambiano quando il cancello si accende.
  const [askErr, setAskErr] = useState<unknown>(null);
  const [reason, setReason] = useState("");
  if (!phase.gate_enabled) return <span className="text-[12.5px] text-muted">{t("progetti.fasi.gate.none")}</span>;
  const s = phase.gate_status;
  const deciders = phase.gate_deciders ?? [];
  const first = phase.route?.entries[0];
  const preview = (s === "open" || s === "rejected") && !!phase.route?.entries.length;
  const sponsorOnly =
    phase.route?.entries.length === 1 && first?.role === "sponsor" && !first.excluded && !first.substitutes.length;
  let text: string;
  if (s === "pending")
    text = deciders.length
      ? t("progetti.fasi.gate.pendingBy", { names: deciders.join(", ") })
      : t("progetti.fasi.gate.pending");
  else if (s === "approved")
    text =
      phase.gate_decided_by && phase.gate_decided_at
        ? t("progetti.fasi.gate.approvedBy", { name: phase.gate_decided_by, date: date(phase.gate_decided_at) })
        : t("progetti.fasi.gate.approved");
  else if (s === "rejected")
    text =
      phase.gate_decided_by && phase.gate_decided_at
        ? t("progetti.fasi.gate.rejectedBy", { name: phase.gate_decided_by, date: date(phase.gate_decided_at) })
        : t("progetti.fasi.gate.rejected");
  else text = t("progetti.fasi.gate.open");
  const canAsk = canEdit && !phase.no_mandate && (s === "open" || s === "rejected") && !after;
  // P3: il pulsante è solo della fase corrente; le fasi dopo dicono quando si potrà chiedere.
  const later = canEdit && (s === "open" || s === "rejected") && !!after;
  // L4: il rifiuto si legge sotto il pulsante, non in fondo alla pagina; i documenti mancanti sono collegamenti.
  const ask = (waiver = false) =>
    run(async () => {
      setAskErr(null);
      try {
        if (waiver) await projectsApi.requestWaiver(phase.id, reason);
        else await projectsApi.requestGate(phase.id);
        setReason("");
      } catch (e) {
        setAskErr(e);
      }
    });
  return (
    <span className="flex flex-col gap-1.5 text-[12.5px]" data-gate={s}>
      {(!preview || !after || s === "rejected" || sponsorOnly) && (
        <span className={s === "rejected" ? "text-flag" : s === "approved" ? "" : "text-muted"}>
          <span className="font-semibold text-fg">{t("progetti.fasi.gate.label")}:</span> {text}
        </span>
      )}
      {phase.gate_context && phase.gate_context !== phase.name && (
        <span className="text-muted">{t("progetti.governance.original", { name: phase.gate_context })}</span>
      )}
      {phase.change_authorized && <span className="text-ok">{t("progetti.governance.approvedChange")}</span>}
      {s === "pending" && (phase.gate_steps ?? 0) > 1 && (
        <span>{t("progetti.governance.stage", { n: phase.gate_step ?? 1, total: phase.gate_steps ?? 1 })}</span>
      )}
      {phase.gate_comment && (s === "approved" || s === "rejected") && (
        <span className="text-muted">{t("progetti.fasi.gate.comment", { text: phase.gate_comment })}</span>
      )}
      {s === "pending" && <GateWaiting phase={phase} />}
      {phase.waiver && (
        <span>
          {t("progetti.governance.waiver")} · {phase.waiver}
        </span>
      )}
      {(s === "open" || s === "rejected") &&
        (sponsorOnly ? (
          <span className="text-muted">
            {first.names.length
              ? t("progetti.fasi.gate.sponsor", { names: first.names.join(", ") })
              : t("progetti.fasi.gate.noSponsor")}
          </span>
        ) : !after || phase.route?.gap || !preview ? (
          <DecisionPath route={phase.route} />
        ) : (
          <details data-testid="phase-signers" className="min-w-0">
            <summary className="cursor-pointer py-1 font-semibold text-accent [overflow-wrap:anywhere] max-md:min-h-11">
              {phase.route?.entries.map((d, i, steps) => (
                <span key={i}>
                  {i > 0 &&
                    (steps[i - 1].step !== d.step
                      ? " → "
                      : d.mode === "any"
                        ? ` ${t("progetti.governance.or")} `
                        : " + ")}
                  {d.label}
                </span>
              ))}
              <span className="sr-only"> · {t("progetti.governance.details", { name: phase.name })}</span>
            </summary>
            <DecisionPath route={phase.route} />
          </details>
        ))}
      {/* L3: l'organo che deciderebbe, la sua prossima seduta e chi ne fa parte, già prima di chiedere il cancello. */}
      {(s === "open" || s === "rejected") && phase.gate_body && (
        <span className="flex flex-col gap-0.5 text-muted" data-testid="cancello-organo">
          <span>
            {phase.gate_meeting_at
              ? t("progetti.fasi.gate.openMeeting", { body: phase.gate_body, date: date(phase.gate_meeting_at) })
              : t("progetti.fasi.gate.openNoMeeting", { body: phase.gate_body })}
          </span>
          {(phase.gate_body_members ?? []).length > 0 && (
            <span>{t("progetti.fasi.gate.members", { names: (phase.gate_body_members ?? []).join(", ") })}</span>
          )}
        </span>
      )}
      {canAsk && (
        <button type="button" className="btn btn-primary self-start py-1.5" disabled={busy} onClick={() => ask()}>
          {s === "rejected" ? t("progetti.fasi.gate.askAgain") : t("progetti.fasi.gate.ask")}
        </button>
      )}
      {canAsk && (phase.gate_from_model || phase.frozen) && (
        <details className="max-w-lg">
          <summary className="cursor-pointer text-accent">{t("progetti.governance.exception")}</summary>
          <label className="my-2 grid gap-1">
            {t("progetti.governance.explain")}
            <textarea
              className="input w-full"
              rows={3}
              value={reason}
              maxLength={500}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button type="button" className="btn" disabled={busy || !reason.trim()} onClick={() => ask(true)}>
            {t("progetti.governance.submit")}
          </button>
        </details>
      )}
      {later && (
        <span className="text-muted" data-testid="cancello-dopo">
          {t("progetti.fasi.gate.after", { name: after ?? "" })}
        </span>
      )}
      {canAsk && askErr != null && <AskError error={askErr} />}
    </span>
  );
}

/** Cancello in approvazione (L3): da quando aspetta, la seduta se è prenotata, chi fa parte dell'organo che decide. */
function GateWaiting({ phase }: { phase: Phase }) {
  const t = useT();
  const bits: string[] = [];
  if (phase.gate_since) {
    const d = daysSince(phase.gate_since);
    bits.push(d === 0 ? t("progetti.fasi.gate.sinceToday") : t("progetti.fasi.gate.since", { count: d }));
  }
  if (phase.gate_body) {
    bits.push(
      phase.gate_meeting_at
        ? t("progetti.fasi.gate.meeting", { body: phase.gate_body, date: date(phase.gate_meeting_at) })
        : t("progetti.fasi.gate.noMeeting", { body: phase.gate_body }),
    );
  }
  const members = phase.gate_body_members ?? [];
  if (bits.length === 0 && members.length === 0) return null;
  return (
    <span className="flex flex-col gap-0.5 text-muted" data-testid="cancello-attesa">
      {bits.length > 0 && <span>{bits.join(" · ")}</span>}
      {members.length > 0 && <span>{t("progetti.fasi.gate.members", { names: members.join(", ") })}</span>}
    </span>
  );
}

/** Il rifiuto della richiesta del cancello, con i documenti da completare cliccabili quando il server li elenca. */
function AskError({ error }: { error: unknown }) {
  const t = useT();
  const p = error instanceof ApiError ? error.params : undefined;
  const names = typeof p?.doc_names === "string" ? p.doc_names.split("\n") : [];
  const pages = typeof p?.doc_pages === "string" ? p.doc_pages.split("\n") : [];
  if (names.length === 0) return <ErrorNote error={error} />;
  return (
    <div
      role="alert"
      className="flex flex-col gap-1 border-l-[3px] border-flag pl-3 text-[13px]"
      data-testid="cancello-mancano"
    >
      <span className="font-semibold">{t("progetti.fasi.gate.missingDocs", { count: names.length })}</span>
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
        {names.map((n, i) => (
          <li key={n + i}>
            {pages[i] ? (
              <Link to="/documenti/$key" params={{ key: pages[i] }}>
                {n}
              </Link>
            ) : (
              n
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Il menu «Gestisci» di una fase: il pulsante e, aperto, il pannello con le azioni. */
export function PhaseMenu({
  phase,
  phases,
  run,
  busy,
  compact,
}: {
  phase: Phase;
  phases: Phase[];
  run: Run;
  busy: boolean;
  compact?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    trigger.current?.focus({ preventScroll: true });
  };
  if (phase.structure_locked)
    return compact ? null : <span className="text-xs text-muted">{t("progetti.governance.locked")}</span>;
  return (
    <span className={compact ? "contents" : "relative"}>
      <button
        type="button"
        className={`btn ${compact ? "btn-quiet px-1.5 py-0 text-[11.5px]" : "py-1.5"}`}
        aria-haspopup="dialog"
        ref={trigger}
        aria-expanded={open}
        aria-label={t("progetti.fasi.menuAria", { name: phase.name })}
        onClick={() => setOpen(!open)}
      >
        {compact ? <span aria-hidden="true">⋯</span> : t("progetti.fasi.menu")}
      </button>
      {open && <PhaseEditor phase={phase} phases={phases} run={run} busy={busy} onClose={close} floating={!compact} />}
    </span>
  );
}

/** Pannello delle azioni di una fase. In linea (floating) si apre sotto il pulsante; nel Gantt copre la riga. */
export function PhaseEditor({
  phase,
  phases,
  run,
  busy,
  onClose,
  floating,
}: {
  phase: Phase;
  phases: Phase[];
  run: Run;
  busy: boolean;
  onClose: () => void;
  floating?: boolean;
}) {
  const t = useT();
  // L'editor prende il focus anche nel Gantt. Evita di attivare la
  // tastiera del telefono prima che si scelga di modificare il nome.
  const panel = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    panel.current?.focus();
  }, []);
  const [name, setName] = useState(phase.name);
  // L'interruttore cambia subito; il piano ricaricato lo riallinea (anche se il server dice di no).
  const [gate, setGate] = useState(phase.gate_enabled);
  useEffect(() => setGate(phase.gate_enabled), [phase.gate_enabled]);
  const sorted = [...phases].sort((a, b) => a.ordinal - b.ordinal);
  const idx = sorted.findIndex((p) => p.id === phase.id);
  const pending = phase.gate_enabled && phase.gate_status === "pending";
  const move = (to: number) => run(() => projectsApi.updatePhase(phase.id, { ordinal: sorted[to].ordinal }));
  // P4: spegnere un cancello voluto dal modello chiede il perché (resta nel registro).
  const [asking, setAsking] = useState(false);
  const [why, setWhy] = useState("");
  const switchOff = () => {
    const reason = why.trim();
    if (!reason) return;
    setGate(false);
    setAsking(false);
    setWhy("");
    run(async () => {
      try {
        await projectsApi.updatePhase(phase.id, { gate_enabled: false, reason });
      } catch (e) {
        setGate(true);
        throw e;
      }
    });
  };
  const toggle = (on: boolean) => {
    if (on && asking) {
      setAsking(false); // ci ha ripensato: il cancello resta acceso
      return;
    }
    if (!on && phase.gate_from_model) {
      setAsking(true);
      return;
    }
    if (!on && pending && !window.confirm(t("progetti.fasi.offPending"))) return;
    setGate(on);
    run(async () => {
      try {
        await projectsApi.updatePhase(phase.id, { gate_enabled: on });
      } catch (e) {
        setGate(!on); // il server ha detto di no: l'interruttore torna com'era e l'errore si vede sotto
        throw e;
      }
    });
  };
  const rename = () => {
    const v = name.trim();
    if (v && v !== phase.name) run(() => projectsApi.updatePhase(phase.id, { name: v }));
  };
  return (
    <div
      ref={panel}
      tabIndex={-1}
      role="dialog"
      aria-label={t("progetti.fasi.menuTitle", { name: phase.name })}
      className={`${floating ? "absolute right-0 top-full mt-1 w-[min(420px,calc(100vw-32px))]" : "absolute top-0 left-0 w-[min(460px,calc(100vw-32px))]"} z-40 flex flex-col gap-3 border-2 border-rule bg-bg p-3 text-[13px] font-normal normal-case tracking-normal text-fg`}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || e.defaultPrevented || e.nativeEvent.isComposing) return;
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }}
    >
      <div className="flex items-baseline gap-2">
        <span className="font-semibold">{t("progetti.fasi.menuTitle", { name: phase.name })}</span>
        <span className="ml-auto font-mono text-[11px] text-muted">
          {t("progetti.fasi.position", { n: idx + 1, total: sorted.length })}
        </span>
      </div>
      <p className="m-0 text-[12px] text-muted">{t("progetti.fasi.editHint")}</p>
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex min-w-0 flex-1 basis-48 flex-col gap-1">
          <span className="label">{t("progetti.fasi.name")}</span>
          <input
            className="field"
            maxLength={200}
            value={name}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") rename();
            }}
          />
        </label>
        <button
          type="button"
          className="btn py-1.5"
          disabled={busy || !name.trim() || name.trim() === phase.name}
          onClick={rename}
        >
          {t("progetti.fasi.rename")}
        </button>
      </div>
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn py-1.5" disabled={busy || idx <= 0} onClick={() => move(idx - 1)}>
          ↑ {t("progetti.fasi.moveUp")}
        </button>
        <button
          type="button"
          className="btn py-1.5"
          disabled={busy || idx < 0 || idx >= sorted.length - 1}
          onClick={() => move(idx + 1)}
        >
          ↓ {t("progetti.fasi.moveDown")}
        </button>
      </div>
      <label className="flex min-h-11 items-center gap-2">
        <input
          type="checkbox"
          className="size-5 shrink-0 accent-[var(--accent)]"
          checked={gate && !asking}
          disabled={busy}
          onChange={(e) => toggle(e.target.checked)}
        />
        <span>{t("progetti.fasi.gateToggle")}</span>
      </label>
      {asking && (
        <div
          role="group"
          aria-label={t("progetti.fasi.offModel.title")}
          className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="cancello-modello-motivo"
        >
          <span className="text-[12.5px]">
            {pending ? t("progetti.fasi.offModel.helpPending") : t("progetti.fasi.offModel.help")}
          </span>
          <label className="flex flex-col gap-1">
            <span className="label">{t("progetti.fasi.offModel.why")}</span>
            <textarea
              className="field"
              rows={2}
              maxLength={2000}
              value={why}
              onChange={(e) => setWhy(e.target.value)}
            />
          </label>
          <span className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-primary py-1.5" disabled={busy || !why.trim()} onClick={switchOff}>
              {t("progetti.fasi.offModel.go")}
            </button>
            <button
              type="button"
              className="btn py-1.5"
              onClick={() => {
                setAsking(false);
                setWhy("");
              }}
            >
              {t("common.cancel")}
            </button>
          </span>
        </div>
      )}
      <div className="flex flex-col gap-1.5 border-t border-hair pt-3">
        <span className="text-[12px] text-muted">
          {pending ? t("progetti.fasi.deleteHintPending") : t("progetti.fasi.deleteHint")}
        </span>
        <span className="flex flex-wrap items-center gap-2">
          <ConfirmButton
            label={t("progetti.fasi.delete")}
            confirm={t("progetti.fasi.deleteConfirm")}
            danger
            disabled={busy}
            onConfirm={() => run(() => projectsApi.deletePhase(phase.id)).then(onClose)}
          />
          <button type="button" className="btn ml-auto py-1.5" onClick={onClose}>
            {t("progetti.fasi.close")}
          </button>
        </span>
      </div>
    </div>
  );
}

/** «+ Fase»: il nome e, se serve, il cancello; la fase va in fondo al piano. */
export function AddPhase({ refKey, run, busy }: { refKey: string; run: Run; busy: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [gate, setGate] = useState(false);
  const submit = () => {
    const v = name.trim();
    if (!v || busy) return;
    run(() => projectsApi.createPhase(refKey, { name: v, gate_enabled: gate })).then(() => {
      setName("");
      setGate(false);
      setOpen(false);
    });
  };
  if (!open)
    return (
      <button type="button" className="btn self-start py-1.5" disabled={busy} onClick={() => setOpen(true)}>
        {t("progetti.fasi.add")}
      </button>
    );
  return (
    <div role="group" aria-label={t("progetti.fasi.addTitle")} className="flex flex-col gap-2 border border-rule p-3">
      <label className="flex flex-col gap-1">
        <span className="label">{t("progetti.fasi.name")}</span>
        <input
          autoFocus
          className="field"
          maxLength={200}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") submit();
            if (e.key === "Escape") setOpen(false);
          }}
        />
      </label>
      <label className="flex min-h-11 items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          className="size-5 shrink-0 accent-[var(--accent)]"
          checked={gate}
          onChange={(e) => setGate(e.target.checked)}
        />
        <span>{t("progetti.fasi.gateToggle")}</span>
      </label>
      <span className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary py-1.5" disabled={busy || !name.trim()} onClick={submit}>
          {t("progetti.fasi.addGo")}
        </button>
        <button type="button" className="btn py-1.5" onClick={() => setOpen(false)}>
          {t("common.cancel")}
        </button>
      </span>
    </div>
  );
}

/** «Fasi e cancelli»: l'elenco delle fasi con il loro cancello, il menu di ciascuna e «+ Fase». */
export function PhasesPanel({
  phases,
  refKey,
  canEdit,
  run,
  busy,
  extra,
  always,
}: {
  phases: Phase[];
  refKey: string;
  canEdit: boolean;
  run: Run;
  busy: boolean;
  /** Sotto ogni fase, per esempio le sue voci sul telefono: una lista sola invece di due (P2). */
  extra?: (phase: Phase) => ReactNode;
  /** Mostra l'elenco anche senza cancelli e senza diritto di modifica. */
  always?: boolean;
}) {
  const t = useT();
  const sorted = [...phases].sort((a, b) => a.ordinal - b.ordinal);
  const cur = currentPhase(sorted);
  if (!always && !canEdit && sorted.every((p) => !p.gate_enabled)) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("progetti.fasi.title")}>
      <h3 className="label m-0">{t("progetti.fasi.title")}</h3>
      {canEdit && (
        <p className="m-0 text-[12.5px] text-muted">
          {sorted[0]?.no_mandate
            ? t("progetti.governance.noMandate")
            : sorted[0]?.frozen
              ? t("progetti.governance.help")
              : t("progetti.fasi.help")}
        </p>
      )}
      {sorted.length === 0 ? (
        <p className="m-0 text-[13px] text-muted">{t("progetti.fasi.none")}</p>
      ) : (
        <ol className="m-0 flex list-none flex-col p-0">
          {sorted.map((p, i) => (
            <li
              key={p.id}
              className="@container/fase flex min-w-0 flex-col gap-1.5 border-b border-hair py-2"
              aria-label={p.name}
              aria-current={cur?.id === p.id ? "step" : undefined}
            >
              <div
                tabIndex={-1}
                data-rimedio={`project_gate:${refKey}/${p.name}`}
                className="ux-gate flex flex-col gap-1.5 @min-[42rem]/fase:flex-row @min-[42rem]/fase:items-start @min-[42rem]/fase:gap-4"
              >
                <span className="flex min-w-0 items-baseline gap-2 @min-[42rem]/fase:w-56 @min-[42rem]/fase:shrink-0">
                  <span className="font-mono text-[11px] text-muted tabular">{i + 1}</span>
                  <span className="min-w-0 font-semibold break-words">{p.name}</span>
                  {cur?.id === p.id && sorted.length > 1 && (
                    <span className="shrink-0 border border-rule px-1 font-mono text-[10.5px] text-muted">
                      {t("progetti.fasi.current")}
                    </span>
                  )}
                </span>
                <span className="min-w-0 flex-1">
                  <GateLine phase={p} canEdit={canEdit} run={run} busy={busy} after={gateBefore(sorted, p)?.name} />
                </span>
                {canEdit && <PhaseMenu phase={p} phases={sorted} run={run} busy={busy} />}
              </div>
              {extra?.(p)}
            </li>
          ))}
        </ol>
      )}
      {canEdit && !sorted[0]?.frozen && <AddPhase refKey={refKey} run={run} busy={busy} />}
    </section>
  );
}
