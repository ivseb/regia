// I documenti che tengono chiuso il cancello di una fase, ciascuno con il collegamento alla sua pagina.
import { Link } from "@tanstack/react-router";
import { ApiError } from "../../api";
import type { MissingDoc } from "../../api/projectsApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

export function GateDocuments({ items }: { items: MissingDoc[] }) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
      {items.map((d, i) => (
        <li key={d.name + i} className="[overflow-wrap:anywhere]">
          {d.page_key ? (
            <Link to="/documents/$key" params={{ key: d.page_key }} className="text-accent underline">
              {d.name}
            </Link>
          ) : (
            d.name
          )}
          {d.author && <span className="text-muted"> · {t("projects.autoGate.author", { name: d.author })}</span>}
        </li>
      ))}
    </ul>
  );
}

/** Il rifiuto della richiesta del cancello, con i documenti da completare cliccabili quando il server li elenca. */
export function AskError({ error }: { error: unknown }) {
  const t = useT();
  const p = error instanceof ApiError ? error.params : undefined;
  const names = typeof p?.doc_names === "string" ? p.doc_names.split("\n") : [];
  const pages = typeof p?.doc_pages === "string" ? p.doc_pages.split("\n") : [];
  if (names.length === 0) return <ErrorNote error={error} />;
  return (
    <div
      role="alert"
      className="flex flex-col gap-1 border-l-[3px] border-flag pl-3 text-[13px]"
      data-testid="cancello-mancano"
    >
      <span className="font-semibold">{t("projects.fasi.gate.missingDocs", { count: names.length })}</span>
      <GateDocuments items={names.map((name, i) => ({ name, page_key: pages[i] }))} />
    </div>
  );
}
