// Chi usa un servizio esterno: le applicazioni, dette da una persona o trovate da una pipeline, e le persone.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { EntitySelect } from "../../components/select";
import { environmentName } from "../../components/environments";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import type { External, Use } from "../../api/externalsApi";
import { Sezione, giorno, quando } from "../devsecops/parts";
import { names } from "../reach/parts";
import { useApplicationPath, useExternalActions } from "./data";

/** Chi lo dice e quando: un controllo, con gli ambienti, o una persona. */
function sourceText(u: Use): string {
  if (u.found) {
    const places = u.environments.filter(Boolean).map(environmentName);
    return places.length
      ? tr("externals.used.found", { list: names(places), day: quando(u.last_found) })
      : tr("externals.used.foundBuild", { day: quando(u.last_found) });
  }
  if (u.declared)
    return tr(u.gone_at ? "externals.used.declaredGone" : "externals.used.declared", { day: giorno(u.gone_at) });
  return tr("externals.used.gone", { day: giorno(u.gone_at) });
}

export function UsedBy({ x, manages }: { x: External; manages: boolean }) {
  const t = useT();
  const path = useApplicationPath();
  const { use } = useExternalActions(x.id);
  const [app, setApp] = useState("");
  if (x.state === "ours") return null;
  return (
    <Sezione title={t("externals.d.used")} testid="external-used">
      {x.uses.length === 0 && !x.people && <p className="mt-3 mb-0 text-muted">{t("externals.used.none")}</p>}
      {x.people && <p className="mt-3 mb-0">{x.people}</p>}
      <ul className="m-0 list-none p-0">
        {x.uses.map((u) => (
          <li
            key={u.id}
            className="grid grid-cols-1 gap-x-6 gap-y-1 border-b border-hair py-2.5 md:grid-cols-[minmax(0,1.3fr)_minmax(0,2fr)_auto]"
          >
            <span className="min-w-0 [overflow-wrap:anywhere]">
              <Link to={path(u.key)} className="nome font-semibold">
                {u.title}
              </Link>
              <span className="block text-[12.5px] text-muted">
                {[u.area, u.lead].filter(Boolean).join(" · ") || t("fleet.noArea")}
              </span>
            </span>
            <span className="min-w-0 text-[13.5px]">{sourceText(u)}</span>
            {u.declared && (manages || u.yours) && (
              <button
                type="button"
                className="btn btn-quiet justify-self-start"
                disabled={use.isPending}
                onClick={() => use.mutate({ application: u.id, uses: false })}
              >
                {t("externals.used.remove")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {x.loose.length > 0 && (
        <p className="mt-3 mb-0 text-[13.5px]">{t("externals.used.looseList", { list: names(x.loose) })}</p>
      )}
      {x.hidden && <p className="mt-3 mb-0 text-[13.5px] text-muted">{t("externals.used.hiddenNote")}</p>}
      <ErrorNote error={use.error} />
      {manages && x.state !== "retired" && (
        <form
          className="mt-3 flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            use.mutate({ application: app, uses: true }, { onSuccess: () => setApp("") });
          }}
        >
          <label className="flex min-w-[min(100%,20rem)] flex-col gap-1">
            <span className="label">{t("externals.used.add")}</span>
            <EntitySelect kind="application" noneLabel={t("externals.edit.choose")} value={app} onChange={setApp} />
          </label>
          <button type="submit" className="btn" disabled={!app || use.isPending}>
            {t("externals.used.addDo")}
          </button>
        </form>
      )}
    </Sezione>
  );
}
