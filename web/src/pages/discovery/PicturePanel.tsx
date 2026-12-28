import { fmtRelative } from "../../i18n/format";
import { AiMark } from "../../components/AiMark";
import { AskAi } from "./AskAi";
import { isPaused, isWorking, useFailure } from "./assistant";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { hasPicture, useP } from "./picture";
import { PictureBoard } from "./PictureBoard";
import { PictureHead } from "./PictureHead";
import { SaveError } from "./SaveError";

/** A che punto è il quadro, e il comando per scriverlo o aggiornarlo. */
function Status({ d }: { d: Desk }) {
  const t = useP();
  const failure = useFailure();
  const save = useSaveEntry(d);
  const { picture: p, assistant, readings, sources } = d.view;
  const pending = readings.filter(isWorking).length;
  const go = (label: string, primary: boolean, explain?: string) => (
    <AskAi
      d={d}
      primary={primary}
      label={label}
      explain={explain}
      disabled={save.busy}
      run={() => save.mutate({ action: "picture", consent: true })}
    />
  );
  const failed = p.state === "failed" && (
    <p role="alert">
      {t("failed")} {failure(p.error)}
    </p>
  );
  if (isWorking(p))
    return (
      <p role="status" className="ds-focus" data-testid="discovery-picture-working">
        <AiMark busy={!isPaused(p)} />{" "}
        {isPaused(p) ? t("paused") : pending ? t("reading", { count: pending }) : t("working")}
      </p>
    );
  const can = d.edit && d.view.ai && sources.some((s) => !s.private && s.excerpt?.trim());
  if (!p.built)
    return can ? (
      <section className="ds-focus ds-stack" data-testid="discovery-picture-start">
        <h2>{t("start")}</h2>
        <p>{t("startHint")}</p>
        {failed}
        {go(t("go"), true)}
        <SaveError error={save.error} />
      </section>
    ) : null;
  // Una fonte tolta conta come una novità: il quadro va riscritto anche se non è arrivato altro.
  const stale = p.news > 0 || p.gone;
  return (
    <div className="ds-stack dn-tight" data-testid="discovery-picture-status">
      <div className="ds-line">
        <p>
          {t("built", { when: fmtRelative(p.built), count: p.read })}{" "}
          {p.news > 0 && t(assistant.reading ? "newsAuto" : "news", { count: p.news })}
        </p>
        {can && (stale || p.state === "failed" ? go(t("update"), stale) : go(t("redo"), false, t("redoHint")))}
      </div>
      {p.gone && <p role="status">{t("gone")}</p>}
      {!!p.skipped.length && <p>{t("skipped", { count: p.skipped.length })}</p>}
      {failed}
      <SaveError error={save.error} />
    </div>
  );
}

/** Il quadro: tre righe per capire, quattro numeri per sapere che cosa fare, una cosa alla volta. */
export function PicturePanel({ d }: { d: Desk }) {
  return (
    <>
      <Status d={d} />
      {hasPicture(d) && (
        <div className="ds-stack" data-testid="discovery-picture">
          <PictureHead d={d} />
          <PictureBoard d={d} />
        </div>
      )}
    </>
  );
}
