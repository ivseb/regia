import { createContext, useContext } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Notification, NotificationKind } from "../../../api";
import { ElementTitle } from "../../../components/ui";
import { fmtTime } from "../../../i18n/format";
import { SECTION_ID } from "../TodoParts";
import { Link } from "@tanstack/react-router";
import { todoApi } from "../../../api/todoApi";
import { useT } from "../../../i18n/react";
import { ModuleChip, type UiModule } from "../../../components/moduleIcon";
import { Describe } from "./Describe";
import { NotificationLink } from "./NotificationLink";
import { str } from "./groups";

/** Modulo di provenienza di una notifica, ricavato dal tipo di avviso (nessuno per commenti e menzioni). */
function moduleOfKind(kind: NotificationKind): UiModule | undefined {
  switch (kind) {
    case "phase":
    case "approval":
    case "referent":
    case "org":
    case "meeting":
      return "demand";
    case "review":
      return "arch";
    case "requirement":
    case "risk":
    case "sla":
      return "grc";
    case "document":
      return "knowledge";
    case "vulnerability":
      return "devsecops";
    case "budget":
    case "report":
      return "budget";
    case "timesheet":
    case "project":
      return "work";
    case "ai":
      return "platform";
    default:
      return undefined;
  }
}

/**
 * Gli avvisi che corrispondono a un'azione ancora aperta in «Da fare» (stessa decisione, stessa settimana di timesheet
 * da approvare, stessa modifica da approvare, stessa menzione non letta): dicono la sezione dove si trova.
 */
export const InTodo = createContext<(n: Notification) => string | null>(() => null);

export function useInTodo(enabled: boolean): (n: Notification) => string | null {
  const todo = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo, enabled, staleTime: 30_000 });
  const d = todo.data;
  return (n) => {
    if (!d) return null;
    if (n.kind === "approval" && n.element_key && d.decisions.some((x) => x.element_key === n.element_key))
      return SECTION_ID.decisions;
    if (
      n.kind === "approval" &&
      !n.element_key &&
      !n.read_at &&
      d.decisions.some((x) => !x.element_key && x.title === n.payload.title)
    )
      return SECTION_ID.decisions;
    if (
      n.kind === "timesheet" &&
      n.payload.event === "submitted" &&
      d.time.some(
        (w) => w.kind === "approve" && w.week === str(n.payload.week) && w.member_id === str(n.payload.member_id),
      )
    )
      return SECTION_ID.time;
    if (n.kind === "config_change" && d.config_proposals.some((p) => p.id === str(n.payload.proposal_id)))
      return SECTION_ID.config;
    if (n.kind === "mention" && !n.read_at && d.mentions.some((m) => m.id === n.id)) return SECTION_ID.mentions;
    return null;
  };
}

export function NotificationRow({ n, onOpen }: { n: Notification; onOpen: (n: Notification) => void }) {
  const t = useT();
  const unread = !n.read_at;
  const excerpt = str(n.payload.excerpt);
  const mod = moduleOfKind(n.kind);
  const body = (
    <>
      <span className={`mt-1.5 size-2 shrink-0 ${unread ? "bg-accent" : ""}`} aria-hidden="true" />
      {/* Il testo per i lettori di schermo si aggiunge al nome del link, non lo sostituisce
          (prima si sentiva solo l'etichetta, senza il testo della notifica). */}
      {unread && <span className="sr-only">{t("work.notifications.unreadSr")}</span>}
      {mod && <ModuleChip module={mod} size="sm" className="mt-0.5 shrink-0" />}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={unread ? "" : "text-muted"}>
          <Describe n={n} />
        </span>
        {n.title && (
          <span className="min-w-0 text-[12.5px] break-words text-muted">
            <ElementTitle type={n.type} title={n.title} />
          </span>
        )}
        {excerpt && <span className="min-w-0 text-[12.5px] break-words text-muted">«{excerpt}»</span>}
      </span>
      <time dateTime={n.created_at} className="shrink-0 font-mono text-[11.5px] text-muted tabular">
        {fmtTime(n.created_at)}
      </time>
    </>
  );
  const where = useContext(InTodo)(n);
  return (
    <li className="border-b border-hair">
      <NotificationLink n={n} onOpen={onOpen}>
        {body}
      </NotificationLink>
      {where && (
        <p className="m-0 px-4 pb-2 text-[12.5px] md:pl-[3.25rem] md:pr-7">
          <Link
            to="/todo"
            hash={where}
            className="touch-44 inline-flex items-center font-semibold text-accent underline md:min-h-0"
          >
            {t("notifications.activity.inDaFare")}
          </Link>
        </p>
      )}
    </li>
  );
}
