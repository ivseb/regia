import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { ProgressBar } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { modeLock } from "./plan-logic";
import { projectsApi, type ItemPatch, type PlanItem, type Phase } from "../../api/projectsApi";
import { DELIVERY_MODES, type PlanItemEditor } from "./planEditing";
import { Entity, Row, NumField } from "./PlanItemFields";
import { DatesRow, MilestoneRows } from "./PlanItemDates";

export function PlanItemData({
  item,
  busy,
  run,
  phases,
  siblings,
  canPart,
  splitView,
}: PlanItemEditor & { phases: Phase[]; siblings: PlanItem[]; canPart: boolean; splitView: boolean }) {
  const t = useT();
  const wp = item.kind === "work_package";
  const canEdit = item.can_edit;
  const patch = (p: ItemPatch) => run(() => projectsApi.updateItem(item.id, p));
  const lock = wp ? modeLock(item, siblings) : null;
  return (
    <section className="flex flex-col" aria-label={t("projects.voci.project")}>
      <Row label={t("projects.voci.project")}>
        <Link to="/e/$key" params={{ key: item.project.key }} className="text-accent no-underline hover:underline">
          {item.project.key} · {item.project.title}
        </Link>
      </Row>
      {/* Niente righe vuote: senza valore, la riga c'è solo per chi può compilarla. */}
      {(canEdit || item.phase || !wp) && (
        <Row label={t("projects.voci.phase")}>
          {canEdit ? (
            <Select
              className="field w-full sm:w-72"
              aria-label={t("projects.voci.phase")}
              disabled={busy}
              value={item.phase_id ?? ""}
              onChange={(e) => patch({ phase_id: e.target.value })}
            >
              <option value="">{t("projects.voci.noPhase")}</option>
              {phases.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          ) : (
            <span>{item.phase ?? t("projects.voci.noPhase")}</span>
          )}
        </Row>
      )}
      {wp && (
        <>
          <Row label={t("projects.voci.deliveryMode")}>
            <div role="radiogroup" aria-label={t("projects.voci.deliveryMode")} className="flex flex-wrap gap-1.5">
              {DELIVERY_MODES.map((m) => (
                <button
                  key={m}
                  type="button"
                  role="radio"
                  aria-checked={item.delivery_mode === m}
                  disabled={!canEdit || busy || (!!lock && item.delivery_mode !== m)}
                  className={`btn touch-44 ${item.delivery_mode === m ? "btn-primary" : ""}`}
                  onClick={() => item.delivery_mode !== m && patch({ delivery_mode: m })}
                >
                  {t(`projects.voci.mode.${m}`)}
                </button>
              ))}
            </div>
            {lock && (
              <p className="m-0 mt-1 text-[12.5px] text-muted" data-testid="modo-bloccato">
                {t(lock === "epic" ? "projects.planMode.lockedEpic" : "projects.planMode.lockedActivities")}
              </p>
            )}
          </Row>
          <Row label={t("projects.voci.team")}>
            <Entity
              kind="team"
              label={t("projects.voci.team")}
              id={item.team_id}
              name={item.team}
              canEdit={canEdit}
              busy={busy}
              onPick={(v) => patch({ team_id: v })}
            />
          </Row>
          {(canEdit || item.application_id) && (
            <Row label={t("projects.voci.application")}>
              <Entity
                kind="application"
                label={t("projects.voci.application")}
                id={item.application_id}
                name={item.application}
                canEdit={canEdit}
                busy={busy}
                onPick={(v) => patch({ application_id: v })}
              />
            </Row>
          )}
          {(canEdit || item.supplier_id) && (
            <Row label={t("projects.voci.supplier")}>
              <span className="block" data-rimedio="supplier">
                <Entity
                  kind="supplier"
                  label={t("projects.voci.supplier")}
                  id={item.supplier_id}
                  name={item.supplier}
                  canEdit={canEdit}
                  busy={busy}
                  onPick={(v) => patch({ supplier_id: v })}
                />
              </span>
            </Row>
          )}
        </>
      )}
      {item.kind !== "milestone" && (canEdit || item.assignee_id || !wp) && (
        <Row label={t("projects.manageables.assignee")}>
          <span className="block" data-testid="voce-responsabile">
            <Entity
              kind="member"
              label={t("projects.manageables.assignee")}
              id={item.assignee_id}
              name={item.assignee}
              canEdit={canEdit}
              busy={busy}
              onPick={(v) => patch({ assignee_id: v })}
            />
          </span>
        </Row>
      )}
      {item.kind !== "milestone" && (
        <Row label={t("projects.voci.estimate")}>
          <span className="flex items-center gap-2">
            <NumField
              label={t("projects.voci.estimate")}
              value={item.estimate_effort_days}
              disabled={!canPart || busy}
              onSave={(n) => patch(n != null ? { estimate_effort_days: n } : { clear: ["estimate_effort_days"] })}
            />
            <span className="text-muted">{t("projects.voci.estimateUnit")}</span>
          </span>
        </Row>
      )}
      {/* Viene dall'ordine delle aree toccate della richiesta: qui si legge, senza valore la riga non c'è. */}
      {wp && item.business_priority != null && (
        <Row label={t("projects.priorita.business")} help={t("projects.priorita.businessHelp")}>
          <span className="tabular" data-testid="voce-priorita">
            {item.business_priority}
          </span>
        </Row>
      )}
      {wp && (canEdit || !!item.weight) && (
        <Row label={t("projects.voci.weight")} help={t("projects.voci.weightHelp")}>
          <NumField
            label={t("projects.voci.weight")}
            value={item.weight}
            disabled={!canEdit || busy}
            onSave={(n) => patch({ weight: n ?? 0 })}
          />
        </Row>
      )}
      {item.kind !== "milestone" && !(wp && splitView) && (
        <Row label={t("projects.voci.progress")}>
          <span className="flex min-w-0 flex-col gap-1">
            <ProgressBar percent={item.progress} label={t("projects.voci.progress")} />
            <span className="text-[12px] text-muted">{t(`projects.voci.source.${item.progress_source}`)}</span>
          </span>
        </Row>
      )}
      {item.kind !== "milestone" && !(wp && splitView) && (
        <DatesRow item={item} busy={busy} onSave={(a, b) => run(() => projectsApi.schedule(item.id, a, b))} />
      )}
      {item.kind === "milestone" && (
        <MilestoneRows
          item={item}
          busy={busy}
          onDate={(d) => run(() => projectsApi.schedule(item.id, d, d))}
          onContractual={(v) => patch({ contractual: v })}
        />
      )}
    </section>
  );
}
