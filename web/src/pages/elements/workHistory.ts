import { loc } from "../../i18n/format";
import type { HistoryEntry } from "./historyText";

export function workLine({ h, field, added, removed }: HistoryEntry): string {
  const ref = (v: Record<string, unknown> | null) => (v?.key ? `${String(v.key)} ${String(v.title ?? "")}`.trim() : "");
  const mins = (m: unknown) => {
    const n = Number(m) || 0;
    return (
      [Math.floor(n / 60) ? `${Math.floor(n / 60)}h` : "", n % 60 ? `${n % 60}m` : ""].filter(Boolean).join(" ") || "0h"
    );
  };
  switch (field) {
    case "assignee":
      return added?.name ? h("workAssigned", { name: String(added.name) }) : h("workUnassigned");
    case "sprint":
      return added
        ? h("workSprint", { ref: ref(added) })
        : removed
          ? h("workBacklogWas", { ref: ref(removed) })
          : h("workBacklog");
    case "sprint.update":
      return h("workSprintUpdate");
    case "parent":
      return added ? h("workParent", { ref: ref(added) }) : h("workNoParent");
    case "epic":
      return h("workEpic", { epic: String(added?.epic ?? "") });
    case "due":
      return added?.date
        ? h("workDue", { date: new Date(String(added.date) + "T00:00:00").toLocaleDateString(loc()) })
        : h("workNoDue");
    case "labels":
      return h("workLabels");
    case "space":
      return h("workSpace", { space: String(added?.space ?? ""), key: String(removed?.key ?? "") });
    case "type":
      return h("workType", { type: String(added?.type ?? added?.name ?? "") });
    case "time":
      return h("workTime", {
        time: mins(added?.minutes),
        date: new Date(String(added?.date) + "T00:00:00").toLocaleDateString(loc()),
      });
    case "time.removed":
      return h("workTimeRemoved");
    default:
      return h("workDefault");
  }
}
