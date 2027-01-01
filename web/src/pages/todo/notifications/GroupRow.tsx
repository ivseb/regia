import { useState } from "react";
import type { Notification } from "../../../api";
import { ElementTitle } from "../../../components/ui";
import { Link } from "@tanstack/react-router";
import { useT } from "../../../i18n/react";
import { Describe } from "./Describe";
import { NotificationRow } from "./NotificationRow";
import { usePortalOnly } from "./NotificationText";
import { type Group, PORTAL_GROUP, portalPhase, str } from "./groups";

/**
 * «3 passaggi, ultimo: Accettato» per le fasi; altrimenti il numero di avvisi. Nel portale l'ultimo
 * passaggio a parole del richiedente: «È tornata da te», «Approvata», «Respinta».
 */
function groupSummary(g: Group, t: ReturnType<typeof useT>, portal: boolean): string {
  if (g.bundle) return t("portal.notif.movedMany", { count: g.items.length, to: g.bundle.to });
  const phases = g.items.filter((n) => n.kind === "phase");
  if (phases.length > 1 && phases.length === g.items.length) {
    if (portal) return t(PORTAL_GROUP[portalPhase(phases[0].payload)], { to: str(phases[0].payload.to) });
    return t("todo.act.phases", { count: phases.length, last: str(phases[0].payload.to) });
  }
  return t("todo.act.group", { count: g.items.length });
}

export function GroupRow({
  g,
  silenced,
  onOpen,
  onSilence,
}: {
  g: Group;
  silenced: boolean;
  onOpen: (n: Notification) => void;
  onSilence: (g: Group, on: boolean) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const portal = usePortalOnly();
  if (g.items.length === 1 && !g.key) return <NotificationRow n={g.items[0]} onOpen={onOpen} />;
  const single = g.items.length === 1;
  const unread = g.items.some((n) => !n.read_at);
  const expanded = single || open;
  const details = expanded && (
    <ol className="m-0 list-none p-0">
      {g.items.map((n) => (
        <NotificationRow key={n.id} n={n} onOpen={onOpen} />
      ))}
    </ol>
  );
  const toggle = (
    <button className="btn py-1 text-[12.5px]" aria-expanded={open} onClick={() => setOpen(!open)}>
      {open ? t("todo.act.hide") : t("todo.act.show")}
    </button>
  );
  if (g.bundle) {
    return (
      <li className="border-b border-hair" data-testid="notifiche-raggruppo">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 md:px-7">
          <span className={`size-2 shrink-0 ${unread ? "bg-accent" : ""}`} aria-hidden="true" />
          <span className={`min-w-0 flex-[1_1_200px] break-words font-medium ${unread ? "" : "text-muted"}`}>
            {groupSummary(g, t, portal)}
          </span>
          {toggle}
        </div>
        {details}
      </li>
    );
  }
  // Silenzia vale per l'elemento e tace solo gli avvisi informativi, mai ciò che chiede un'azione.
  const silence = !!g.key && !!g.elementId && (
    <button
      className="btn btn-quiet py-1 text-[12.5px]"
      aria-label={silenced ? t("todo.act.unsilenceSpacing", { key: g.key }) : t("todo.act.silenceAria", { key: g.key })}
      onClick={() => onSilence(g, !silenced)}
    >
      {silenced ? t("todo.act.unsilence") : t("todo.act.silence")}
    </button>
  );
  return (
    <li className="border-b border-hair">
      {!single && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 md:px-7">
          <span className={`size-2 shrink-0 ${unread ? "bg-accent" : ""}`} aria-hidden="true" />
          <Link
            to={g.type === "page" ? "/documents/$key" : "/e/$key"}
            params={{ key: g.key }}
            className="shrink-0 font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
          >
            {g.key}
          </Link>
          <span className="min-w-0 flex-[1_1_200px] break-words font-medium">
            <ElementTitle type={g.type} title={g.title} />
          </span>
          <span className="min-w-0 flex-[1_1_160px] text-[12.5px] text-muted">
            {groupSummary(g, t, portal)}
            {/* Il titolo del gruppo dice l'ultimo fatto, non solo quanti avvisi sono. */}
            {!g.items.every((n) => n.kind === "phase") && (
              <>
                {" · "}
                {t("portal.notif.last")} <Describe n={g.items[0]} />
              </>
            )}
          </span>
          <span className="flex shrink-0 gap-2">
            {toggle}
            {silence}
          </span>
        </div>
      )}
      {details}
      {single && silence && (
        <div className="flex flex-wrap items-center gap-2 px-4 pb-2 md:px-7">
          {silence}
          {silenced && <span className="text-[12px] text-muted">{t("todo.act.silencedHint")}</span>}
        </div>
      )}
      {!single && silenced && (
        <p className="m-0 px-4 pb-2 text-[12px] text-muted md:px-7">{t("todo.act.silencedHint")}</p>
      )}
    </li>
  );
}
