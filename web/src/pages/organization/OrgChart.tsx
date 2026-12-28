import { useState } from "react";
import { Link } from "@tanstack/react-router";
import type { OrgUnitNode } from "../../api";
import type { AdviceArea } from "../../api/reviewsApi";
import { useT } from "../../i18n/react";
import { countBelow, type Branch, type OrgLayout } from "./orgTree";
import { UnitCard } from "./UnitCard";

// Oltre queste unità i livelli più bassi partono chiusi: la pagina deve restare leggibile a colpo d'occhio.
const OPEN_ALL_UNDER = 60;

type Props = {
  /** Il nome dell'elenco quando mostra solo una parte dell'organigramma. */
  label?: string;
  layout: OrgLayout;
  total: number;
  areas: AdviceArea[];
  selected?: string;
  /** Unità da evidenziare; se ce ne sono, le altre si attenuano. */
  marked: Set<string>;
  forcedOpen: Set<string>;
  onOpen: (id: string) => void;
  onDrop?: (id: string, parent: string) => void;
};

/** L'organigramma: la società in alto, le divisioni in colonna, i reparti impilati sotto ognuna. */
export function OrgChart(props: Props) {
  const t = useT();
  const { layout } = props;
  const [toggled, setToggled] = useState<Map<string, boolean>>(new Map());
  const isOpen = (b: Branch, level: number) =>
    props.forcedOpen.has(b.unit.id) || (toggled.get(b.unit.id) ?? (level < 1 || props.total <= OPEN_ALL_UNDER));
  const toggle = (id: string, open: boolean) => setToggled((m) => new Map(m).set(id, open));

  const card = (u: OrgUnitNode, big = false) => (
    <UnitCard
      unit={u}
      big={big}
      advice={props.areas.filter((a) => a.needed && a.unit_id === u.id).map((a) => a.name)}
      selected={props.selected === u.id}
      marked={props.marked.has(u.id)}
      dimmed={props.marked.size > 0 && !props.marked.has(u.id)}
      onOpen={() => props.onOpen(u.id)}
      onDrop={props.onDrop}
    />
  );
  const below = (b: Branch, level: number) =>
    b.children.length > 0 && (
      <>
        {level > 0 && !props.forcedOpen.has(b.unit.id) && (
          <button
            type="button"
            className="touch-44 ml-4 justify-self-start text-[12.5px] text-accent underline"
            aria-expanded={isOpen(b, level)}
            aria-label={t(isOpen(b, level) ? "budget.org.collapse" : "budget.org.expand", { name: b.unit.name })}
            onClick={() => toggle(b.unit.id, !isOpen(b, level))}
          >
            {isOpen(b, level)
              ? t("organization.chart.hideBelow")
              : t("organization.chart.showBelow", { count: countBelow(b) })}
          </button>
        )}
        {isOpen(b, level) && (
          <ul className="m-0 ml-4 grid list-none gap-2 border-l-2 border-hair p-0 pl-3">
            {b.children.map((c) => (
              <li key={c.unit.id} className="grid min-w-0 gap-2">
                {card(c.unit)}
                {below(c, level + 1)}
              </li>
            ))}
          </ul>
        )}
      </>
    );
  const columns = (branches: Branch[], label: string) => (
    <ul
      aria-label={label}
      className="m-0 grid list-none grid-cols-1 items-start gap-4 p-0 sm:grid-cols-[repeat(auto-fill,minmax(250px,1fr))]"
    >
      {branches.map((b) => (
        <li key={b.unit.id} className="grid min-w-0 gap-2">
          {card(b.unit)}
          {below(b, 0)}
        </li>
      ))}
    </ul>
  );

  if (layout.companies.length + layout.loose.length === 0) return null;
  return (
    <section aria-label={props.label ?? t("organization.chart.title")} className="grid min-w-0 gap-8">
      {layout.companies.map((c) => (
        <div key={c.unit.id} className="grid min-w-0 gap-4">
          <div className="max-w-xl">{card(c.unit, true)}</div>
          {c.children.length > 0 && columns(c.children, c.unit.name)}
        </div>
      ))}
      {layout.loose.length > 0 && (
        <div className="grid min-w-0 gap-3">
          {layout.companies.length > 0 && <h2 className="label m-0 text-muted">{t("organization.chart.loose")}</h2>}
          {columns(layout.loose, props.label ?? t("organization.chart.loose"))}
        </div>
      )}
      {layout.suppliers > 0 && (
        <Link to="/settings/suppliers" className="justify-self-start text-[13px]">
          {t("organization.chart.suppliers", { count: layout.suppliers })}
        </Link>
      )}
    </section>
  );
}
