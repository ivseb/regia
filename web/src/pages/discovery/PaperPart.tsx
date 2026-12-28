import { useState } from "react";
import type { DocumentPart } from "../../api/discoveryDocumentApi";
import { PageMarkdown } from "../../components/kbMarkdown";
import { Cites } from "./Cites";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { PaperEditor } from "./PaperEditor";
import { documentChange, partTitle, usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

/** L'AI, con il materiale nuovo, scriverebbe un'altra cosa: chi aveva scritto a mano sceglie. */
function Newer({ d, part }: { d: Desk; part: DocumentPart }) {
  const t = usePaper();
  const save = useSaveEntry(d);
  return (
    <div className="ds-inset ds-stack" data-testid="paper-newer">
      <strong>{t("newer")}</strong>
      <div className="dn-prose">
        <PageMarkdown text={part.newer!} compact />
      </div>
      <div className="ds-flex">
        <button
          type="button"
          className="btn"
          disabled={save.busy}
          onClick={() => save.mutate(documentChange("restore", { piece: "part:" + part.key }))}
        >
          {t("newer.take")}
        </button>
        <button
          type="button"
          className="btn"
          disabled={save.busy}
          onClick={() =>
            save.mutate(
              documentChange("part", { key: part.key, title: part.title, text: part.text, before: part.text }),
            )
          }
        >
          {t("newer.keep")}
        </button>
      </div>
      <SaveError error={save.error} />
    </div>
  );
}

/** Una parte del documento: si legge, e chi può modificare la corregge lì dov'è. */
export function PaperPart({ d, part, number }: { d: Desk; part: DocumentPart; number: number }) {
  const t = usePaper();
  const tr = useN();
  const [editing, edit] = useState(false);
  const title = partTitle(t, part);
  return (
    <section className="dn-part ds-stack dn-tight" id={"paper-" + part.key} data-testid="paper-part">
      <div className="ds-line">
        <h2>
          {number}. {title}
        </h2>
        {d.edit && !editing && (
          <button type="button" className="ds-link" aria-label={t("edit", { title })} onClick={() => edit(true)}>
            {tr("edit")}
          </button>
        )}
      </div>
      {editing ? (
        <PaperEditor d={d} part={part} close={() => edit(false)} />
      ) : (
        <>
          <div className="dn-prose" data-paper={part.key}>
            <PageMarkdown text={part.text} />
          </div>
          {part.by && <small>{t("by", { name: part.by })}</small>}
          <Cites d={d} cites={part.cites} />
          {d.edit && part.newer && <Newer d={d} part={part} />}
        </>
      )}
    </section>
  );
}
