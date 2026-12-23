// Configurazione → Collegamenti (/settings/links): come stanno i collegamenti delle applicazioni, la guida per
// collegarne una e, chiusa in fondo, la parte tecnica per chi scrive le pipeline.
import { crumbs } from "../../lib/crumbs";
import type { LinksSearch } from "../../lib/connections";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { ConnectGuide } from "../connections/ConnectGuide";
import { ConnectionHealth } from "../connections/ConnectionHealth";
import { LinksReference } from "./LinksReference";

export function LinksPage({ search, onSearch }: { search: LinksSearch; onSearch: (s: LinksSearch) => void }) {
  const t = useT();
  const guide = !!search.app || !!search.connect;
  return (
    <>
      <PageHeader
        path={crumbs("configuration", "devsecops")}
        title={t("panels.col.titolo")}
        aiuto={t("connections.help")}
      />
      <div
        className="pannello flex max-w-[1320px] min-w-0 flex-col gap-9 px-4 pb-24 md:px-7"
        data-testid="collegamenti"
      >
        {guide ? (
          <ConnectGuide
            key={search.app ?? ""}
            app={search.app ?? ""}
            onApp={(app) => onSearch({ ...search, app: app || undefined, connect: true })}
            onClose={() => onSearch({ state: search.state, mine: search.mine })}
          />
        ) : (
          <ConnectionHealth search={search} onSearch={onSearch} />
        )}
        {!guide && (
          <details data-testid="parte-tecnica">
            <summary className="cursor-pointer text-accent">{t("connections.technical")}</summary>
            <LinksReference />
          </details>
        )}
      </div>
    </>
  );
}
