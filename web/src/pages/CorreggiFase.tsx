// «Correggi la fase» nel percorso della richiesta: chi amministra i processi riporta una richiesta finita
// per errore in una fase finale o fuori percorso (Ritirata, Respinta, Sospesa, Chiusa…) in una fase che ha
// già attraversato. Prima di confermare legge in frasi che cosa succede. Il processo non cambia: per
// aggiungere il passaggio a tutte le richieste c'è «Riprendi» (PercorsoVersioni.tsx).
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "../i18n/react";
import { percorsoApi, type Percorso } from "../percorsoApi";
import { useStateName } from "../stateLabels";
import { useMe } from "../shell";
import { MutError } from "./adminUi";

export function CorreggiFase({ p }: { p: Percorso }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const stateName = useStateName();
  const c = p.phase_correction;
  const [open, setOpen] = useState(false);
  const [to, setTo] = useState("");
  const [reason, setReason] = useState("");
  const [done, setDone] = useState<string | null>(null);
  const nm = (name: string) => stateName(name, p.phases.find((ph) => ph.name === name)?.labels);
  const save = useMutation({
    mutationFn: () => percorsoApi.correctPhase(p.key, to, reason.trim()),
    onSuccess: () => {
      setDone(to);
      setOpen(false);
      setReason("");
      void qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  if (done && !c) {
    return (
      <div role="status" className="border-l-2 border-accent pl-3 text-[13px]" data-testid="correggi-fase-fatto">
        {t("percorso.correggi.done", { to: nm(done) })}
      </div>
    );
  }
  if (!c) return null;
  const target = to || c.targets[c.targets.length - 1];
  const ready = reason.trim().length > 0;
  return (
    // Sobrio finché è chiuso: compare su ogni richiesta finita, e quasi sempre non serve.
    <section aria-labelledby="correggi-fase" className={`flex min-w-0 flex-col gap-2 border-l-2 pl-3 text-[13px] ${open ? "border-flag" : "border-hair"}`} data-testid="correggi-fase">
      <h3 id="correggi-fase" className={`m-0 text-[13px] ${open ? "font-semibold" : "font-normal text-muted"}`}>
        {t("percorso.correggi.title")}
      </h3>
      {open && <p className="m-0 text-muted">{t("percorso.correggi.intro", { phase: nm(c.phase) })}</p>}
      {!open ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-muted">{t("percorso.correggi.teaser", { phase: nm(c.phase) })}</span>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setTo(target);
              setOpen(true);
            }}
          >
            {t("percorso.correggi.open")}
          </button>
        </div>
      ) : (
        <div className="flex max-w-xl flex-col gap-3">
          <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
            <legend className="label mb-1">{t("percorso.correggi.where")}</legend>
            {c.targets.map((ph) => (
              <label key={ph} className="flex items-center gap-2">
                <input type="radio" name="correggi-fase-to" checked={target === ph} onChange={() => setTo(ph)} />
                {nm(ph)}
              </label>
            ))}
          </fieldset>
          <label className="flex flex-col gap-1">
            <span className="label">{t("percorso.correggi.reason")}</span>
            <textarea className="field min-h-[64px]" required value={reason} maxLength={2000} onChange={(e) => setReason(e.target.value)} />
            <span className="text-[12px] text-muted">{t("percorso.correggi.reasonHelp")}</span>
          </label>
          <div className="flex flex-col gap-1 border-y border-hair py-2" data-testid="correggi-fase-anteprima">
            <span className="label">{t("percorso.correggi.preview")}</span>
            <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
              <li>{t("percorso.correggi.p.moves", { key: p.key, to: nm(target) })}</li>
              <li>{c.requester ? t("percorso.correggi.p.requester", { name: c.requester }) : t("percorso.correggi.p.followers")}</li>
              {c.open_approvals > 0 && <li>{t("percorso.correggi.p.approvals", { count: c.open_approvals })}</li>}
              <li>{t("percorso.correggi.p.noRules", { to: nm(target) })}</li>
              <li>
                {t("percorso.correggi.p.history", {
                  name: me.data?.display_name ?? "",
                  reason: ready ? reason.trim() : t("percorso.correggi.p.reasonMissing"),
                })}
              </li>
            </ul>
          </div>
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-primary" disabled={!ready || save.isPending} onClick={() => save.mutate()}>
              {t("percorso.correggi.confirm", { to: nm(target) })}
            </button>
            <button type="button" className="btn" onClick={() => setOpen(false)}>
              {t("percorso.correggi.cancel")}
            </button>
          </div>
          <MutError errors={[save.error]} />
        </div>
      )}
    </section>
  );
}
