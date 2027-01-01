import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Markdown } from "../../components/markdown";
import { type EntryView } from "../../api/portalCatalogApi";
import { type Portal } from "../../api/reportApi";
import { SectionTitle } from "../../components/ui";
import { CatalogIcon } from "./PortalForm";
import { useT } from "../../i18n/react";

/** La ricerca nel catalogo serve da questo numero di voci in su: con poche voci basta guardarle. */
export const CATALOG_SEARCH_FROM = 6;

/** Il catalogo: una carta per voce (nome, descrizione, icona, categoria), con la ricerca quando le voci sono molte. */
export function Catalog({ portal }: { portal: Portal }) {
  const t = useT();
  const [search, setSearch] = useState("");
  const needle = search.trim().toLowerCase();
  const shown = portal.entries.filter(
    (e) => !needle || `${e.label} ${e.description} ${e.category}`.toLowerCase().includes(needle),
  );
  const groups = [...new Set(shown.map((e) => e.category))];
  if (portal.entries.length === 0) return <p className="m-0 text-muted">{t("work.portal.noTypes")}</p>;
  return (
    <section
      id="catalogo-portale"
      tabIndex={-1}
      className="flex scroll-mt-20 flex-col gap-4"
      aria-label={t("portal.home.choose")}
    >
      <SectionTitle>{t("portal.home.choose")}</SectionTitle>
      {portal.entries.length >= CATALOG_SEARCH_FROM && (
        <input
          type="search"
          className="field max-w-md"
          aria-label={t("work.catalogo.search")}
          placeholder={t("work.catalogo.searchPlaceholder")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
      )}
      {shown.length === 0 && (
        <p role="status" className="m-0 text-muted">
          {t("work.catalogo.noMatch", { text: search.trim() })}
        </p>
      )}
      {groups.map((cat) => (
        <div key={cat} className="flex flex-col gap-2">
          {groups.length > 1 && <h3 className="label m-0 text-muted">{cat || t("work.catalogo.other")}</h3>}
          <ul className="m-0 grid list-none grid-cols-1 gap-3 p-0 sm:grid-cols-2">
            {shown
              .filter((e) => e.category === cat)
              .map((e) => (
                <EntryCard key={e.key} entry={e} />
              ))}
          </ul>
        </div>
      ))}
    </section>
  );
}

function EntryCard({ entry }: { entry: EntryView }) {
  const t = useT();
  return (
    <li className="ux-panel flex flex-col gap-3">
      <div className="flex items-start gap-3">
        <span className="mt-0.5 text-accent">
          <CatalogIcon name={entry.icon} />
        </span>
        <div className="flex min-w-0 flex-col gap-0.5">
          <h4 className="m-0 text-[16px] font-semibold">{entry.label}</h4>
          {entry.description && (
            <div className="text-[13.5px] text-muted">
              <Markdown text={entry.description} />
            </div>
          )}
        </div>
      </div>
      {/* Un solo pulsante: se c'è una bozza di questa voce, «Inizia» chiede se riprenderla (e le bozze stanno in «Bozze da completare»). */}
      <Link
        to="/portal/new"
        search={{ kind: entry.key }}
        aria-label={t("work.catalogo.startNamed", { name: entry.label })}
        className="btn btn-primary self-start no-underline"
      >
        {t("work.portal.start")}
      </Link>
    </li>
  );
}
