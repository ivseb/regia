import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { TodoItem } from "../../api/todoApi";
import { QUESTIONS_ID } from "../demand/openQuestions";

/** Il collegamento alla pagina giusta per la voce. */
export function Target({ it, className, children }: { it: TodoItem; className: string; children: ReactNode }) {
  switch (it.kind) {
    case "area_budget":
      return (
        <Link to="/budget" search={{ period: it.context_id }} className={className}>
          {children}
        </Link>
      );
    case "claim":
    case "deliverable":
      return it.parent_key ? (
        <Link to="/e/$key" params={{ key: it.parent_key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "test":
    case "test_cycle":
      return (
        <Link to="/test/cycles/$id" params={{ id: it.context_id ?? "" }} className={className}>
          {children}
        </Link>
      );
    case "vuln":
    case "vuln_team":
      return (
        <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: it.key }} className={className}>
          {children}
        </Link>
      );
    case "breach":
      return (
        <Link to="/privacy" search={{ tab: "breaches" }} className={className}>
          {children}
        </Link>
      );
    case "waiting_approval":
      // Un trasferimento tra due aree non ha una scheda: si decide nel budget per area.
      if (!it.key && it.note === "budget_transfer")
        return (
          <Link to="/budget" className={className}>
            {children}
          </Link>
        );
      if (!it.key && it.note === "campaign")
        return (
          <Link to="/campaigns" className={className}>
            {children}
          </Link>
        );
      if (!it.key) return <span className={className}>{children}</span>;
      if (it.note === "kb_document")
        return (
          <Link to="/documents/$key" params={{ key: it.key }} className={className}>
            {children}
          </Link>
        );
      return (
        <Link to="/e/$key" params={{ key: it.key }} search={{ tab: "approvals" }} className={className}>
          {children}
        </Link>
      );
    case "audit":
    case "audit_watch":
      return it.context_key ? (
        <Link to="/e/$key" params={{ key: it.context_key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "meeting_agenda":
    case "meeting_convene":
    case "meeting_record":
    case "meeting_minutes":
    case "meeting_approve":
      return (
        <Link to="/governance/meetings/$id" params={{ id: it.id }} className={className}>
          {children}
        </Link>
      );
    case "update_asked":
      return it.key ? (
        <Link to="/e/$key" params={{ key: it.key }} search={{ tab: "status" }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "question_answer":
      return (
        <Link
          to="/e/$key"
          params={{ key: it.key ?? it.id }}
          search={{ tab: "summary" }}
          hash={QUESTIONS_ID}
          className={className}
        >
          {children}
        </Link>
      );
    case "document":
    case "reading":
      return (
        <Link to="/documents/$key" params={{ key: it.key ?? it.id }} className={className}>
          {children}
        </Link>
      );
    case "coverage":
      return (
        <Link to="/settings/people" search={{ tab: "duties" }} className={className}>
          {children}
        </Link>
      );
    case "waiver":
      return (
        <Link to="/deadlines" className={className}>
          {children}
        </Link>
      );
    default:
      return it.key ? (
        <Link to="/e/$key" params={{ key: it.key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
  }
}
