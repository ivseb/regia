import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { EntitySelect } from "../../components/select";
import { SectionTitle } from "../../components/ui";
import { ProgressBar } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { ConfirmStep } from "../../components/ConfirmStep";
import { projectsApi, type PlanItem } from "../../api/projectsApi";
import type { PlanItemEditor } from "./planEditing";

export function PartWorkItems({
  item,
  busy,
  run,
  activities,
  canPart,
  accepted,
}: PlanItemEditor & { activities: PlanItem[]; canPart: boolean; accepted: boolean }) {
  const t = useT();
  const canEdit = item.can_edit;
  return (
    <>
      {item.delivery_mode === "agile" && (item.epics.length > 0 || canEdit) && (
        <section className="flex flex-col gap-3" aria-label={t("projects.voci.epic.title")}>
          <SectionTitle>{t("projects.voci.epic.title")}</SectionTitle>
          {item.epics.map((e) => (
            <span key={e.id} className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <Link to="/e/$key" params={{ key: e.key }} className="text-accent no-underline hover:underline">
                {e.key} · {e.title}
              </Link>
              {canEdit && item.own_epics.includes(e.id) && (
                <ConfirmStep
                  primary={false}
                  label={t("projects.manageables.epic.detach")}
                  question={t("projects.manageables.epic.detachAsk", { epic: e.key })}
                  confirmLabel={t("projects.manageables.epic.detachYes")}
                  onConfirm={() => run(() => projectsApi.unlinkEpic(item.id, e.key))}
                  disabled={busy}
                  testId={`epic-stacca-${e.key}`}
                />
              )}
            </span>
          ))}
          {item.epics.length > 0 && <p className="m-0 text-[12.5px] text-muted">{t("projects.voci.epic.where")}</p>}
          {item.epics.length === 0 && !accepted && (
            <p className="m-0 text-[12px] text-muted">{t("work.done.wp.epicAtAcceptance")}</p>
          )}
          {canEdit &&
            accepted &&
            item.epics.length === 0 &&
            (item.team_id ? (
              <button
                className="btn self-start touch-44"
                disabled={busy}
                onClick={() => run(() => projectsApi.createEpic(item.id))}
              >
                {t("projects.voci.epic.create")}
              </button>
            ) : (
              <p className="m-0 text-[12px] text-muted">{t("projects.voci.epic.needTeam")}</p>
            ))}
          {canEdit && <LinkEpic busy={busy} onLink={(epic) => run(() => projectsApi.linkEpic(item.id, epic))} />}
        </section>
      )}

      {item.delivery_mode === "waterfall" && (activities.length > 0 || canPart) && (
        <section className="flex flex-col gap-3" aria-label={t("projects.voci.activities.title")}>
          <SectionTitle>{t("projects.voci.activities.title")}</SectionTitle>
          <ul className="m-0 flex list-none flex-col p-0">
            {activities.map((a) => (
              <li
                key={a.id}
                className="grid grid-cols-1 gap-1 border-b border-hair py-2 sm:grid-cols-[minmax(0,1fr)_220px] sm:items-center sm:gap-4"
              >
                <Link
                  to="/e/$key"
                  params={{ key: a.key }}
                  className="min-w-0 truncate text-accent no-underline hover:underline"
                >
                  {a.key} · {a.title}
                </Link>
                <ProgressBar percent={a.progress} label={a.title} />
              </li>
            ))}
          </ul>
          {canPart && (
            <AddActivity
              busy={busy}
              onAdd={(title) =>
                run(() =>
                  projectsApi.createItem(item.project.key, { kind: "plan_activity", parent_id: item.id, title }),
                )
              }
            />
          )}
        </section>
      )}
    </>
  );
}

/** «Collega un'epic che c'è»: cerca fra le epic dei team e la lega al work package. */
function LinkEpic({ busy, onLink }: { busy: boolean; onLink: (epic: string) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [pick, setPick] = useState("");
  if (!open)
    return (
      <button
        type="button"
        className="btn touch-44 self-start"
        disabled={busy}
        onClick={() => setOpen(true)}
        data-testid="epic-collega"
      >
        {t("projects.manageables.epic.link")}
      </button>
    );
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (!pick) return;
        onLink(pick);
        setPick("");
        setOpen(false);
      }}
    >
      <EntitySelect
        kind="element"
        types={["epic"]}
        className="field w-full sm:w-96"
        aria-label={t("projects.manageables.epic.search")}
        placeholder={t("projects.manageables.epic.search")}
        value={pick}
        onChange={setPick}
        data-testid="epic-cerca"
      />
      <button className="btn btn-primary touch-44" disabled={busy || !pick}>
        {t("projects.manageables.epic.attach")}
      </button>
      <button type="button" className="btn btn-quiet touch-44" onClick={() => setOpen(false)}>
        {t("projects.governance.confirm.cancel")}
      </button>
    </form>
  );
}

function AddActivity({ busy, onAdd }: { busy: boolean; onAdd: (title: string) => void }) {
  const t = useT();
  const [title, setTitle] = useState("");
  return (
    <form
      className="flex flex-wrap gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim()) {
          onAdd(title.trim());
          setTitle("");
        }
      }}
    >
      <input
        className="field min-w-0 flex-1"
        maxLength={200}
        aria-label={t("projects.voci.activities.newTitle")}
        placeholder={t("projects.voci.activities.newTitle")}
        value={title}
        onChange={(e) => setTitle(e.target.value)}
      />
      <button type="submit" className="btn touch-44" disabled={busy || !title.trim()}>
        {t("projects.voci.activities.add")}
      </button>
    </form>
  );
}
