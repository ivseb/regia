// Il lavoro si gestisce dalla scheda: scadenza, etichette, chi segue, e le azioni di «Altro» (eliminare, spostare in
// un altro team, cambiare tipo) con la conferma in pagina che dice cosa succede. Server: modules/work/items/manageable.go.
import { useState, type ComponentType, type ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { EntitySelect, Select } from "../../components/select";
import { useCanWrite } from "../../components/fields";
import { ErrorNote, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { errorText } from "../../i18n/core";
import { useWorkTypes } from "../../api/typesApi";
import { useMe } from "../../shell";
import { tempoApi } from "../../api/tempoApi";
import { manageableApi, type Follower } from "../../api/manageableApi";

// ---------------------------------------------------------------------
// Scadenza

/** Riga «Scadenza» della sezione «Lavoro»: la data si imposta, si cambia e si toglie; senza permesso e senza data non compare. */
export function DueRow({ detail, onDone }: { detail: ElementDetail; onDone: () => void }) {
  const t = useT();
  const el = detail.element;
  const key = el.key || el.id;
  const canWrite = useCanWrite(detail);
  const set = useMutation({ mutationFn: (due: string) => manageableApi.setDue(key, due), onSuccess: onDone });
  const cur = el.due_at ? el.due_at.slice(0, 10) : "";
  if (!canWrite && !cur) return null;
  return (
    <>
      <dt className="border-b border-hair py-2 text-muted">{t("work.gestibile.due")}</dt>
      <dd className="m-0 min-w-0 border-b border-hair py-1">
        {canWrite ? (
          <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <input
              type="date"
              className="field touch-44 min-w-0 py-1"
              aria-label={t("work.gestibile.due")}
              value={cur}
              disabled={set.isPending}
              onChange={(e) => set.mutate(e.target.value)}
            />
            {cur && (
              <button
                type="button"
                className="touch-44 text-[12.5px] text-muted underline hover:text-fg"
                disabled={set.isPending}
                onClick={() => set.mutate("")}
              >
                {t("work.gestibile.dueClear")}
              </button>
            )}
          </span>
        ) : (
          date(el.due_at)
        )}
        <ErrorNote error={set.error} />
      </dd>
    </>
  );
}

// ---------------------------------------------------------------------
// Etichette

/** Le etichette di un elemento con «togli» e «aggiungi» (scelta fra quelle che ci sono, o una nuova). */
function LabelsBody({ refKey, canEdit }: { refKey: string; canEdit: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["labels", refKey], queryFn: () => manageableApi.labels(refKey) });
  const [draft, setDraft] = useState("");
  const m = useSingleSubmission({
    mutationFn: (c: { add?: string[]; remove?: string[] }) => manageableApi.setLabels(refKey, c),
    onSuccess: (data) => {
      qc.setQueryData(["labels", refKey], data);
      setDraft("");
      for (const k of ["activity", "work", "search", "element"]) void qc.invalidateQueries({ queryKey: [k] });
    },
  });
  const d = q.data;
  if (!d) return q.error ? <ErrorNote error={q.error} /> : null;
  const mine = new Set(d.labels.map((l) => l.name.toLowerCase()));
  const free = d.suggestions.filter((s) => !mine.has(s.toLowerCase()));
  const listId = `etichette-${refKey}`;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {d.labels.length > 0 ? (
        <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0" aria-label={t("work.gestibile.labels")}>
          {d.labels.map((l) => (
            <li
              key={l.id}
              className="inline-flex max-w-full items-center border border-hair pl-1.5 text-[12.5px]"
              data-tag={l.name}
            >
              <span className="min-w-0 break-words">{l.name}</span>
              {canEdit && (
                <button
                  type="button"
                  className="touch-44 px-1.5 text-muted hover:text-danger"
                  aria-label={t("work.gestibile.labelRemove", { name: l.name })}
                  disabled={m.isPending}
                  onClick={() => m.mutate({ remove: [l.name] })}
                >
                  ×
                </button>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      {canEdit && (
        <form
          className="flex flex-wrap items-center gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            const name = draft.trim().replace(/^#/, "");
            if (name) m.mutate({ add: [name] });
          }}
        >
          <input
            className="field min-w-0 flex-1 basis-32 py-1"
            list={listId}
            maxLength={50}
            value={draft}
            placeholder={t("work.gestibile.labelPlaceholder")}
            aria-label={t("work.gestibile.labelAdd")}
            onChange={(e) => setDraft(e.target.value)}
          />
          <datalist id={listId}>
            {free.map((s) => (
              <option key={s} value={s} />
            ))}
          </datalist>
          <button className="btn touch-44 py-1 text-[12.5px]" disabled={!draft.trim() || m.isPending}>
            {t("work.gestibile.labelAdd")}
          </button>
        </form>
      )}
      <ErrorNote error={m.error} />
    </div>
  );
}

function useLabelsState(refKey: string, canEdit: boolean) {
  const q = useQuery({ queryKey: ["labels", refKey], queryFn: () => manageableApi.labels(refKey) });
  return { visible: canEdit || (q.data?.labels.length ?? 0) > 0 };
}

/** Riga «Etichette» della sezione «Lavoro». Senza etichette e senza permesso non compare. */
export function LabelsRow({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const canEdit = useCanWrite(detail);
  const { visible } = useLabelsState(key, canEdit);
  if (!visible) return null;
  return (
    <>
      <dt className="border-b border-hair py-2 text-muted">{t("work.gestibile.labels")}</dt>
      <dd className="m-0 min-w-0 border-b border-hair py-1">
        <LabelsBody refKey={key} canEdit={canEdit} />
      </dd>
    </>
  );
}

/** Le etichette di una richiesta, in una sezione della colonna laterale. */
export function LabelsSide({
  detail,
  Section,
}: {
  detail: ElementDetail;
  Section: ComponentType<{ title: string; open?: boolean; children: ReactNode }>;
}) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const canEdit = useCanWrite(detail);
  const { visible } = useLabelsState(key, canEdit);
  if (!visible) return null;
  return (
    <Section title={t("work.gestibile.labels")} open={false}>
      <LabelsBody refKey={key} canEdit={canEdit} />
    </Section>
  );
}

// ---------------------------------------------------------------------
// Chi segue

/** L'elenco di chi segue: chi può scrivere aggiunge e toglie, ognuno toglie sé stesso. */
export function FollowersList({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data?.active_tenant?.member_id;
  const q = useQuery({ queryKey: ["watchers", refKey], queryFn: () => manageableApi.watchers(refKey) });
  const done = (v: unknown) => {
    qc.setQueryData(["watchers", refKey], v);
    void qc.invalidateQueries({ queryKey: ["watch", refKey] });
  };
  const add = useMutation({ mutationFn: (id: string) => manageableApi.addWatcher(refKey, id), onSuccess: done });
  const remove = useMutation({ mutationFn: (id: string) => manageableApi.removeWatcher(refKey, id), onSuccess: done });
  const d = q.data;
  if (!d) return q.error ? <ErrorNote error={q.error} /> : null;
  const why = (f: Follower) =>
    f.reason === "reporter"
      ? t("work.gestibile.whyReporter")
      : f.reason === "stakeholder"
        ? t("work.gestibile.whyRole")
        : "";
  return (
    <div className="flex flex-col gap-1.5">
      {d.items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0 text-[13px]" aria-label={t("work.elementpage.watchers")}>
          {d.items.map((f) => (
            <li key={f.member_id} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1">
              <span className="min-w-0 break-words">
                {f.member_id === me ? t("work.gestibile.you", { name: f.name }) : f.name}
              </span>
              {why(f) && <span className="text-[12px] text-muted">{why(f)}</span>}
              {(d.can_manage || f.member_id === me) && (
                <button
                  type="button"
                  className="touch-44 ml-auto text-[12.5px] text-muted underline hover:text-danger"
                  aria-label={t("work.gestibile.followerRemove", { name: f.name })}
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(f.member_id)}
                >
                  {t("work.gestibile.followerRemoveShort")}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {d.can_manage && (
        <label className="flex flex-col gap-1">
          <span className="text-[12.5px] text-muted">{t("work.gestibile.followerAdd")}</span>
          <EntitySelect
            kind="member"
            aria-label={t("work.gestibile.followerAdd")}
            className="field py-1"
            value=""
            noneLabel={t("work.gestibile.followerPick")}
            onChange={(v) => v && add.mutate(v)}
          />
        </label>
      )}
      <ErrorNote error={add.error ?? remove.error} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Azioni di «Altro»

export type WorkAction = "delete" | "move" | "type";

/** Le azioni di «Altro» per il lavoro dei team: solo per chi può scrivere, e «Cambia tipo» non per l'epica. */
export function useWorkActions(detail: ElementDetail): WorkAction[] {
  const workTypes = useWorkTypes();
  const canWrite = useCanWrite(detail);
  const type = detail.element.type;
  if (!canWrite || !workTypes.isWork(type)) return [];
  return type === "epic" ? ["delete", "move"] : ["delete", "move", "type"];
}

function Panel({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  return (
    <section
      role="alertdialog"
      aria-labelledby={id}
      className="flex max-w-3xl flex-col gap-2 border-l-[3px] border-flag pl-3 text-[13px]"
      data-testid={id}
    >
      <h3 id={id} className="m-0 text-[13px] font-semibold">
        {title}
      </h3>
      {children}
    </section>
  );
}

/** La conferma in pagina dell'azione scelta in «Altro». */
export function WorkActionPanel({
  detail,
  action,
  onClose,
}: {
  detail: ElementDetail;
  action: WorkAction;
  onClose: () => void;
}) {
  if (action === "delete") return <DeletePanel detail={detail} onClose={onClose} />;
  if (action === "move") return <MovePanel detail={detail} onClose={onClose} />;
  return <TypePanel detail={detail} onClose={onClose} />;
}

function Buttons({ children, onClose, busy }: { children: ReactNode; onClose: () => void; busy?: boolean }) {
  const t = useT();
  return (
    <div className="flex flex-wrap gap-2">
      {children}
      <button type="button" className="btn touch-44" disabled={busy} onClick={onClose}>
        {t("work.gestibile.cancel")}
      </button>
    </div>
  );
}

function DeletePanel({ detail, onClose }: { detail: ElementDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const el = detail.element;
  const key = el.key || el.id;
  const q = useQuery({ queryKey: ["work", "deletion", key], queryFn: () => manageableApi.deletion(key) });
  const [reason, setReason] = useState("");
  const run = useSingleSubmission({
    mutationFn: () => tempoApi.bulk([el.id], [{ kind: "delete" }], {}),
    onSuccess: (r) => {
      const item = r.items[0];
      if (!item || item.status === "blocked") {
        setReason(item?.reason ?? "");
        return;
      }
      void qc.invalidateQueries();
      void nav({ to: "/delivery/board", search: { space: el.space_key ?? key.split("-")[0] } });
    },
  });
  const d = q.data;
  return (
    <Panel id="elimina-lavoro" title={t("work.gestibile.deleteTitle", { key })}>
      {!d && <ErrorNote error={q.error} />}
      {d && !d.allowed && <p className="m-0">{t("work.gestibile.deleteNotAllowed")}</p>}
      {d?.blocker === "children" && <p className="m-0">{t("work.gestibile.deleteChildren", { count: d.children })}</p>}
      {d?.blocker === "logged" && (
        <p className="m-0">{t("work.gestibile.deleteLogged", { hours: Math.round((d.minutes / 60) * 10) / 10 })}</p>
      )}
      {d?.can_delete && (
        <>
          <p className="m-0">{t("work.gestibile.deleteBody", { title: el.title })}</p>
          {d.sprint && <p className="m-0 text-muted">{t("work.gestibile.deleteSprint", { sprint: d.sprint })}</p>}
          {d.links > 0 && <p className="m-0 text-muted">{t("work.gestibile.deleteLinks", { count: d.links })}</p>}
        </>
      )}
      {reason && <p className="m-0 text-flag">{reason}</p>}
      <ErrorNote error={run.error} />
      <Buttons onClose={onClose} busy={run.isPending}>
        {d?.can_delete && (
          <button
            type="button"
            className="btn btn-primary touch-44 text-danger"
            disabled={run.isPending}
            onClick={() => run.mutate()}
          >
            {t("work.gestibile.deleteGo")}
          </button>
        )}
      </Buttons>
    </Panel>
  );
}

function MovePanel({ detail, onClose }: { detail: ElementDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const el = detail.element;
  const key = el.key || el.id;
  const q = useQuery({ queryKey: ["work", "move", key], queryFn: () => manageableApi.moveInfo(key) });
  const [space, setSpace] = useState("");
  const d = q.data;
  const target = space || d?.targets[0]?.key || "";
  const run = useSingleSubmission({
    mutationFn: () => manageableApi.move(key, target),
    onSuccess: (r) => {
      void qc.invalidateQueries();
      void nav({ to: "/e/$key", params: { key: r.key } });
      onClose();
    },
  });
  return (
    <Panel id="sposta-lavoro" title={t("work.gestibile.moveTitle", { key })}>
      {!d && <ErrorNote error={q.error} />}
      {d && d.targets.length === 0 && <p className="m-0">{t("work.gestibile.moveNone")}</p>}
      {d && d.targets.length > 0 && (
        <>
          <label className="flex max-w-sm flex-col gap-1">
            <span className="label">{t("work.gestibile.moveTo")}</span>
            <Select className="field" value={target} onChange={(e) => setSpace(e.target.value)}>
              {d.targets.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.team ? `${s.team} (${s.key})` : `${s.name} (${s.key})`}
                </option>
              ))}
            </Select>
          </label>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-muted">
            <li>{t("work.gestibile.moveKey", { key })}</li>
            {d.children > 0 && <li>{t("work.gestibile.moveChildren", { count: d.children })}</li>}
            {d.parent && <li>{t("work.gestibile.moveParent", { parent: d.parent })}</li>}
            {d.sprint && <li>{t("work.gestibile.moveSprint", { sprint: d.sprint })}</li>}
            <li>{t("work.gestibile.movePhase", { phase: el.state })}</li>
          </ul>
        </>
      )}
      <ErrorNote error={run.error} />
      <Buttons onClose={onClose} busy={run.isPending}>
        {d && d.targets.length > 0 && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={run.isPending || !target}
            onClick={() => run.mutate()}
          >
            {t("work.gestibile.moveGo")}
          </button>
        )}
      </Buttons>
    </Panel>
  );
}

function TypePanel({ detail, onClose }: { detail: ElementDetail; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const el = detail.element;
  const key = el.key || el.id;
  const q = useQuery({ queryKey: ["work", "change-type", key], queryFn: () => manageableApi.typeChoices(key) });
  const [pick, setPick] = useState("");
  const items = q.data?.items ?? [];
  const sel = items.find((c) => c.key === pick) ?? items.find((c) => !c.blocker) ?? items[0];
  const run = useSingleSubmission({
    mutationFn: () => manageableApi.changeType(key, sel!.key),
    onSuccess: () => {
      void qc.invalidateQueries();
      onClose();
    },
  });
  return (
    <Panel id="cambia-tipo-lavoro" title={t("work.gestibile.typeTitle", { key })}>
      {!q.data && <ErrorNote error={q.error} />}
      {q.data && items.length === 0 && <p className="m-0">{t("work.gestibile.typeNone")}</p>}
      {sel && (
        <>
          <label className="flex max-w-sm flex-col gap-1">
            <span className="label">{t("work.gestibile.typeNew")}</span>
            <Select className="field" value={sel.key} onChange={(e) => setPick(e.target.value)}>
              {items.map((c) => (
                <option key={c.key} value={c.key}>
                  {c.name}
                </option>
              ))}
            </Select>
          </label>
          {sel.blocker ? (
            <p className="m-0 text-flag">
              {errorText(
                sel.blocker,
                sel.blocker_message ?? "",
                sel.blocker_params as Record<string, string | number> | undefined,
              )}
            </p>
          ) : (
            <ul className="m-0 flex list-none flex-col gap-1 p-0 text-muted">
              <li>{t("work.gestibile.typeProcess")}</li>
              {sel.lost_fields.length > 0 && (
                <li>{t("work.gestibile.typeLost", { fields: sel.lost_fields.join(", ") })}</li>
              )}
            </ul>
          )}
        </>
      )}
      <ErrorNote error={run.error} />
      <Buttons onClose={onClose} busy={run.isPending}>
        {sel && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={run.isPending || !!sel.blocker}
            onClick={() => run.mutate()}
          >
            {t("work.gestibile.typeGo")}
          </button>
        )}
      </Buttons>
    </Panel>
  );
}
