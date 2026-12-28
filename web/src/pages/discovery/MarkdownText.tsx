import { useEffect, useRef } from "react";
import { PageMarkdown } from "../../components/kbMarkdown";
import type { Material } from "../../api/discoveryNotebookApi";
import { findRendered } from "./quotes";

export const isMarkdown = (material: Material) => /\.(md|markdown)$/i.test(material.file_name);

/** L'intervallo della pagina che corrisponde a un pezzo del testo mostrato. */
function rangeOf(root: HTMLElement, from: number, to: number): Range | undefined {
  const range = document.createRange();
  const nodes = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let at = 0;
  let started = false;
  for (let node = nodes.nextNode(); node; node = nodes.nextNode()) {
    const end = at + (node.textContent ?? "").length;
    if (!started && from < end) {
      range.setStart(node, from - at);
      started = true;
    }
    if (started && to <= end) {
      range.setEnd(node, to - at);
      return range;
    }
    at = end;
  }
  return undefined;
}

/**
 * Un file Markdown con titoli, elenchi e tabelle. Le frasi citate si evidenziano sopra il testo già impaginato, perché
 * una citazione può cominciare in una voce e finire in un'altra: senza il supporto del browser si legge lo stesso.
 */
export function MarkdownText({ text, quotes = [], focus }: { text: string; quotes?: string[]; focus?: string }) {
  const box = useRef<HTMLDivElement>(null);
  const all = JSON.stringify(quotes);
  useEffect(() => {
    const root = box.current;
    if (!root) return;
    const shown = root.textContent ?? "";
    const find = (quote: string) => {
      const at = findRendered(shown, quote);
      return at && rangeOf(root, at.from, at.to);
    };
    const target = focus ? find(focus) : undefined;
    target?.startContainer.parentElement?.scrollIntoView({ block: "center" });
    if (!("highlights" in CSS)) return;
    const found = (JSON.parse(all) as string[]).map(find).filter((r) => r !== undefined);
    CSS.highlights.set("discovery-quote", new Highlight(...found));
    CSS.highlights.set("discovery-focus", new Highlight(...(target ? [target] : [])));
    return () => {
      CSS.highlights.delete("discovery-quote");
      CSS.highlights.delete("discovery-focus");
    };
  }, [text, all, focus]);
  return (
    <div className="dn-text" ref={box} data-testid="discovery-markdown">
      <PageMarkdown text={text} compact />
    </div>
  );
}
