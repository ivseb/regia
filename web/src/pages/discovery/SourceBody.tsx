import { useEffect, useRef, useState, type ReactNode } from "react";
import type { SourceText } from "../../api/discoveryNotebookApi";
import { readingOf, useA, useSuggestions } from "./assistant";
import { Findings, hasFindings } from "./Findings";
import { isMarkdown, MarkdownText } from "./MarkdownText";
import { materialOf } from "./notebook";
import { markQuotes } from "./quotes";
import type { Desk, Source } from "./model";

/** Il testo originale, con in evidenza le frasi da cui è stato ricavato qualcosa. */
function OriginalText({ d, source, text, focus }: { d: Desk; source: Source; text: SourceText; focus?: string }) {
  const t = useA();
  const list = useSuggestions(d, source, true);
  const target = useRef<HTMLElement | null>(null);
  const used = (list.data?.items ?? []).filter((x) => x.state !== "discarded" || x.quote === focus);
  const pieces = markQuotes(
    text.body ?? "",
    used.map((x) => x.quote),
  );
  const markdown = isMarkdown(materialOf(d, source.id));
  const marked = pieces.some((p) => p.quote);
  useEffect(() => {
    if (focus && marked && !markdown) target.current?.scrollIntoView({ block: "center" });
  }, [focus, marked, markdown]);
  if (markdown)
    return (
      <>
        {marked && <small>{t("text.marked")}</small>}
        <MarkdownText text={text.body ?? ""} quotes={used.map((x) => x.quote)} focus={focus} />
      </>
    );
  return (
    <>
      {marked && <small>{t("text.marked")}</small>}
      <div className="ds-read dn-text">
        {pieces.map((p, i) =>
          p.quote ? (
            <mark key={i} ref={p.quote === focus ? target : undefined} data-focus={p.quote === focus || undefined}>
              {p.text}
            </mark>
          ) : (
            p.text
          ),
        )}
      </div>
    </>
  );
}

/** Un documento o una trascrizione: da una parte che cosa ne è uscito, dall'altra il testo per intero. */
export function SourceBody({
  d,
  source,
  text,
  tools,
}: {
  d: Desk;
  source: Source;
  text: SourceText;
  /** I comandi sul testo, sotto il testo stesso. */
  tools?: ReactNode;
}) {
  const t = useA();
  const reading = readingOf(d, source.id);
  const [picked, pick] = useState<"findings" | "text">();
  const [focus, look] = useState<string>();
  // Finché nessuno l'ha fatto leggere c'è solo il testo, con sopra il comando per farlo.
  if (!reading)
    return (
      <>
        {hasFindings(d, source, text.body ?? "") && <Findings d={d} source={source} />}
        {isMarkdown(materialOf(d, source.id)) ? (
          <MarkdownText text={text.body ?? ""} />
        ) : (
          <div className="ds-read dn-text">{text.body}</div>
        )}
        {tools}
      </>
    );
  const tab = picked ?? "findings";
  return (
    <>
      <div className="ds-tabs" role="group" aria-label={t("tabs")}>
        {(["findings", "text"] as const).map((k) => (
          <button type="button" key={k} aria-pressed={tab === k} onClick={() => pick(k)}>
            {t(`tab.${k}`)}
          </button>
        ))}
      </div>
      {tab === "findings" ? (
        <Findings
          d={d}
          source={source}
          show={(quote) => {
            look(quote);
            pick("text");
          }}
        />
      ) : (
        <>
          <OriginalText d={d} source={source} text={text} focus={focus} />
          {tools}
        </>
      )}
    </>
  );
}
