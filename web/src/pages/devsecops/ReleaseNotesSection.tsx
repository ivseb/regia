// Le note di rilascio: si copiano, si scaricano in Markdown e, con l'AI accesa, si riscrivono per il business. Il testo
// proposto è da rileggere e non si salva.
import { environmentName } from "../../components/environments";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { releasesApi, type ReleaseDetail } from "../../api/releasesApi";
import { notesFileName, releaseNotesMarkdown } from "./releaseNotes";
import { aiApi } from "../../api/aiApi";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { Markdown } from "../../components/markdown";
import { PageMarkdown } from "../../components/kbMarkdown";
import { useT } from "../../i18n/react";

function download(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/markdown;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

function fileName(d: ReleaseDetail, suffix = ""): string {
  return notesFileName(d.release.service, d.release.version, suffix);
}

function CopyButton({ text, testId }: { text: string; testId?: string }) {
  const t = useT();
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn"
      data-testid={testId}
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(() => {
          setDone(true);
          window.setTimeout(() => setDone(false), 2000);
        });
      }}
    >
      {done ? t("releases.copiato") : t("releases.copy")}
    </button>
  );
}

export function Notes({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const md = releaseNotesMarkdown(
    d,
    (k, p) =>
      t(k as Parameters<typeof t>[0], p?.ambiente ? { ...p, ambiente: environmentName(String(p.ambiente)) } : p),
    date,
  );
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false });
  const st = status.data;
  const canRewrite = !!st?.enabled && !!st.features?.drafts && st.budget.state !== "blocked" && d.items.length > 0;
  const [hint, setHint] = useState("");
  // Le note si leggono formattate; il Markdown (quello che si copia e si scarica) a richiesta.
  const [source, setSource] = useState(false);
  const rewrite = useMutation({ mutationFn: () => releasesApi.businessNotes(d.release.id, hint) });
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={t("releases.note.titolo")} data-testid="note-rilascio">
      <SectionTitle
        aside={
          <span className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn"
              aria-pressed={source}
              onClick={() => setSource((v) => !v)}
              data-testid="note-sorgente"
            >
              {t(source ? "releases.note.formatted" : "releases.note.source")}
            </button>
            <CopyButton text={md} testId="copia-note" />
            <button type="button" className="btn" onClick={() => download(fileName(d), md)}>
              {t("releases.download")}
            </button>
          </span>
        }
      >
        {t("releases.note.titolo")}
      </SectionTitle>
      {source ? (
        <pre
          className="m-0 max-h-[420px] overflow-auto whitespace-pre-wrap break-words border border-hair bg-side p-3 font-mono text-[12.5px]"
          data-testid="note-markdown"
        >
          {md}
        </pre>
      ) : (
        <div className="max-h-[420px] overflow-auto border border-hair p-3 text-[13.5px]" data-testid="note-markdown">
          <PageMarkdown text={md} compact />
        </div>
      )}
      {canRewrite && (
        <div className="flex flex-col gap-2" data-testid="note-business">
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-[220px] flex-1 flex-col gap-1 text-[12.5px]">
              <span className="text-muted">{t("releases.business.directions")}</span>
              <input
                className="field min-w-0"
                value={hint}
                maxLength={500}
                onChange={(e) => setHint(e.target.value)}
                placeholder={t("releases.business.esempio")}
              />
            </label>
            <button type="button" className="btn" disabled={rewrite.isPending} onClick={() => rewrite.mutate()}>
              {rewrite.isPending ? t("releases.business.in_progress") : t("releases.business.rewrite")}
            </button>
          </div>
          <ErrorNote error={rewrite.error} />
          {rewrite.data && (
            <div className="flex flex-col gap-2 border border-hair p-3" data-testid="proposta-business">
              <p className="label m-0">{t("releases.business.proposta")}</p>
              <div className="text-[13.5px]">
                <Markdown text={rewrite.data.text} />
              </div>
              <div className="flex flex-wrap gap-2">
                <CopyButton text={rewrite.data.text} />
                <button
                  type="button"
                  className="btn"
                  onClick={() => download(fileName(d, "-business"), rewrite.data.text + "\n")}
                >
                  {t("releases.download")}
                </button>
                <button type="button" className="btn" onClick={() => rewrite.reset()}>
                  {t("releases.business.discard")}
                </button>
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
