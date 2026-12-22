// Il lavoro dello sviluppatore sulla pagina di una story, di un task o di un bug:
// «Ho finito» ha un solo pulsante principale (manda in revisione) con chi rivede; «Registra ore» sta in alto,
// vicino al titolo, e i criteri di accettazione stanno al centro, non solo nella colonna dei campi.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail, TransitionView } from "../../api";
import { useWhoCan, namesText } from "../../lib/whoDoesWhat";
import { InlineField, useCanEditData } from "../../components/fields";
import { useT } from "../../i18n/react";
import { workApi, fmtMinutes } from "../../api/workApi";
import { Markdown } from "../../components/markdown";
import { TimeLogForm } from "../../components/work-ui";

/** I tipi di lavoro con il «ho finito»: story, task e bug (l'epic si chiude da «Cosa faccio adesso»). */
const LAVORO = ["story", "task", "bug"];
/** Il campo dei criteri di accettazione della story (internal/modules/work: FieldCriteria). */
const CRITERI = "criteri_accettazione";

const categoryOf = (d: ElementDetail, phase: string) => d.phases?.find((p) => p.name === phase)?.category;

/**
 * Il passaggio «manda in revisione» e quello «chiudi» che gli sta accanto: solo per il lavoro in corso, con una
 * fase di revisione davanti (una fase aperta diversa da quella attuale) e una di chiusura. Senza l'una o
 * l'altra non c'è nulla da riordinare.
 */
export function findReview<T extends TransitionView>(d: ElementDetail, list: T[]): { review: T; close: T } | undefined {
  if (!LAVORO.includes(d.element.type) || d.element.state_category !== "in_progress") return undefined;
  const open = list.filter((t) => !t.override);
  const review = open.find(
    (t) => t.forward !== false && categoryOf(d, t.to) === "in_progress" && t.to !== d.element.state,
  );
  const close = open.find((t) => categoryOf(d, t.to) === "done");
  return review && close ? { review, close } : undefined;
}

/**
 * Chi rivede, a parole: la persona con un ruolo di revisore sull'elemento, se c'è; altrimenti chi ha il permesso
 * di lavorare sull'elemento («chi può»). Vuoto se non si sa.
 */
export function useWhoReviews(d: ElementDetail, enabled: boolean): string | null {
  const rev = d.stakeholders.filter((s) => /review|revis/i.test(s.role) && s.name);
  const who = useWhoCan("element.write", enabled && rev.length === 0);
  if (!enabled) return null;
  if (rev.length > 0) return namesText([...new Set(rev.map((s) => s.name))]);
  const w = who.data;
  // Una lista lunga («Anna, Davide… e altre 9 persone») non dice a nessuno chi rivede: meglio la frase generica.
  if (!w || w.holders.length === 0 || w.more > 0 || w.holders.length > 3) return null;
  return namesText(w.holders, w.more);
}

/** «Registra ore» in alto, vicino al titolo: apre il modulo sul posto. Chi non può registrare non vede nulla. */
export function RecordHours({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const q = useQuery({
    queryKey: ["work", "time", key],
    queryFn: () => workApi.time(key),
    enabled: LAVORO.includes(detail.element.type),
  });
  const [open, setOpen] = useState(false);
  const [saved, setSaved] = useState(false);
  const d = q.data;
  if (!LAVORO.includes(detail.element.type) || !d) return null;
  return (
    <section aria-label={t("work.vista.hoursTitle")} className="flex flex-col gap-2" data-testid="registra-ore">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
        {d.can_log && !open && (
          <button
            type="button"
            className="btn touch-44"
            onClick={() => {
              setSaved(false);
              setOpen(true);
            }}
          >
            {t("work.vista.recordHours")}
          </button>
        )}
        <span className="text-[12.5px] text-muted" role="status">
          {saved
            ? t("work.vista.hoursSaved")
            : d.total_minutes > 0
              ? t("work.vista.hoursTotal", { time: fmtMinutes(d.total_minutes) })
              : t("work.vista.hoursNone")}
        </span>
      </div>
      {open && (
        <div className="flex max-w-md flex-col gap-2 border-l-2 border-rule pl-3">
          <TimeLogForm
            refKey={key}
            onDone={() => {
              setOpen(false);
              setSaved(true);
            }}
          />
          <button type="button" className="btn btn-quiet self-start" onClick={() => setOpen(false)}>
            {t("work.vista.hoursCancel")}
          </button>
        </div>
      )}
    </section>
  );
}

/** I criteri di accettazione al centro: letti qui e modificabili sul posto; se mancano, l'invito a scriverli. */
export function CriteriaInView({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const canEdit = useCanEditData(detail);
  const f = (detail.custom_fields ?? []).find((x) => x.key === CRITERI && x.visible);
  if (detail.element.type !== "story" || !f) return null;
  const empty = typeof f.value !== "string" || f.value.trim() === "";
  return (
    <section aria-label={f.name} className="flex flex-col gap-2" data-testid="criteri-in-vista">
      <h2 className="label m-0 border-b-2 border-rule pb-1.5">{f.name}</h2>
      {empty ? (
        <p className="m-0 text-muted">{canEdit ? t("work.vista.inviteCriteria") : t("work.vista.emptyCriteria")}</p>
      ) : (
        !canEdit && (
          <div className="max-w-3xl leading-relaxed">
            <Markdown text={f.value as string} />
          </div>
        )
      )}
      {canEdit && <InlineField f={f} detail={detail} canEdit />}
    </section>
  );
}
