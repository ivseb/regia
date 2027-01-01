import { type ReactNode } from "react";
import { Markdown } from "../../components/markdown";
import { type EntryView } from "../../api/portalCatalogApi";
import { useT } from "../../i18n/react";

export function PortalHeader({ path, title, children }: { path: string; title: string; children?: ReactNode }) {
  return (
    <header className="flex flex-col gap-2 px-4 pt-6 pb-4 md:px-7">
      <span className="font-mono text-[11.5px] text-muted">{path}</span>
      <h1 className="m-0 text-[30px] leading-[1.08] font-bold tracking-[-0.02em] md:text-[34px]">{title}</h1>
      {children}
    </header>
  );
}

/** La voce del catalogo accompagna la scelta della bozza e la compilazione. */
export function EntryHeader({ entry }: { entry: EntryView }) {
  const t = useT();
  return (
    <PortalHeader path={`${t("work.portal.path")} / ${entry.label.toLowerCase()}`} title={entry.label}>
      {entry.description && (
        <div className="max-w-2xl text-muted">
          <Markdown text={entry.description} />
        </div>
      )}
    </PortalHeader>
  );
}
