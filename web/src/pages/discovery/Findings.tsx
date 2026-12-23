import { AiMark } from "../../components/AiMark";
import { ErrorNote, Loading } from "../../components/ui";
import { AskAi } from "./AskAi";
import { isPaused, isWorking, readingOf, useA, useFailure, useSuggestions, willRead } from "./assistant";
import { Finding } from "./Finding";
import { pendingFirst } from "./quotes";
import type { Desk, Source } from "./model";
import { useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Se di una fonte c'è, o si può chiedere, l'elenco di ciò che ne è uscito. */
export function hasFindings(d: Desk, source: Source, body: string) {
  if (source.private || source.kind === "code") return false;
  return !!readingOf(d, source.id) || (d.edit && d.view.assistant.can_read && !!body.trim());
}

/** Che cosa è uscito da una fonte: ciò che l'AI ha capito, da confermare una cosa alla volta. */
export function Findings({ d, source, show }: { d: Desk; source: Source; show?: (quote: string) => void }) {
  const t = useA();
  const failure = useFailure();
  const save = useSaveEntry(d);
  const reading = readingOf(d, source.id);
  const list = useSuggestions(d, source, !!reading);
  const items = pendingFirst(list.data?.items ?? []);
  const canRead = d.edit && d.view.assistant.can_read;
  const read = () => save.mutate({ action: "read", id: source.id, consent: true });
  if (reading && isWorking(reading))
    return (
      <p role="status">
        <AiMark busy={!isPaused(reading)} /> {t(isPaused(reading) ? "paused" : "reading")}
      </p>
    );
  const soon = !reading && willRead(d, source);
  const old = !!reading && reading.version < source.version;
  return (
    <div className="ds-stack" data-testid="discovery-findings">
      {!reading && <p>{t(soon ? "read.soon" : "read.hint")}</p>}
      {reading?.state === "failed" && <p role="alert">{failure(reading.error)}</p>}
      {old && <p role="status">{t("read.old")}</p>}
      {reading?.state === "done" && !old && list.isSuccess && !items.length && <p>{t("read.nothing")}</p>}
      {!!items.length && (reading?.pending || d.edit) && (
        <p>
          {reading?.pending
            ? t(d.edit ? "read.check" : "read.unchecked", { count: reading.pending })
            : t("read.checked")}
        </p>
      )}
      {canRead && (!reading || old || reading.state === "failed") && (
        <AskAi d={d} label={t(reading ? "read.again" : "read")} disabled={save.busy} run={read} />
      )}
      <SaveError error={save.error} />
      <ErrorNote error={list.error} />
      {reading && list.isPending && <Loading />}
      {!!items.length && (
        <ul className="dn-leads">
          {items.map((x) => (
            <Finding key={x.id} d={d} item={x} show={show} />
          ))}
        </ul>
      )}
    </div>
  );
}
