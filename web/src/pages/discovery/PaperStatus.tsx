import type { DocumentView } from "../../api/discoveryDocumentApi";
import { AiMark } from "../../components/AiMark";
import { AskAi } from "./AskAi";
import { isPaused, isWorking, useFailure } from "./assistant";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { hasPicture } from "./picture";
import { usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

/** A che punto è il documento, e il comando per scriverlo o aggiornarlo. Nasce dal quadro: senza, si dice di partire da lì. */
export function PaperStatus({ d, view }: { d: Desk; view: DocumentView }) {
  const t = usePaper();
  const failure = useFailure();
  const save = useSaveEntry(d);
  const { document: state, picture } = d.view;
  const { parts, gone } = view.document;
  const waits = isWorking(picture);
  if (isWorking(state))
    return (
      <p role="status" className="ds-focus" data-testid="discovery-paper-working">
        <AiMark busy={!isPaused(state)} /> {t(isPaused(state) ? "paused" : waits ? "waiting" : "working")}
      </p>
    );
  const failed = state.state === "failed" && (
    <p role="alert">
      {t("failed")} {failure(state.error)}
    </p>
  );
  const can = d.edit && d.view.ai;
  const ready = hasPicture(d) && !picture.gone && !waits;
  const go = (label: string, primary: boolean) => (
    <AskAi
      d={d}
      primary={primary}
      label={label}
      disabled={save.busy || !ready}
      run={() => save.mutate({ action: "document", consent: true })}
    />
  );
  if (!parts.length)
    return (
      <section className="ds-focus ds-stack" data-testid="discovery-paper-start">
        <h2>{t("start")}</h2>
        <p>{gone ? t("gone") : t("startHint")}</p>
        {failed}
        {can &&
          (ready ? (
            go(t("go"), true)
          ) : (
            <>
              <p>{t(waits ? "pictureWaits" : "pictureFirst")}</p>
              <button type="button" className="btn ds-fit" onClick={() => d.go("home")}>
                {t("openPicture")}
              </button>
            </>
          ))}
        {!can && <p>{t(d.edit ? "noAi" : "readerWaits")}</p>}
        <SaveError error={save.error} />
      </section>
    );
  const behind = state.stale || gone;
  if (!behind && !failed) return null;
  return (
    <div className="ds-inset ds-stack" data-testid="discovery-paper-behind">
      <p>{t(gone ? "gone" : "stale")}</p>
      {failed}
      {can && ready && go(t("rewrite"), false)}
      <SaveError error={save.error} />
    </div>
  );
}
