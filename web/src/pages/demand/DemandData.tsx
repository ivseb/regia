import { useEffect, useEffectEvent, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import type { FieldLock } from "../../api/blocksApi";
import { patchDemand, type DemandPatch } from "../../api/demandApi";
import { LockNote, ProposalBlocksElement } from "../../components/Blocks";
import { EditLink, canCorrectNow, readOnlyReason } from "../../components/fields";
import { REMEDY_EVENT, takeRemedy, type RemedyEvent } from "../../components/Remedy";
import { SectionTitle, firma, useModuleDraft } from "../../components/ui";
import { useT } from "../../i18n/react";
import { DemandDataEditor } from "./DemandDataEditor";
import { DemandDataSummary } from "./DemandDataSummary";
import { fromDemand, lockNotes, type DemandDraft } from "./demandDataModel";

/** Il rimedio può arrivare con la scheda visibile o prima che i dati siano disponibili. */
function useEstimateRemedy(ready: boolean, open: () => void) {
  const ref = useRef<HTMLElement>(null);
  const openEstimate = useEffectEvent(() => {
    if (!ready || !takeRemedy("estimate")) return;
    open();
    ref.current?.scrollIntoView({ block: "center" });
  });
  useEffect(() => {
    if (!ready) return;
    const on = (e: Event) => {
      if ((e as RemedyEvent).detail?.kind === "estimate") openEstimate();
    };
    window.addEventListener(REMEDY_EVENT, on);
    const frame = requestAnimationFrame(() => openEstimate());
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener(REMEDY_EVENT, on);
    };
  }, [ready]);
  return ref;
}

export function DemandData({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const t = useT();
  const demand = detail.demand;
  const { element } = detail;
  const elementKey = element.key || element.id;
  const canEdit = detail.can_write && readOnlyReason(detail) === null;
  const canCorrect = (lock: FieldLock) => canCorrectNow(detail, lock);

  // La bozza resta cambiando scheda. Aprire il modulo senza toccare i valori non richiede conferma all'uscita.
  const saved: DemandDraft = { editing: false, only: "", ...fromDemand(demand) };
  const { draft, setDraft, patch, discard } = useModuleDraft<DemandDraft>(saved, `dati-domanda.${element.id}`, {
    modified: (current, initial) =>
      current.editing && firma({ ...current, editing: false, only: "" }) !== firma(initial),
  });
  const [justSaved, setJustSaved] = useState(false);
  const open = (only = "") => {
    if (!demand || draft.editing) return;
    setJustSaved(false);
    setDraft({ ...fromDemand(demand), editing: true, only });
  };
  const ref = useEstimateRemedy(!!demand, open);
  const save = useMutation({
    mutationFn: (changes: DemandPatch) => patchDemand(element.id, changes),
    onSuccess: () => {
      discard();
      setJustSaved(true);
      onDone();
    },
  });
  if (!demand) return null;

  // Chi ha un incarico di correzione può aprire il singolo dato anche senza poter modificare il resto.
  const showEditor = draft.editing && (canEdit || !!draft.only);
  const notes =
    canEdit &&
    lockNotes(demand, canCorrect).map((note) => (
      <LockNote key={note.lock.key} {...note} elementKey={elementKey} compact />
    ));
  return (
    <section ref={ref} className="flex flex-col gap-2" data-rimedio="estimate">
      <SectionTitle aside={<EditLink on={canEdit && !draft.editing} onClick={() => open()} />}>
        {t("work.elementsections.demandData")}
      </SectionTitle>
      {element.type === "business_request" && (
        <ProposalBlocksElement elementKey={elementKey} typeKey={element.type} typeName={element.type_name} />
      )}
      {justSaved && !draft.editing && (
        <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[13px]" data-testid="dati-salvati">
          {t("summary.vista.salvato")}
        </p>
      )}
      {showEditor ? (
        <DemandDataEditor
          demand={demand}
          elementKey={elementKey}
          draft={draft}
          change={patch}
          canCorrect={canCorrect}
          notes={notes}
          pending={save.isPending}
          error={save.error}
          save={save.mutate}
          cancel={discard}
        />
      ) : (
        <>
          <DemandDataSummary
            demand={demand}
            elementKey={elementKey}
            canCorrect={canCorrect}
            onCorrect={(id) => {
              save.reset();
              open(id);
            }}
          />
          {notes}
        </>
      )}
    </section>
  );
}
