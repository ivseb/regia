// «Correggi la fase»: chi amministra il processo o è responsabile dell'elemento (PM e PMO sui progetti,
// demand manager e PMO sulle richieste…) lo riporta in una fase che ha già attraversato: da una fase
// finale o fuori percorso (Ritirata, Respinta, Sospesa, Chiusa…) oppure da una fase in corso raggiunta
// per errore (un progetto avviato troppo presto torna In pianificazione). Prima di confermare legge in
// frasi che cosa succede. Il processo non cambia: per aggiungere il passaggio a tutti c'è «Riprendi»
// (RequestPathVersions.tsx). Vale per ogni tipo con processo: dalla scheda si apre da «Altro».
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { backApi, type PhaseCorrection } from "../../api/goBackApi";
import type { DependencyPath } from "../../api/requestPathApi";
import { useStateName } from "../../lib/stateLabels";
import { useMe } from "../../shell";
import { MutError } from "../../components/adminUi";

/** Il modulo della correzione, aperto: dove torna, perché, che cosa succede. */
export function FixStagePanel({
  refKey,
  c,
  nm,
  isRequest,
  onClose,
  onDone,
  initialTo,
}: {
  refKey: string;
  /** La fase da proporre (da un campo bloccato: quella fino a cui si modifica). */
  initialTo?: string;
  c: PhaseCorrection;
  /** Nome della fase nella lingua di chi guarda. */
  nm: (phase: string) => string;
  /** Una richiesta: chi l'ha aperta è «il richiedente». */
  isRequest: boolean;
  onClose: () => void;
  onDone: (to: string) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const [to, setTo] = useState(
    initialTo && c.targets.includes(initialTo) ? initialTo : (c.targets[c.targets.length - 1] ?? ""),
  );
  const [reason, setReason] = useState("");
  const save = useMutation({
    mutationFn: () => backApi.correct(refKey, to, reason.trim()),
    onSuccess: () => {
      onDone(to);
      // Scheda, percorso, correzione e proposte stanno tutti sotto ["element", …].
      void qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  const ready = reason.trim().length > 0;
  // Arrivati dal lucchetto di un campo bloccato (initialTo): non si corregge un errore, si riporta indietro
  // l'elemento per cambiare un dato (per esempio la stima dopo l'approvazione) e farlo riapprovare.
  const fromLock = initialTo !== undefined && !c.closed;
  const intro = fromLock
    ? t(isRequest ? "path.fix.introLock" : "path.fix.introLockOther", {
        phase: nm(c.phase),
        key: refKey,
        to: nm(to),
      })
    : t(c.closed ? "path.fix.intro" : "path.fix.introOpen", { phase: nm(c.phase), key: refKey });
  return (
    <div className="flex max-w-xl flex-col gap-3">
      <p className="m-0 text-muted">{intro}</p>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
        <legend className="label mb-1">{t("path.fix.where")}</legend>
        {c.targets.map((ph) => (
          <label key={ph} className="flex items-center gap-2">
            <input type="radio" name="correggi-fase-to" checked={to === ph} onChange={() => setTo(ph)} />
            {nm(ph)}
          </label>
        ))}
      </fieldset>
      <label className="flex flex-col gap-1">
        <span className="label">{t(fromLock ? "path.fix.reasonLock" : "path.fix.reason")}</span>
        <textarea
          className="field min-h-[64px]"
          required
          value={reason}
          maxLength={2000}
          onChange={(e) => setReason(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("path.fix.reasonHelp")}</span>
      </label>
      <div className="flex flex-col gap-1 border-y border-hair py-2" data-testid="correggi-fase-anteprima">
        <span className="label">{t("path.fix.preview")}</span>
        <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
          <li>{t("path.fix.p.moves", { key: refKey, to: nm(to) })}</li>
          {!c.closed && <li>{t("path.fix.p.workStays")}</li>}
          <li>
            {c.requester
              ? t(isRequest ? "path.fix.p.requester" : "path.fix.p.author", {
                  name: c.requester,
                  key: refKey,
                })
              : t("path.fix.p.followers", { key: refKey })}
          </li>
          {c.effects.map((e) => (
            <li key={e}>{e}</li>
          ))}
          {c.open_approvals > 0 && <li>{t("path.fix.p.approvals", { count: c.open_approvals })}</li>}
          <li>{t("path.fix.p.noRules", { to: nm(to) })}</li>
          <li>
            {t("path.fix.p.history", {
              name: me.data?.display_name ?? "",
              reason: ready ? reason.trim() : t("path.fix.p.reasonMissing"),
            })}
          </li>
        </ul>
      </div>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={!ready || !to || save.isPending}
          onClick={() => save.mutate()}
        >
          {t("path.fix.confirm", { to: nm(to) })}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("path.fix.cancel")}
        </button>
      </div>
      <MutError errors={[save.error]} />
    </div>
  );
}

/** Nel percorso della richiesta: sobrio finché è chiuso, solo quando la richiesta è in una fase finale o fuori percorso. */
export function FixRequestStage({ p }: { p: DependencyPath }) {
  const t = useT();
  const stateName = useStateName();
  const c = p.phase_correction;
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState<string | null>(null);
  const nm = (name: string) => stateName(name, p.phases.find((ph) => ph.name === name)?.labels);
  if (done && !(c && c.closed)) return <FixStageDone refKey={p.key} to={nm(done)} />;
  // Da una fase in corso la correzione si apre da «Altro» nella scheda: qui comparirebbe su ogni richiesta.
  if (!c || !c.closed) return null;
  return (
    <section
      aria-labelledby="correggi-fase"
      className={`flex min-w-0 flex-col gap-2 border-l-2 pl-3 text-[13px] ${open ? "border-flag" : "border-hair"}`}
      data-testid="correggi-fase"
    >
      <h3 id="correggi-fase" className={`m-0 text-[13px] ${open ? "font-semibold" : "font-normal text-muted"}`}>
        {t("path.fix.title")}
      </h3>
      {!open ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-muted">{t("path.fix.teaser", { phase: nm(c.phase) })}</span>
          <button type="button" className="btn" onClick={() => setOpen(true)}>
            {t("path.fix.open")}
          </button>
        </div>
      ) : (
        <FixStagePanel
          refKey={p.key}
          c={c}
          nm={nm}
          isRequest={p.type === "business_request"}
          onClose={() => setOpen(false)}
          onDone={(to) => {
            setOpen(false);
            setDone(to);
          }}
        />
      )}
    </section>
  );
}

export function FixStageDone({ refKey, to }: { refKey: string; to: string }) {
  const t = useT();
  return (
    <div role="status" className="border-l-2 border-accent pl-3 text-[13px]" data-testid="correggi-fase-fatto">
      {t("path.fix.done", { key: refKey, to })}
    </div>
  );
}
