import { fromQuery } from "../../../lib/posture";
import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import type { Notification } from "../../../api";
import { AccessNotifLink } from "../../access/notif";
import { str } from "./groups";

/** Un avviso che nomina un'applicazione ne apre la scheda; la sicurezza apre la sua pagina quando deve decidere lì. */
const opensReach = ({ payload: p }: Notification) =>
  p.event === "apps_opened" || (p.event === "app_opened" && !!p.security && !!p.waiting);
const opensSecrets = ({ payload: p }: Notification) =>
  p.event === "apps_secrets" || (p.event === "app_secrets" && !!p.security);
/** La riga di «Sicurezza in sintesi» che un avviso apre. */
function postureLine({ payload: p }: Notification): "unapproved" | "exploited" | "expiring" | undefined {
  if (p.event === "releases_unapproved" || (p.event === "release_unapproved" && p.security)) return "unapproved";
  // Un rischio accettato non è fra i problemi da correggere: si apre dove si può decidere di nuovo.
  if (p.event === "app_exploited" && p.security && p.accepted) return "expiring";
  if (p.event === "apps_exploited" || (p.event === "app_exploited" && p.security)) return "exploited";
  return undefined;
}
const APP_TABS: Record<string, "production" | "gate"> = {
  app_opened: "production",
  release_unapproved: "gate",
};

/** Una richiesta della sicurezza: chi l'ha fatta la segue in «Azioni», chi ne risponde fra le sue applicazioni. */
function opensActions({ kind, payload: p }: Notification): "/devsecops/actions" | "/my-applications" | undefined {
  const event = str(p.event);
  if (kind !== "vulnerability" || !(event.startsWith("action_") || event === "security_answer")) return undefined;
  return p.security || event === "action_time" || event === "security_answer"
    ? "/devsecops/actions"
    : "/my-applications";
}
/** Gli avvisi che si aprono nella pagina dei collegamenti. */
const LINK_EVENTS = ["connection_stopped", "connections_stopped", "pipeline_key_soon", "pipeline_key_ended"];

/** Alcuni avvisi si aprono sul lavoro, altri nella pagina in cui vanno risolti. */
export function NotificationLink({
  n,
  onOpen,
  children,
}: {
  n: Notification;
  onOpen: (n: Notification) => void;
  children: ReactNode;
}) {
  const props = {
    className: "flex items-start gap-3 px-4 py-2.5 md:px-7 no-underline text-fg hover:bg-sel/60",
    onClick: () => onOpen(n),
    children,
  };
  const event = str(n.payload.event);
  if (n.kind === "ai" && event === "wiki_failed") return <Link to="/profile/wiki" {...props} />;
  if (n.kind === "ai") return <Link to="/settings/ai/usage" {...props} />;
  if (n.kind === "program") return <Link to="/portal/programs" {...props} />;
  if (n.kind === "access") return <AccessNotifLink payload={n.payload} {...props} />;
  if (n.kind === "config_change")
    return <Link to="/settings/proposals/$id" params={{ id: str(n.payload.proposal_id) }} {...props} />;
  if (n.kind === "external_service" && str(n.payload.service_id))
    return <Link to="/external-services/$id" params={{ id: str(n.payload.service_id) }} {...props} />;
  if (n.kind === "delegation") return <Link to="/profile" hash="sostituti" {...props} />;
  if (n.kind === "meeting" && str(n.payload.body_id)) return <Link to="/governance" {...props} />;
  if (n.kind === "meeting" && str(n.payload.meeting_id))
    return <Link to="/governance/meetings/$id" params={{ id: str(n.payload.meeting_id) }} {...props} />;
  if (n.kind === "project" && event === "campaign_decided")
    return <Link to="/campaigns/$id" params={{ id: str(n.payload.campaign_id) }} {...props} />;
  // L'esito apre la richiesta stessa, l'invito il modulo per scriverla e il sollecito l'elenco.
  if (n.kind === "project" && event.startsWith("campaign_") && !n.element_key)
    return <Link to={event === "campaign_reminder" ? "/portal" : "/portal/new"} {...props} />;
  if (n.kind === "timesheet")
    return (
      <Link
        to="/time"
        search={{
          week: str(n.payload.week) || undefined,
          person: event === "submitted" || event === "correction" ? str(n.payload.member_id) || undefined : undefined,
        }}
        {...props}
      />
    );
  if (
    n.kind === "vulnerability" &&
    (event === "security_ask" || (["app_exploited", "app_secrets"].includes(event) && !n.payload.security))
  )
    return <Link to="/my-applications" {...props} />;
  const actions = opensActions(n);
  if (actions) return <Link to={actions} {...props} />;
  if (n.kind === "vulnerability" && LINK_EVENTS.includes(event))
    return (
      <Link
        to="/settings/links"
        search={event.startsWith("pipeline_key") ? { mine: true } : { state: "stopped" }}
        {...props}
      />
    );
  if (opensReach(n))
    return <Link to="/devsecops/reach" search={n.payload.waiting ? { view: "missing" } : { all: true }} {...props} />;
  if (opensSecrets(n))
    return <Link to="/devsecops/vulnerabilities" search={{ view: "list", category: "secret" }} {...props} />;
  const open = postureLine(n);
  if (open) return <Link to="/devsecops/posture" search={{ all: true, open }} {...props} />;
  if (n.kind === "vulnerability" && ["protection_soon", "protection_ended"].includes(event))
    return <Link to="/devsecops/reach" search={{ view: "protections" }} {...props} />;
  if (n.kind === "vulnerability" && ["security_report", "closure_waiting"].includes(event))
    return (
      <Link
        to="/devsecops/posture"
        search={
          event === "security_report"
            ? { ...fromQuery(str(n.payload.query)), report: true }
            : { all: true, open: event === "closure_waiting" ? "closures" : undefined }
        }
        {...props}
      />
    );
  if (n.element_key && n.type === "review")
    return <Link to="/assessments/$key" params={{ key: n.element_key }} {...props} />;
  // Nel portale l'autore arriva direttamente al documento da scrivere.
  if (n.element_key && n.type === "page")
    return <Link to="/documents/$key" params={{ key: n.element_key }} {...props} />;
  // I trasferimenti e i budget delle aree non hanno un elemento proprio.
  if (!n.element_key && (n.kind === "approval" || n.kind === "budget")) return <Link to="/budget" {...props} />;
  if (n.element_key && n.kind === "approval")
    return <Link to="/e/$key" params={{ key: n.element_key }} search={{ tab: "approvals" }} {...props} />;
  if (n.element_key && n.kind === "report")
    return <Link to="/e/$key" params={{ key: n.element_key }} search={{ tab: "status" }} {...props} />;
  const tab = APP_TABS[event];
  if (n.element_key && tab) return <Link to="/e/$key" params={{ key: n.element_key }} search={{ tab }} {...props} />;
  if (n.element_key)
    return (
      <Link
        to="/e/$key"
        params={{ key: n.element_key }}
        hash={n.kind === "mention" || n.kind === "comment" ? "commenti" : "dettaglio"}
        {...props}
      />
    );
  return <button {...props} className={props.className + " w-full text-left"} />;
}
