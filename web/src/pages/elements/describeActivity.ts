import type { Key } from "../../i18n/core";
import { loc } from "../../i18n/format";
import { approvalLine, bookingLine, meetingLine, reviewLine } from "./decisionHistory";
import { byAdminLine, fieldLine } from "./fieldHistory";
import { historyEntry, historyLabel, roleName, words, type HistoryTranslator } from "./historyText";
import { moneyHistory } from "./moneyHistory";
import { requirementLine } from "./requirementHistory";
import { workLine } from "./workHistory";

export function describe(
  t: HistoryTranslator,
  kind: string,
  field: string | null,
  added: Record<string, unknown> | null,
  removed: Record<string, unknown> | null,
  fieldNames: Record<string, string> = {},
  extra?: { relation_label?: string; other?: string },
): string {
  const entry = historyEntry(t, field, added, removed);
  const { h } = entry;
  switch (kind) {
    case "created":
      return historyLabel(`created.${String(added?.type)}`) ?? h("created.element");
    case "state":
      // Scavalcati d'ufficio i controlli non superati (engine/transitions.go).
      if (added?.by_admin && Array.isArray(added?.gates_overridden))
        return t("byAdmin.history.state", {
          from: String(removed?.name ?? "?"),
          to: String(added?.name ?? "?"),
          gates: (added.gates_overridden as unknown[]).map((g) => String(g).replace(/\.$/, "")).join("; "),
          comment: String(added?.comment ?? ""),
        });
      if (added?.withdrawn)
        return t("withdrawal.stateWithdrawn", {
          from: String(removed?.name ?? "?"),
          to: String(added?.name ?? "?"),
          comment: String(added?.comment ?? ""),
        });
      if (added?.corrected)
        return h("stateCorrected", {
          from: String(removed?.name ?? "?"),
          to: String(added?.name ?? "?"),
          comment: String(added?.comment ?? ""),
        });
      return added?.comment
        ? h("stateComment", {
            from: String(removed?.name ?? "?"),
            to: String(added?.name ?? "?"),
            comment: String(added.comment),
          })
        : h("state", { from: String(removed?.name ?? "?"), to: String(added?.name ?? "?") });
    case "test":
      if (field === "acceptance_decayed")
        return added?.case
          ? t("test.storia.acceptance_decayed", { case: String(added.case), cycle: String(added?.cycle ?? "") })
          : t("test.storia.acceptance_decayed_none", { cycle: String(added?.cycle ?? "") });
      return t(`test.storia.${field}` as Key, { cycle: String(added?.cycle ?? "") });
    case "confidential":
      return t(
        ("confidentiality.history." +
          (added?.change === "off" ? "off" : added?.change === "list" ? "list" : "on")) as Key,
      );
    case "stakeholder":
    case "stakeholder_removed": {
      // Con la motivazione del cambio (editor dei ruoli, stakeholders.go).
      const text = h(kind === "stakeholder" ? "stakeholder" : "stakeholderRemoved", {
        role: field ? roleName(field) : "",
      });
      return added?.reason ? t("summary.historyReason.motivo", { text, reason: String(added.reason) }) : text;
    }
    case "approval":
      return approvalLine(entry);
    case "field":
      return fieldLine(entry, fieldNames);
    // Campo calcolato forzato con la motivazione, o tornato al calcolo (engine/fields_computed.go).
    case "computed_override":
      return t("summary.calculated.historyForced", {
        name: fieldNames[field ?? ""] ?? words(field ?? ""),
        value: String(added?.value ?? ""),
        reason: String(added?.reason ?? ""),
      });
    case "computed_revert":
      return t("summary.calculated.historyReverted", { name: fieldNames[field ?? ""] ?? words(field ?? "") });
    // Piano documentale e scelta del processo da un campo (modules/docplan, engine/variant.go).
    case "docplan":
      return t(`docplan.history.${field ?? "required"}` as Key, {
        document: String(added?.document ?? added?.row ?? ""),
      });
    case "process":
      if (field === "variant")
        return t("docplan.history.variant", { from: String(removed?.process), to: String(added?.process) });
      if (field === "variant_blocked") return t("docplan.history.variantBlocked", { process: String(added?.wanted) });
      return field === "migration"
        ? h("processMigration", { version: String(added?.version), state: String(added?.state) })
        : h("processStart", { process: String(added?.process), version: String(added?.version) });
    case "impact":
      // Le aree toccate messe in ordine di priorità (architecture/impacts_order.go).
      if (field === "reordered")
        return t("requests.ordine.history", { list: ((added?.order as unknown[]) ?? []).map(String).join(", ") });
      return h("impact", { impact: String(added?.impact), application: String(added?.application) });
    case "relation": {
      const other = extra?.other;
      if (field === "removed") return other ? h("relRemovedWith", { other }) : h("relRemoved");
      const rel = extra?.relation_label ?? historyLabel(`rel.${field ?? ""}`) ?? words(field ?? "");
      return field?.endsWith(".attrs")
        ? other
          ? h("relUpdatedWith", { rel, other })
          : h("relUpdated", { rel })
        : h("relLinked", { rel, other: other ?? h("anItem") });
    }
    case "rule":
      return added?.note
        ? h("ruleNote", { rule: String(added?.rule), note: String(added.note) })
        : h("rule", { rule: String(added?.rule) });
    case "comment":
      return field === "deleted" ? h("commentDeleted") : field === "edited" ? h("commentEdited") : h("commented");
    case "attachment":
      return field === "removed"
        ? h("attachmentRemoved", { name: String(added?.name ?? "") })
        : h("attachmentAdded", { name: String(added?.name ?? "") });
    // Valutazione, graduatoria e governance.
    case "score":
      return (
        h("score", { total: Number(added?.total).toLocaleString(loc()), version: String(added?.version) }) +
        (removed?.total != null ? h("scorePrev", { prev: Number(removed.total).toLocaleString(loc()) }) : "") +
        (added?.comment ? h("scoreComment", { comment: String(added.comment) }) : "")
      );
    case "rank":
      return field === "automatic"
        ? h("rankAuto", { reason: String(added?.reason) })
        : h("rankMoved", {
            from: String(removed?.position),
            to: String(added?.position),
            reason: String(added?.reason),
          });
    case "meeting":
      return meetingLine(entry);
    case "booking":
      return bookingLine(entry);
    case "review":
      return reviewLine(entry);
    case "answers":
      return h("answers", { count: (added?.questions as string[] | undefined)?.length ?? 0 });
    case "assignment":
      return added?.member_id
        ? h("assignmentSet", { section: String(field) })
        : h("assignmentRemoved", { section: String(field) });
    case "prescription":
      return field === "added" ? h("prescriptionAdded", { text: String(added?.text) }) : h("prescriptionUpdated");
    case "sla":
      if (field === "chased") return h("slaChased", { what: String(added?.what) });
      return field === "escalation"
        ? h("slaEscalation", { count: Number(added?.late_days) || 0 })
        : h(field === "compile_overdue" ? "slaCompileLate" : "slaLate", { due: String(added?.due) });
    case "work":
      return workLine(entry);
    case "report":
      return h("report", {
        end: String(added?.period_end),
        status: historyLabel(`overall.${String(added?.overall)}`) ?? "",
      });
    case "page":
      if (field === "moved") return h("pageMoved");
      if (field === "reviewed") return h("pageReviewed");
      return (
        h(field === "restored" ? "pageRestored" : "pageSaved", { version: String(added?.version ?? "") }) +
        (added?.note ? h("pageNote", { note: String(added.note) }) : "")
      ).replace("  ", " ");
    case "incident":
      return field === "postmortem"
        ? h("incidentPostmortem")
        : added?.summary
          ? h("incidentClassifiedSummary", { summary: String(added.summary) })
          : h("incidentClassified");
    case "notification":
      if (field === "draft_version")
        return (
          h(added?.source === "assistant" ? "notificationDraftAi" : "notificationDraft", {
            scheme: String(added?.scheme ?? ""),
            version: String(added?.version ?? ""),
          }) + (added?.stage ? ` · ${String(added.stage)}` : "")
        ).trim();
      return (
        h("notification", { scheme: String(added?.scheme ?? "") }) + (added?.stage ? ` · ${String(added.stage)}` : "")
      ).trim();
    case "risk":
      return added?.residual ? h("riskResidual", { residual: String(added.residual) }) : h("risk");
    case "contract":
      return field === "deleted"
        ? h("contractDeleted")
        : added?.reference
          ? h("contractSavedRef", { reference: String(added.reference) })
          : h("contractSaved");
    case "grc":
      return historyLabel(`grc.${field ?? ""}`) ?? h("grcDefault");
    case "requirement":
      return requirementLine(entry);
    case "verification":
      return field === "rejected" ? h("verificationFailed") : h("verificationPassed");
    case "exception":
      return field === "updated"
        ? h("exceptionUpdated")
        : h("exceptionRequested", { exception: String(added?.exception ?? "") }).trim();
    case "gate": {
      const env = String(added?.environment ?? "");
      const envver = env + (added?.version ? " " + String(added.version) : "");
      const known = [
        "pass",
        "warn",
        "fail",
        "override_requested",
        "override_approved",
        "override_rejected",
        "override_revoked",
      ];
      return h(field && known.includes(field) ? `gate.${field}` : "gateDefault", { env, envver });
    }
    // Chiusura con le parole chiave (fixes HL-12 in un commit): fatta, o non possibile dal processo.
    case "commit": {
      const sha = String(added?.sha ?? "").slice(0, 7);
      if (field === "closed")
        return h("commitClosed", { sha, keyword: String(added?.keyword ?? ""), to: String(added?.to ?? "") });
      return h(added?.reason === "ambiguous" ? "commitCloseAmbiguous" : "commitCloseSkipped", {
        sha,
        keyword: String(added?.keyword ?? ""),
      });
    }
    case "release":
      // Senza ambiente è una versione pubblicata; le voci più vecchie senza il campo erano in produzione.
      if (added?.environment === "")
        return t("environments.pubblicata.attivita", {
          service: String(added?.service ?? ""),
          version: String(added?.version ?? ""),
        });
      return h("release", {
        env: String(added?.environment ?? h("production")),
        service: String(added?.service ?? ""),
        version: String(added?.version ?? ""),
      }).trim();
    case "schedule":
      return h("schedule");
    case "plan":
      // Un cancello di fase senza firma si è aperto (internal/modules/projects/gates/automatic_gates.go).
      if (field === "gate_opened")
        return t(`projects.autoGate.history.${String(added?.reason)}` as Key, { phase: String(added?.phase ?? "") });
      return moneyHistory(t, field, added) ?? words(kind);
    case "by_admin":
      return byAdminLine(t, field, added);
    case "import":
      return h("import", {
        sprint: String(added?.sprint ?? ""),
        source: String(added?.source ?? h("otherTool")),
      }).trim();
    default:
      return moneyHistory(t, field, added) ?? words(kind);
  }
}
