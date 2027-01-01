import { defaultsOf } from "../../components/fields";
import { useDrivers } from "../../components/drivers";
import { GuidedEntry } from "../guided/GuidedEntry";
import { BriefEntry, appendBrief, appendBriefText } from "../brief/BriefEntry";
import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { SimilarBox } from "./SimilarBox";
import { type EntryView } from "../../api/portalCatalogApi";
import { type Portal, type PortalDraft, type PortalDraftFile } from "../../api/reportApi";
import { ErrorNote, ago } from "../../components/ui";
import {
  EMPTY,
  FirstStep,
  ReviewStep,
  missingForSend,
  requiredForSend,
  StepBody,
  entryFacts,
  formOf,
  stepIncomplete,
  useMissingInStep,
  useStepTitle,
  type Form,
} from "./PortalForm";
import { SponsorField } from "./PortalSponsor";
import { DraftFiles } from "./PortalAttachments";
import { useT } from "../../i18n/react";
import { PortalHeader, EntryHeader } from "./PortalHeader";
import { ReturnedBox } from "./PortalReturn";
import { PortalSendReview } from "./PortalSendReview";
import { usePortalSave, type EditTarget } from "./usePortalSave";

export function Wizard({
  entry,
  portal,
  draft: draftNow,
  edit,
}: {
  entry: EntryView;
  portal: Portal;
  draft?: Pick<PortalDraft, "title" | "data"> & Partial<PortalDraft>;
  edit?: EditTarget;
}) {
  const t = useT();
  const drivers = useDrivers();
  const stepTitle = useStepTitle();
  // La bozza di partenza: quella che arriva dopo (creata dal primo salvataggio) non cambia il modulo né l'avviso.
  const [draft] = useState(draftNow);
  const init = useMemo(() => formOf(draft), [draft]);
  // L'unità della persona (appartenenza alle unità organizzative) è già scelta; la bozza vince se l'ha cambiata.
  const fromProfile =
    !edit && !init.f.requesting_unit_id && !!portal.my_unit && portal.units.some((u) => u.key === portal.my_unit);
  const [f, setF] = useState<Form>(fromProfile ? { ...init.f, requesting_unit_id: portal.my_unit } : (init.f ?? EMPTY));
  const [custom, setCustom] = useState<Record<string, unknown>>(() => ({
    ...defaultsOf(entry.fields),
    ...init.custom,
  }));
  const steps = [
    { key: "cosa", label: t("work.portal.stepWhat") },
    ...entry.steps.map((s, i) => ({ key: `passo-${i}`, label: stepTitle(s, i) })),
    { key: "invio", label: t("work.portal.stepReview") },
  ];
  const [step, setStep] = useState(Math.min(draft?.step ?? 0, steps.length - 1));
  // Gli allegati caricati nel modulo (restano con la bozza; solo per la richiesta nuova: quella inviata ha i suoi sotto la pagina).
  const [files, setFiles] = useState<PortalDraftFile[]>(draft?.files ?? []);
  const headingRef = useRef<HTMLHeadingElement>(null);
  useEffect(() => headingRef.current?.focus(), [step]);

  const facts = entryFacts(entry, f, custom, drivers);

  const { ensureDraft, draftId, saved, save, update, updateAndSend, send, needsReply, reply, setReply } = usePortalSave(
    { draft, edit, entry, f, custom, facts, step },
  );
  const go = (s: number) => {
    if (!edit) save.mutate(s);
    setStep(s);
  };
  const cur = steps[step].key;
  const stepView = cur.startsWith("passo-") ? entry.steps[Number(cur.slice(6))] : undefined;
  const anyIncomplete = entry.steps.some((s) => stepIncomplete(entry, s, f, custom, facts));
  // Obbligatorie all'invio (le chiede il processo): non si invia lo stesso, si dice cosa manca e si porta al campo.
  const blockers = requiredForSend(entry, f);
  const blockedNow = blockers.length > 0;
  const canNext =
    cur === "cosa"
      ? f.title.trim().length > 0 && !blockers.includes("need")
      : stepView
        ? !stepIncomplete(entry, stepView, f, custom, facts)
        : true;
  // Che cosa manca, a parole: «Avanti» e «Invia» spenti dicono perché (sul telefono il suggerimento al passaggio del mouse non c'è).
  const missingIn = useMissingInStep();
  const needLabel = entry.desc_label || t("work.portal.sumNeed");
  const missingHere =
    cur === "cosa"
      ? [
          ...(f.title.trim() ? [] : [entry.title_label || t("work.portal.sumRequest")]),
          ...(blockers.includes("need") ? [needLabel] : []),
        ]
      : stepView
        ? missingIn(entry, stepView, f, custom, facts)
        : [];
  const missingAll = entry.steps.flatMap((s) => missingIn(entry, s, f, custom, facts));
  const set = (k: keyof Form) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  // Descrizione o unità mancanti non bloccano (gli obblighi sono quelli dell'organizzazione), ma prima dell'invio si chiede conferma.
  const missing = missingForSend(entry, f);
  const [ask, setAsk] = useState<(() => void) | null>(null);
  const guard = (fn: () => void) => (missing.length > 0 ? setAsk(() => fn) : fn());

  return (
    <>
      {edit ? (
        <PortalHeader
          path={`${t("work.portal.path")} / ${edit.key}`}
          title={edit.sent ? t("portal.fix.title") : t("portal.return.editTitle")}
        >
          <p className="m-0 max-w-2xl text-muted">{edit.sent ? t("portal.fix.intro") : t("portal.return.editIntro")}</p>
          {/* Il motivo del rinvio resta in vista mentre si corregge. */}
          {edit.returned && <ReturnedBox note={edit.returned} editing />}
        </PortalHeader>
      ) : (
        <EntryHeader entry={entry} />
      )}
      <div className="flex max-w-3xl flex-col gap-6 px-4 pb-12 md:px-7">
        {/* Sul telefono i nomi dei passi non stanno nella barra: una riga dice a che punto si è. */}
        <p className="m-0 text-[13px] font-semibold sm:hidden" data-testid="portale-passo-telefono">
          {t("portal.nuova.stepOf", { n: step + 1, total: steps.length, name: steps[step].label })}
        </p>
        <ol className="m-0 flex list-none gap-1 p-0" aria-label={t("work.portal.steps")}>
          {steps.map((s, i) => (
            <li
              key={s.key}
              className="flex min-w-0 flex-1 flex-col gap-1.5"
              aria-current={i === step ? "step" : undefined}
            >
              <span className={`h-1 ${i < step ? "bg-fg" : i === step ? "bg-accent" : "bg-hair"}`} />
              <span className={`min-w-0 text-[12px] break-words ${i === step ? "font-semibold" : "text-muted"}`}>
                <span className="font-mono tabular">{i + 1}</span> <span className="hidden sm:inline">{s.label}</span>
              </span>
            </li>
          ))}
        </ol>
        <form
          className="flex flex-col gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            if (cur === "invio") {
              if (!anyIncomplete && (edit || !blockedNow)) guard(() => (edit ? update : send).mutate());
            } else if (canNext) go(step + 1);
          }}
        >
          <h2 ref={headingRef} tabIndex={-1} className="m-0 text-[20px] font-bold outline-none">
            {steps[step].label}
          </h2>
          {cur === "cosa" && !edit && entry.type === "business_request" && (
            <>
              <GuidedEntry portalEntry={entry.key} />
              <BriefEntry
                portal
                targets={entry.fields.filter(
                  (field) =>
                    !field.visible_when &&
                    entry.steps.some((step) =>
                      step.fields.some((x) => !x.std && x.key === field.key && !x.visible_when),
                    ),
                )}
                onApply={(value, extra) => {
                  setF((x) => appendBrief(x, value));
                  setCustom((x) => appendBriefText(x, extra));
                }}
              />
            </>
          )}
          {cur === "cosa" && (
            <FirstStep entry={entry} f={f} set={set} extra={edit ? undefined : <SimilarBox text={f.title} />} />
          )}
          {cur === "cosa" && <SponsorField entry={entry} f={f} setF={setF} />}
          {cur === "cosa" && !edit && (
            <DraftFiles files={files} setFiles={setFiles} ensureDraft={ensureDraft} draftId={draftId} />
          )}
          {stepView && (
            <StepBody
              entry={entry}
              step={stepView}
              f={f}
              setF={setF}
              custom={custom}
              setCustom={(k, v) => setCustom((c) => ({ ...c, [k]: v }))}
              units={portal.units}
              myUnit={portal.my_unit}
            />
          )}
          {cur === "invio" && (
            <ReviewStep entry={entry} f={f} custom={custom} units={portal.units} files={edit ? undefined : files} />
          )}

          {cur === "invio" && (
            <PortalSendReview
              entry={entry}
              showNextSteps={!edit || !!edit.send}
              replyRequired={needsReply}
              reply={reply}
              onReply={setReply}
              blockers={blockers}
              anyIncomplete={anyIncomplete}
              missingAll={missingAll}
              missing={missing}
              go={go}
              confirm={ask}
              close={() => setAsk(null)}
            />
          )}
          <ErrorNote error={send.error ?? update.error ?? updateAndSend.error ?? save.error} />
          <div className="flex flex-wrap items-center gap-2 border-t border-hair pt-4">
            {step > 0 && (
              <button type="button" className="btn" onClick={() => go(step - 1)}>
                {t("work.portal.back")}
              </button>
            )}
            {cur === "invio" && edit ? (
              <>
                {/* «Controlla e invia»: si invia davvero, oppure si salva e si invia più tardi. */}
                {edit.send && (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={
                      updateAndSend.isPending ||
                      update.isPending ||
                      !f.title.trim() ||
                      anyIncomplete ||
                      blockedNow ||
                      (needsReply && !reply.trim())
                    }
                    onClick={() => guard(() => updateAndSend.mutate())}
                  >
                    {updateAndSend.isPending
                      ? t("work.portal.sending")
                      : t("portal.return.saveAndSend", { label: edit.send.label.toLocaleLowerCase() })}
                  </button>
                )}
                <button
                  className={`btn ${edit.send ? "" : "btn-primary"}`}
                  disabled={update.isPending || updateAndSend.isPending || !f.title.trim() || anyIncomplete}
                >
                  {update.isPending
                    ? t("work.portal.saving")
                    : edit.sent
                      ? t("portal.fix.save")
                      : t("portal.return.saveEdit")}
                </button>
              </>
            ) : cur === "invio" ? (
              <button
                className="btn btn-primary"
                disabled={send.isPending || !f.title.trim() || anyIncomplete || blockedNow}
              >
                {send.isPending ? t("work.portal.sending") : t("work.portal.send")}
              </button>
            ) : (
              <button className="btn btn-primary" disabled={!canNext}>
                {t("work.portal.next")}
              </button>
            )}
            {edit ? (
              <button type="button" className="btn" onClick={() => edit.onDone(false)}>
                {t("portal.return.cancelEdit")}
              </button>
            ) : (
              <>
                <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate(step)}>
                  {t("work.portal.saveLater")}
                </button>
                <span className="text-[12px] text-muted" aria-live="polite">
                  {save.isPending
                    ? t("work.portal.saving")
                    : saved
                      ? t("work.portal.draftSaved", { when: ago(saved) })
                      : t("work.portal.autoSave")}
                </span>
              </>
            )}
          </div>
          {cur !== "invio" && !canNext && missingHere.length > 0 && (
            <p role="status" className="m-0 text-[13px] text-muted" data-testid="portale-manca-avanti">
              {t("work.portal.nextNeeds", { cosa: missingHere.join(", ") })}
            </p>
          )}
          {!edit && (
            <Link to="/portal" className="touch-44 self-start text-[12px] text-muted underline">
              {t("work.portal.backToPortal")}
            </Link>
          )}
        </form>
      </div>
    </>
  );
}
