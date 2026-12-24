import { useState } from "react";
import type { OrgUnitNode } from "../../api";
import { useT } from "../../i18n/react";

/** Il riquadro di un'unità nell'organigramma: prima il nome, poi chi la guida. */
export function UnitCard({
  unit: u,
  big,
  advice,
  selected,
  marked,
  dimmed,
  onOpen,
  onDrop,
}: {
  unit: OrgUnitNode;
  big?: boolean;
  /** Pareri che l'unità dà. */
  advice: string[];
  selected: boolean;
  marked: boolean;
  dimmed: boolean;
  onOpen: () => void;
  /** Lasciare un riquadro su un altro propone lo spostamento; senza, i riquadri non si trascinano. */
  onDrop?: (id: string, parent: string) => void;
}) {
  const t = useT();
  const [over, setOver] = useState(false);
  const edge = selected || over ? "border-accent bg-sel" : marked ? "border-flag" : "border-rule hover:border-accent";
  return (
    <button
      type="button"
      data-unit={u.name}
      aria-pressed={selected}
      className={`grid min-h-11 w-full min-w-0 gap-0.5 rounded-lg border bg-bg px-3 text-left ${big ? "py-3" : "py-2"} ${edge} ${dimmed ? "opacity-45" : ""}`}
      onClick={onOpen}
      draggable={!!onDrop && !u.archived}
      onDragStart={(e) => {
        e.dataTransfer.setData("text/plain", u.id);
        e.dataTransfer.effectAllowed = "move";
      }}
      onDragOver={(e) => {
        if (!onDrop) return;
        e.preventDefault();
        setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={(e) => {
        e.preventDefault();
        setOver(false);
        const id = e.dataTransfer.getData("text/plain");
        if (id && id !== u.id) onDrop?.(id, u.id);
      }}
    >
      <strong className={`break-words ${big ? "text-lg" : "text-[15px]"}`}>{u.name}</strong>
      <span className={`text-[13px] ${u.manager_name ? "" : "text-flag"}`}>
        {u.manager_name || t("organization.chart.noLead")}
      </span>
      {(u.members > 0 || u.archived || u.kind === "program" || u.kind === "team") && (
        <span className="text-[12px] text-muted">
          {[
            u.kind === "program" || u.kind === "team" ? t(`budget.org.kind.${u.kind}`) : "",
            u.archived ? t("budget.org.archived") : "",
            u.members > 0 ? t("budget.org.peopleCount", { count: u.members }) : "",
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      )}
      {advice.length > 0 && (
        <span className="text-[12px] text-accent">{t("organization.chart.gives", { names: advice.join(", ") })}</span>
      )}
    </button>
  );
}
