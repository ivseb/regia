import { type EntryView } from "../../api/portalCatalogApi";
import { missingForSend, requiredForSend, stepOfMissing } from "./PortalForm";
import { useT } from "../../i18n/react";

type ReviewProps = {
  entry: EntryView;
  showNextSteps: boolean;
  replyRequired: boolean;
  reply: string;
  onReply: (reply: string) => void;
  blockers: ReturnType<typeof requiredForSend>;
  anyIncomplete: boolean;
  missingAll: string[];
  missing: ReturnType<typeof missingForSend>;
  go: (step: number) => void;
  confirm: (() => void) | null;
  close: () => void;
};

/** I campi richiesti dal processo bloccano l’invio. Gli altri si possono lasciare vuoti dopo una conferma. */
export function PortalSendReview({
  entry,
  showNextSteps,
  replyRequired,
  reply,
  onReply,
  blockers,
  anyIncomplete,
  missingAll,
  missing,
  go,
  confirm,
  close,
}: ReviewProps) {
  const t = useT();
  const blockedNow = blockers.length > 0;
  const nameOf = (field: "need" | "unit") =>
    field === "need" ? entry.desc_label || t("work.portal.sumNeed") : t("work.portal.sumUnit");
  return (
    <>
      {showNextSteps && (
        <section
          className="flex flex-col gap-1.5 border-l-2 border-hair pl-3"
          aria-label={t("portal.nuova.after.title")}
          data-testid="portale-dopo-invio"
        >
          <h3 className="m-0 text-[14px] font-bold">{t("portal.nuova.after.title")}</h3>
          <ul className="m-0 flex list-disc flex-col gap-0.5 pl-4 text-[13px] text-muted">
            <li>{t("portal.nuova.after.read")}</li>
            <li>{t("portal.nuova.after.follow")}</li>
            <li>{t("portal.nuova.after.fix")}</li>
          </ul>
        </section>
      )}
      {replyRequired && (
        <label
          className="flex flex-col gap-1 border-l-2 border-flag pl-3"
          data-testid="portale-risposta-rimando-modulo"
        >
          <span className="label text-muted">{t("portal.chiarimento.return.label")}</span>
          <span className="text-[12.5px] text-muted">{t("portal.chiarimento.return.hint")}</span>
          <textarea
            className="field min-h-20"
            maxLength={2000}
            value={reply}
            onChange={(e) => onReply(e.target.value)}
          />
        </label>
      )}
      {blockedNow && (
        <div
          role="alert"
          className="flex flex-col gap-2 border-l-2 border-flag pl-3 text-[13px]"
          data-testid="portale-obbligatori"
        >
          <p className="m-0 font-semibold">
            {t("portal.hints.mancano", {
              cosa: blockers.map(nameOf).join(", "),
            })}
          </p>
          <p className="m-0 text-muted">{t("portal.required.required")}</p>
          <div className="flex flex-wrap gap-2">
            {blockers.map((m) => (
              <button key={m} type="button" className="btn" onClick={() => go(stepOfMissing(entry, m))}>
                {t("portal.required.vaiAl", {
                  cosa: nameOf(m),
                })}
              </button>
            ))}
          </div>
        </div>
      )}
      {anyIncomplete && !blockedNow && (
        <p role="status" className="m-0 border-l-2 border-flag pl-3 text-[13px]" data-testid="portale-mancano-risposte">
          {missingAll.length > 0
            ? t("work.catalogo.missingNamed", { cosa: missingAll.join(", ") })
            : t("work.catalogo.missing")}
        </p>
      )}
      {confirm && (
        <div
          role="alertdialog"
          aria-labelledby="mancano-titolo"
          className="flex flex-col gap-3 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4"
        >
          <p id="mancano-titolo" className="m-0 font-semibold">
            {t("portal.hints.mancano", {
              cosa: missing.map(nameOf).join(", "),
            })}
          </p>
          <p className="m-0 text-[13px] text-muted">{t("portal.hints.whoReceivesIt")}</p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                close();
                go(stepOfMissing(entry, missing[0]));
              }}
            >
              {t("portal.hints.completa")}
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => {
                close();
                confirm();
              }}
            >
              {t("portal.hints.sendAnyway")}
            </button>
          </div>
        </div>
      )}
    </>
  );
}
