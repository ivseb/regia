import { useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { call } from "../../api";
import { discoveryNotebookApi } from "../../api/discoveryNotebookApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { fileTypes } from "./FileUpload";
import { useD, type Result, type Session } from "./model";
import { useN } from "./notebook";

type Refused = { name: string; error: unknown };

/**
 * Crea la Discovery e vi carica i file, uno alla volta. Un file che non entra non ferma gli altri: la Discovery c'è già,
 * quindi si dice quale manca e si prosegue da lì.
 */
function useStart({ tenant }: Session) {
  const cache = useQueryClient();
  const go = useNavigate();
  const [sending, setSending] = useState("");
  const [refused, setRefused] = useState<Refused[]>([]);
  const open = (id: string) => void go({ to: "/discovery", search: { id } });
  const start = useSingleSubmission({
    mutationFn: async ({ text, files }: { text: string; files: File[] }) => {
      const kind = files.length ? "files" : "";
      const { id } = await call<Result>("POST", "/discovery", { action: "create", tenant, text, kind });
      const out: Refused[] = [];
      for (const file of files) {
        setSending(file.name);
        try {
          await discoveryNotebookApi.upload(id, tenant, file, { kind: "document", private: false });
        } catch (error) {
          out.push({ name: file.name, error });
        }
      }
      setSending("");
      return { id, out };
    },
    onSuccess: ({ id, out }) => {
      void cache.invalidateQueries({ queryKey: ["discovery", tenant] });
      void cache.invalidateQueries({ queryKey: ["me"] });
      if (out.length) setRefused(out);
      else open(id);
    },
  });
  return { ...start, sending, refused, open };
}

function Files({ files, change }: { files: File[]; change: (files: File[]) => void }) {
  const t = useD();
  if (!files.length) return null;
  return (
    <ul className="ds-files" aria-label={t("files")}>
      {files.map((f) => (
        <li key={f.name + f.size} className="ds-pill">
          {f.name}
          <button
            type="button"
            className="ds-link"
            aria-label={t("fileRemove") + " " + f.name}
            onClick={() => change(files.filter((x) => x !== f))}
          >
            ×
          </button>
        </li>
      ))}
    </ul>
  );
}

function RefusedFiles({ refused, open }: { refused: Refused[]; open: () => void }) {
  const t = useD();
  return (
    <section className="ds-card ds-stack" role="alert">
      <h2>{t("filesRefused")}</h2>
      {refused.map((f) => (
        <div key={f.name}>
          <strong>{f.name}</strong>
          <ErrorNote error={f.error} />
        </div>
      ))}
      <button type="button" className="btn btn-primary ds-fit" onClick={open}>
        {t("goOn")}
      </button>
    </section>
  );
}

/** Si comincia da un racconto, da qualche file o da entrambi. Il nome non si chiede: lo propone Regia e si cambia dopo. */
export function NewDiscovery({
  session,
  begun,
  close,
}: {
  session: Session;
  /** Appena creata, la prima Discovery compare nell'elenco: il modulo deve restare finché i file non sono entrati. */
  begun: () => void;
  /** Assente quando è la prima: non c'è un elenco a cui tornare. */
  close?: () => void;
}) {
  const t = useD();
  const n = useN();
  const picker = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const start = useStart(session);
  const id = start.data?.id;
  if (id && start.refused.length) return <RefusedFiles refused={start.refused} open={() => start.open(id)} />;
  return (
    <form
      className="ds-card ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        begun();
        start.mutate({ text: text.trim(), files });
      }}
    >
      <div>
        <h2 id="discovery-start">{t("goal")}</h2>
        <p id="discovery-start-hint">{t("goalHint")}</p>
      </div>
      <textarea
        className="field"
        aria-labelledby="discovery-start"
        aria-describedby="discovery-start-hint"
        rows={5}
        maxLength={2400}
        placeholder={t("goalPlaceholder")}
        value={text}
        onChange={(ev) => setText(ev.target.value)}
      />
      <input
        ref={picker}
        type="file"
        hidden
        multiple
        aria-label={t("files")}
        accept={fileTypes}
        onChange={(ev) => {
          const added = [...(ev.target.files ?? [])];
          ev.target.value = "";
          setFiles([...files, ...added.filter((a) => !files.some((f) => f.name === a.name && f.size === a.size))]);
        }}
      />
      <Files files={files} change={setFiles} />
      <div className="ds-line">
        <div className="ds-flex">
          <button type="button" className="btn" disabled={start.isPending} onClick={() => picker.current?.click()}>
            {t("filesAdd")}
          </button>
          <small>{start.sending ? n("file.busy", { name: start.sending }) : t("onlyYou")}</small>
        </div>
        <div className="ds-flex">
          {close && (
            <button type="button" className="btn" disabled={start.isPending} onClick={close}>
              {t("cancel")}
            </button>
          )}
          <button className="btn btn-primary" disabled={start.isPending || (!text.trim() && !files.length)}>
            {t("create")}
          </button>
        </div>
      </div>
      <ErrorNote error={start.error} />
    </form>
  );
}
