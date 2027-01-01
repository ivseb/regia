import { useState } from "react";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { TalkFile } from "../../api/guidedApi";
import { TalkConsent } from "./TalkConsent";
import { TalkFileButton } from "./TalkFileButton";

/** La pagina di partenza con l'AI: si racconta la situazione, o si allega un file che la spiega. */
export function TalkStart({
  local,
  idea,
  setIdea,
  busy,
  error,
  start,
  manual,
}: {
  local: boolean;
  idea: string;
  setIdea: (text: string) => void;
  busy: boolean;
  error: unknown;
  start: (file?: TalkFile) => void;
  manual: () => void;
}) {
  const t = useT();
  const [file, setFile] = useState<TalkFile>();
  const [consent, agree] = useState(false);
  return (
    <>
      <h2>{t("ideaGuide.talk.greeting")}</h2>
      <p className="text-muted">{t("ideaGuide.talk.lead")}</p>
      <textarea
        className="field gd-paper"
        data-testid="talk-idea"
        autoFocus
        maxLength={8000}
        aria-label={t("ideaGuide.talk.greeting")}
        placeholder={t("ideaGuide.talk.placeholder")}
        value={idea}
        onChange={(e) => setIdea(e.target.value)}
      />
      <TalkConsent local={local} on={consent} set={agree} />
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="btn btn-primary"
          data-testid="talk-start"
          disabled={!consent || busy || (!idea.trim() && !file)}
          onClick={() => start(file)}
        >
          {t("ideaGuide.talk.start")} →
        </button>
        <TalkFileButton file={file} setFile={setFile} disabled={busy} />
      </div>
      <ErrorNote error={error} />
      <p className="text-[13px] text-muted">{t("ideaGuide.talk.safe")}</p>
      <button type="button" className="gd-link self-start" disabled={busy} onClick={manual}>
        {t("ideaGuide.talk.manual")}
      </button>
    </>
  );
}
