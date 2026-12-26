import { AiMark } from "../../components/AiMark";
import { AskAi } from "./AskAi";
import { isPaused, isWorking, readingOf, useA } from "./assistant";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** I testi comuni che nessuno ha ancora fatto leggere, o la cui lettura non è riuscita. */
const toRead = (d: Desk) =>
  d.view.sources.filter((s) => {
    const reading = readingOf(d, s.id);
    if (s.private || s.kind === "code" || !s.excerpt?.trim()) return false;
    return !reading || reading.state === "failed" || (reading.version < s.version && !isWorking(reading));
  });

/** Un comando solo per far leggere tutto il materiale nuovo, con quanto manca mentre legge. */
export function ReadAll({ d }: { d: Desk }) {
  const t = useA();
  const save = useSaveEntry(d);
  const working = d.view.readings.filter(isWorking);
  const left = toRead(d).length;
  if (!d.edit || !d.view.assistant.can_read || (!left && !working.length)) return null;
  if (working.length)
    return (
      <p role="status" className="ds-focus" data-testid="discovery-read-all">
        <AiMark busy={!working.every(isPaused)} />{" "}
        {working.every(isPaused) ? t("paused") : t("all.reading", { count: working.length })}
      </p>
    );
  return (
    <section className="ds-focus ds-stack" data-testid="discovery-read-all">
      <h2>{t("all.title", { count: left })}</h2>
      <p>{t("all.hint")}</p>
      <AskAi
        d={d}
        primary
        label={t("all.go", { count: left })}
        disabled={save.busy}
        run={() => save.mutate({ action: "read", id: "", consent: true })}
      />
      <SaveError error={save.error} />
    </section>
  );
}
