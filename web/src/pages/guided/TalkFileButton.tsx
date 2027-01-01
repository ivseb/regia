import { useRef } from "react";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { guidedApi, type TalkFile } from "../../api/guidedApi";

/** Sceglie un file, ne legge il testo e lo mostra come allegato di ciò che si sta scrivendo. */
export function TalkFileButton({
  file,
  setFile,
  disabled,
}: {
  file?: TalkFile;
  setFile: (f?: TalkFile) => void;
  disabled: boolean;
}) {
  const t = useT();
  const input = useRef<HTMLInputElement>(null);
  const read = useMutation({ mutationFn: guidedApi.readFile, onSuccess: setFile });
  return (
    <>
      <input
        ref={input}
        type="file"
        hidden
        data-testid="talk-file"
        accept=".docx,.odt,.pdf,.txt,.md,.csv,.vtt"
        onChange={(e) => {
          const chosen = e.target.files?.[0];
          e.target.value = "";
          if (chosen) read.mutate(chosen);
        }}
      />
      {file ? (
        <span className="gd-file">
          <span className="min-w-0">{file.name}</span>
          <button type="button" className="gd-link" disabled={disabled} onClick={() => setFile(undefined)}>
            {t("ideaGuide.talk.dropFile")}
          </button>
        </span>
      ) : (
        <button
          type="button"
          className="btn"
          disabled={disabled || read.isPending}
          onClick={() => input.current?.click()}
        >
          {t(read.isPending ? "ideaGuide.talk.reading" : "ideaGuide.talk.file")}
        </button>
      )}
      <ErrorNote error={read.error} />
    </>
  );
}
