// «Azioni» (/devsecops/actions): tutto ciò che è stato chiesto, diviso per ciò che serve adesso. Prima ciò che aspetta chi
// guarda, poi ciò che è in ritardo, ciò che deve confermare un controllo, ciò che va avanti da solo e ciò che è finito.
import { useDeferredValue } from "react";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { actionAreas, byTurn, chosen, entries, type ActionsSearch } from "../../lib/actions";
import type { Actions } from "../../api/actionsApi";
import { Panel } from "../devsecops/parts";
import { GroupHead } from "../fleet/parts";
import { DecisionToast, useDecisions, type Decisions } from "../posture/useDecisions";
import { Labelled } from "../reach/parts";
import { ActionList } from "./ActionList";
import { useActions } from "./data";

type Props = { search: ActionsSearch; onSearch: (s: ActionsSearch) => void };

export function ActionsPage({ search, onSearch }: Props) {
  const t = useT();
  const q = useActions();
  const d = useDecisions();
  return (
    <Panel title={t("actions.title")} aiuto={t("actions.help")} testid="actions">
      <ErrorNote error={q.error ?? d.error} />
      {q.isPending && <Loading rows={6} />}
      {q.data && <View o={q.data} d={d} search={search} onSearch={onSearch} />}
      <DecisionToast d={d} />
    </Panel>
  );
}

function View({ o, d, search, onSearch }: Props & { o: Actions; d: Decisions }) {
  const t = useT();
  const late = useDeferredValue(search);
  const all = entries(o);
  const shown = chosen(all, late);
  const groups = byTurn(shown);
  const count = (turn: string) => groups.find((g) => g.turn === turn)?.items.length ?? 0;
  const open = shown.length - count("closed");
  if (all.length === 0)
    return (
      <p className="m-0 max-w-[75ch]">
        {t("actions.empty")} <Link to="/devsecops/applications">{t("actions.emptyGo")}</Link>
      </p>
    );
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <Filters all={actionAreas(all)} search={search} onSearch={onSearch} />
      <p className="m-0 text-[17px] font-semibold" role="status">
        {t("actions.open", { count: open })} {count("you") > 0 && t("actions.openYou", { count: count("you") })}{" "}
        {count("closed") > 0 && t("actions.openClosed", { count: count("closed") })}
      </p>
      {shown.length === 0 && <p className="m-0 text-muted">{t("actions.nothing")}</p>}
      {groups.map((g) => (
        <section
          key={g.turn}
          aria-label={t(`actions.g.${g.turn}`)}
          data-testid={`turn-${g.turn}`}
          className="flex min-w-0 flex-col"
        >
          <GroupHead
            title={t(`actions.g.${g.turn}`)}
            note={t(`actions.g.${g.turn}Note`)}
            hot={g.turn === "you" || g.turn === "late"}
          />
          <ActionList items={g.items} now={o.at} d={d} secures={o.secures} first={g.turn === "you" ? 20 : 8} />
        </section>
      ))}
    </div>
  );
}

function Filters({ all, search, onSearch }: Props & { all: { id: string; name: string }[] }) {
  const t = useT();
  const set = (next: ActionsSearch) => onSearch({ ...search, ...next });
  return (
    <div
      role="group"
      aria-label={t("posture.f.region")}
      className="flex flex-wrap items-end gap-3 max-sm:[&>label]:basis-[calc(50%-6px)] [&>label]:!min-w-0 [&>label]:flex-none"
    >
      <Labelled label={t("fleet.f.find")}>
        <input
          type="search"
          className="field sm:w-72"
          placeholder={t("actions.f.findHint")}
          value={search.q ?? ""}
          onChange={(e) => set({ q: e.target.value || undefined })}
        />
      </Labelled>
      {(all.length > 1 || search.area) && (
        <Labelled label={t("fleet.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("fleet.f.all")}</option>
            {all.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      <Labelled label={t("actions.f.by")}>
        <Select
          className="field"
          value={search.by ?? ""}
          onChange={(e) => set({ by: e.target.value === "me" ? "me" : undefined })}
        >
          <option value="">{t("actions.f.byAll")}</option>
          <option value="me">{t("actions.f.byMe")}</option>
        </Select>
      </Labelled>
      {(search.q || search.area || search.by) && (
        <button type="button" className="btn btn-quiet" onClick={() => onSearch({})}>
          {t("fleet.f.clear")}
        </button>
      )}
    </div>
  );
}
