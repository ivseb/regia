import { useState } from "react";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { PlanItemView } from "../../api/projectsApi";
import { Row } from "./PlanItemFields";

type DateProps = { item: PlanItemView; busy: boolean; onSave: (start: string, end: string) => void };

/** Inizio e fine della voce, scritti a mano (anche nel passato): salvano con la stessa chiamata del Gantt. */
export function DatesRow(props: DateProps) {
  const { item } = props;
  return <DateFields key={[item.id, item.start, item.end].join(":")} {...props} />;
}

function DateFields({ item, busy, onSave }: DateProps) {
  const t = useT();
  const [start, setStart] = useState(item.start ?? "");
  const [end, setEnd] = useState(item.end ?? "");
  const can = item.can_edit || item.can_update;
  const unchanged = start === (item.start ?? "") && end === (item.end ?? "");
  const half = (start === "") !== (end === "");
  const inverted = start !== "" && end !== "" && end < start;
  const msg = half ? t("projects.governance.dates.both") : inverted ? t("projects.governance.dates.order") : null;
  return (
    <Row
      label={`${t("projects.governance.dates.start")} / ${t("projects.governance.dates.end")}`}
      help={can ? t("projects.governance.dates.help") : undefined}
    >
      <form
        className="flex flex-wrap items-end gap-2"
        data-testid="date-voce"
        onSubmit={(e) => {
          e.preventDefault();
          if (!msg && start && end && !unchanged) onSave(start, end);
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("projects.governance.dates.start")}</span>
          <input
            type="date"
            className="field w-44"
            disabled={!can || busy}
            value={start}
            onChange={(e) => setStart(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("projects.governance.dates.end")}</span>
          <input
            type="date"
            className="field w-44"
            disabled={!can || busy}
            value={end}
            onChange={(e) => setEnd(e.target.value)}
          />
        </label>
        {can && (
          <button type="submit" className="btn touch-44" disabled={busy || unchanged || !!msg || !start || !end}>
            {t("projects.governance.dates.save")}
          </button>
        )}
        {msg && (
          <span role="status" className="basis-full text-[12.5px] text-danger">
            {msg}
          </span>
        )}
      </form>
    </Row>
  );
}

export function MilestoneRows({
  item,
  busy,
  onDate,
  onContractual,
}: {
  item: PlanItemView;
  busy: boolean;
  onDate: (d: string) => void;
  onContractual: (v: boolean) => void;
}) {
  const t = useT();
  const day = item.end ?? item.start ?? "";
  const reached = item.state_category === "done";
  return (
    <>
      <Row label={t("projects.voci.milestone.date")}>
        <input
          type="date"
          className="field w-44"
          aria-label={t("projects.voci.milestone.date")}
          disabled={!(item.can_edit || item.can_update) || busy}
          value={day}
          onChange={(e) => e.target.value && e.target.value !== day && onDate(e.target.value)}
        />
      </Row>
      <Row label={t("projects.voci.milestone.contractual")}>
        <input
          type="checkbox"
          className="size-5 accent-[var(--accent)]"
          aria-label={t("projects.voci.milestone.contractual")}
          disabled={!item.can_edit || busy}
          checked={item.contractual}
          onChange={(e) => onContractual(e.target.checked)}
        />
      </Row>
      <Row label={item.state}>
        <span className={reached ? "text-ok" : "text-muted"}>
          {reached
            ? t("projects.voci.milestone.reached", { date: date(day) })
            : t("projects.voci.milestone.notReached")}
        </span>
      </Row>
    </>
  );
}
