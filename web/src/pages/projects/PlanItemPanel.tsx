// Progetti: scheda «Dettagli» di una voce di
// piano (work package, attività, milestone). Progetto e fase, modo di consegna, team, applicazione,
// fornitore, stima e peso, avanzamento (dichiarato con storico, oppure dalle epic o dalle attività),
// data della milestone e dipendenze con tipo e ritardo. Modifica il piano chi ha `can_edit`; avanzamento
// e date del proprio perimetro li aggiorna chi ha `can_update`. Il server calcola i numeri: qui si mostrano.
import { useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Select, EntitySelect } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { ProgressBar } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { SupplierPanel } from "./SupplierPanel";
import { modeLock } from "./plan-logic";
import { RemovalAsked } from "./ChangeScope";
import { useClaimName, useConflictText } from "./shared";
import { ConfirmStep } from "../../components/ConfirmStep";
import { PartPanel } from "./ProjectPart";
import { PartAccounts, PartHeadline, PartRisks, PartTimeline } from "./PartDashboard";
import {
  projectKeys,
  projectsApi,
  type Dep,
  type DepKind,
  type DeliveryMode,
  type ItemPatch,
  type PlanItemView,
  type ProgressEntry,
} from "../../api/projectsApi";

const MODES: DeliveryMode[] = ["agile", "waterfall", "supplier"];
const DEP_KINDS: DepKind[] = ["fs", "ss", "ff"];

/** Le viste del work package (la parte del progetto): il cruscotto, il piano, i conti, i dati. Senza vista: tutto. */
export type PartView = "parte" | "piano" | "conti" | "dati";

export function PlanItemPanel({ refKey, view }: { refKey: string; view?: PartView }) {
  const t = useT();
  const conflictText = useConflictText();
  const qc = useQueryClient();
  const navigate = useNavigate();
  // La fase dell'elemento nella chiave: un passaggio dalla testata («Coinvolgi il team», «Avvia») ricarica la voce.
  const phase = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) }).data?.element.state;
  const q = useQuery({ queryKey: [...projectKeys.item(refKey), phase], queryFn: () => projectsApi.item(refKey) });
  const item = q.data;
  const plan = useQuery({
    queryKey: projectKeys.plan(item?.project.key ?? ""),
    queryFn: () => projectsApi.plan(item!.project.key),
    enabled: !!item,
  });
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  if (q.error) return <ErrorNote error={q.error} />;
  if (!item) return <Loading className="text-muted" />;

  const refresh = async () => {
    await Promise.all([
      qc.invalidateQueries({ queryKey: projectKeys.item(refKey) }),
      qc.invalidateQueries({ queryKey: projectKeys.item(item.id) }),
      qc.invalidateQueries({ queryKey: projectKeys.plan(item.project.key) }),
      qc.invalidateQueries({ queryKey: projectKeys.overview(item.project.key) }),
      qc.invalidateQueries({ queryKey: ["plan-item-progress", item.id] }),
      qc.invalidateQueries({ queryKey: ["element", refKey] }),
    ]);
  };
  /** Esegue un'azione e ricarica; l'errore del server resta in vista. */
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setErr(null);
    try {
      await fn();
      await refresh();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const patch = (p: ItemPatch) => run(() => projectsApi.updateItem(item.id, p));

  const siblings = plan.data?.items ?? [];
  const phases = plan.data?.phases ?? [];
  const canEdit = item.can_edit;
  const activities = siblings.filter((x) => x.kind === "plan_activity" && x.parent_id === item.id);
  const milestones = siblings.filter((x) => x.kind === "milestone" && x.parent_id === item.id);
  // Chi segue la parte la pianifica (attività, milestone, stima) anche senza pianificare il progetto.
  const canPart = canEdit || item.can_plan_part;
  const wp = item.kind === "work_package";
  const lock = wp ? modeLock(item, siblings) : null;
  // Il work package si legge per viste; attività e milestone restano in una pagina sola.
  const on = (v: PartView) => !wp || !view || view === v;

  // L'epic nasce all'accettazione (regola del processo del work package): prima non si crea a mano.
  const accepted = item.state_category === "in_progress" || item.state_category === "done";
  const aw = item.awaiting;
  const who = aw ? aw.who.join(", ") : "";
  // Cosa succede davvero (DeleteItem): le attività vanno con il work package, le dipendenze si tolgono; epic, SAL e
  // deliverable non si cancellano; una voce della baseline tolta è uno scostamento di perimetro.
  const canDates = canEdit || item.can_update;
  const removeQuestion = [
    t("projects.manageables.remove.ask", { title: item.title }),
    activities.length > 0 && t("projects.manageables.remove.activities", { count: activities.length }),
    (item.deps.length > 0 || siblings.some((x) => x.deps.some((d) => d.id === item.id))) &&
      t("projects.manageables.remove.deps"),
    wp && item.epics.length > 0 && t("projects.manageables.remove.epics", { count: item.epics.length }),
    wp && (item.deliverables > 0 || !!item.supplier_id) && t("projects.manageables.remove.supplier"),
    t(item.in_baseline ? "projects.manageables.remove.baseline" : "projects.manageables.remove.final"),
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <div className="flex max-w-[1000px] flex-col gap-8">
      {wp && aw && on("parte") && (
        <p
          role="status"
          className="m-0 flex max-w-3xl flex-col gap-1 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
          data-testid="wp-in-attesa"
        >
          <span className="font-semibold">
            {who && aw.team
              ? t("work.done.wp.awaitingWhoTeam", { who, team: aw.team })
              : who
                ? t("work.done.wp.awaitingWho", { who })
                : aw.team
                  ? t("work.done.wp.awaitingTeam", { team: aw.team })
                  : t("work.done.wp.awaitingAnyone")}
          </span>
          <span className="text-[12.5px] text-muted">
            {t("work.done.wp.awaitingHint", { state: item.state })}
            {item.delivery_mode === "agile" ? ` ${t("work.done.wp.awaitingEpic")}` : ""}
          </span>
        </p>
      )}
      <RemovalAsked changeKey={item.removal_asked} long />
      {wp && view === "parte" && <PartHeadline item={item} milestones={milestones} />}
      {wp && view === "piano" && <PartTimeline item={item} activities={activities} milestones={milestones} />}
      {wp && view === "piano" && (canDates || item.start || item.end) && (
        <section className="flex flex-col" aria-label={t("projects.cruscotto.dates.title")}>
          <SectionTitle>{t("projects.cruscotto.dates.title")}</SectionTitle>
          {canDates && !item.start && !item.end && (
            <p className="m-0 mb-1 max-w-3xl text-[12.5px] text-muted">{t("projects.cruscotto.time.noDates")}</p>
          )}
          <DatesRow item={item} busy={busy} onSave={(a, b) => run(() => projectsApi.schedule(item.id, a, b))} />
          {canEdit && item.in_baseline && (
            <p className="m-0 mt-2 max-w-3xl text-[12.5px] text-muted" data-testid="parte-variazione">
              {t("projects.cruscotto.change.hint")}{" "}
              <Link to="/e/$key" params={{ key: item.project.key }} search={{ tab: "plan" }} className="text-accent">
                {t("projects.cruscotto.change.go")}
              </Link>
            </p>
          )}
        </section>
      )}
      {on("dati") && (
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
                  {MODES.map((m) => (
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
          {item.kind !== "milestone" && !(wp && view) && (
            <Row label={t("projects.voci.progress")}>
              <span className="flex min-w-0 flex-col gap-1">
                <ProgressBar percent={item.progress} label={t("projects.voci.progress")} />
                <span className="text-[12px] text-muted">{t(`projects.voci.source.${item.progress_source}`)}</span>
              </span>
            </Row>
          )}
          {item.kind !== "milestone" && !(wp && view) && (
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
      )}

      {wp && on("parte") && (item.conflicts?.length ?? 0) > 0 && (
        <section
          className="flex flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t("projects.fornitori.conflict.itemTitle")}
          data-testid="wp-conflitti"
        >
          <h3 className="label m-0 text-flag">
            <span aria-hidden="true">▲ </span>
            {t("projects.fornitori.conflict.itemTitle")}
          </h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {item.conflicts!.map((c) => (
              <li key={c.item_id + c.application_id}>
                {conflictText(c)}
                {c.work_package && !c.restricted && (
                  <>
                    {" · "}
                    <Link
                      to="/e/$key"
                      params={{ key: c.work_package.key }}
                      className="font-mono text-[11.5px] text-accent no-underline hover:underline"
                    >
                      {c.work_package.key}
                    </Link>
                  </>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      {wp && (
        <PartPanel
          item={item}
          milestones={milestones}
          busy={busy}
          run={run}
          show={
            !view
              ? undefined
              : view === "parte"
                ? ["chi"]
                : view === "conti"
                  ? ["conti"]
                  : view === "piano"
                    ? ["milestone"]
                    : []
          }
        />
      )}
      {wp && view === "conti" && <PartAccounts item={item} />}

      {wp && view === "piano" && item.delivery_mode !== "supplier" && (
        <SupplierPanel itemId={item.id} projectKey={item.project.key} only="deliverables" />
      )}
      {wp && on("dati") && item.delivery_mode === "supplier" && (
        <SupplierPanel itemId={item.id} projectKey={item.project.key} />
      )}

      {/* Senza voci, epic, attività e dipendenze ci sono solo per chi le può aggiungere. */}
      {wp && on("piano") && item.delivery_mode === "agile" && (item.epics.length > 0 || canEdit) && (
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

      {wp && on("piano") && item.delivery_mode === "waterfall" && (activities.length > 0 || canPart) && (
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

      {on("parte") && (item.kind === "plan_activity" || (wp && item.epics.length === 0 && activities.length === 0)) && (
        // Con un fornitore una sola strada per l'avanzamento: «Dichiara un SAL» nel pannello Fornitore.
        <DeclaredProgress
          item={item}
          busy={busy}
          canRecord={item.can_update && (!wp || accepted)}
          viaClaims={wp && item.delivery_mode === "supplier" && !!item.supplier_id}
          onRecord={(p, n) => run(() => projectsApi.recordProgress(item.id, p, n))}
        />
      )}

      {wp && view === "parte" && <PartRisks item={item} />}

      {on("piano") && (
        <Dependencies
          item={item}
          others={siblings.filter((x) => x.id !== item.id)}
          busy={busy}
          onSave={(deps) =>
            run(() =>
              projectsApi.setDeps(
                item.id,
                deps.map((d) => ({ ref: d.id, kind: d.kind, lag: d.lag })),
              ),
            )
          }
        />
      )}

      {canEdit && !item.removal_asked && on("dati") && (
        <section
          className="flex max-w-3xl flex-col gap-2 border-t border-hair pt-4"
          aria-label={t("projects.manageables.remove.title")}
        >
          <ConfirmStep
            primary={false}
            className="self-start"
            label={t("projects.manageables.remove.label")}
            question={removeQuestion}
            confirmLabel={t("projects.manageables.remove.yes")}
            disabled={busy}
            testId="voce-elimina"
            onConfirm={() =>
              run(async () => {
                const asked = await projectsApi.deleteItem(item.id);
                if (asked) {
                  // Aspetta una firma: la voce resta, e qui si legge chi decide.
                  await qc.invalidateQueries({ queryKey: projectKeys.item(refKey) });
                  return;
                }
                qc.removeQueries({ queryKey: projectKeys.item(item.id) });
                qc.removeQueries({ queryKey: projectKeys.item(refKey) });
                await Promise.all([
                  qc.invalidateQueries({ queryKey: projectKeys.plan(item.project.key) }),
                  qc.invalidateQueries({ queryKey: projectKeys.overview(item.project.key) }),
                ]);
                await navigate({ to: "/e/$key", params: { key: item.project.key } });
              })
            }
          />
        </section>
      )}
      {!canPart && !item.can_update && <p className="m-0 text-[12px] text-muted">{t("projects.voci.readOnly")}</p>}
      <ErrorNote error={err} />
    </div>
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

function Row({ label, help, children }: { label: string; help?: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-1 border-b border-hair py-2.5 sm:grid-cols-[180px_minmax(0,1fr)] sm:items-center sm:gap-4">
      <span className="flex flex-col">
        <span className="label">{label}</span>
        {help && <span className="text-[12px] text-muted">{help}</span>}
      </span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

function Entity({
  kind,
  label,
  id,
  name,
  canEdit,
  busy,
  onPick,
}: {
  kind: "team" | "application" | "supplier" | "member";
  label: string;
  id: string | null;
  name: string | null;
  canEdit: boolean;
  busy: boolean;
  onPick: (v: string) => void;
}) {
  const t = useT();
  if (!canEdit) return <span>{name ?? t("projects.voci.none")}</span>;
  return (
    <EntitySelect
      kind={kind}
      className="field w-full sm:w-72"
      aria-label={label}
      noneLabel={t("projects.voci.none")}
      disabled={busy}
      hints={id && name ? { [id]: name } : undefined}
      value={id ?? ""}
      onChange={onPick}
    />
  );
}

/** Numero che si salva uscendo dal campo (o con Invio); vuoto = null. */
function NumField({
  label,
  value,
  disabled,
  onSave,
}: {
  label: string;
  value: number | null;
  disabled: boolean;
  onSave: (n: number | null) => void;
}) {
  const [text, setText] = useState(value == null ? "" : String(value));
  useEffect(() => setText(value == null ? "" : String(value)), [value]);
  const commit = () => {
    const n = text.trim() === "" ? null : Number(text.replace(",", "."));
    if (n != null && (!Number.isFinite(n) || n < 0)) return setText(value == null ? "" : String(value));
    if (n !== value) onSave(n);
  };
  return (
    <input
      type="number"
      inputMode="decimal"
      min={0}
      step="any"
      className="field tabular w-28"
      aria-label={label}
      disabled={disabled}
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
    />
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

/** Inizio e fine della voce, scritti a mano (anche nel passato): salvano con la stessa chiamata del Gantt. */
function DatesRow({
  item,
  busy,
  onSave,
}: {
  item: PlanItemView;
  busy: boolean;
  onSave: (start: string, end: string) => void;
}) {
  const t = useT();
  const [start, setStart] = useState(item.start ?? "");
  const [end, setEnd] = useState(item.end ?? "");
  useEffect(() => {
    setStart(item.start ?? "");
    setEnd(item.end ?? "");
  }, [item.start, item.end]);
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

function MilestoneRows({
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

function DeclaredProgress({
  item,
  busy,
  canRecord,
  viaClaims,
  onRecord,
}: {
  item: PlanItemView;
  busy: boolean;
  /** Prima che la parte sia accettata non c'è un avanzamento da dichiarare. */
  canRecord: boolean;
  viaClaims: boolean;
  onRecord: (percent: number, note: string) => void;
}) {
  const t = useT();
  const claim = useClaimName();
  const [percent, setPercent] = useState("");
  const [note, setNote] = useState("");
  const hist = useQuery({ queryKey: ["plan-item-progress", item.id], queryFn: () => projectsApi.progress(item.id) });
  const entries: ProgressEntry[] = hist.data?.items ?? [];
  const n = Number(percent);
  const valid = percent.trim() !== "" && Number.isFinite(n) && n >= 0 && n <= 100;
  // Con il fornitore l'avanzamento viene dai SAL: niente modulo, si dice dove si dichiara; lo storico
  // delle dichiarazioni a mano compare solo se c'è.
  if (viaClaims)
    return (
      <section
        className="flex flex-col gap-2"
        aria-label={t("projects.voci.declared.title")}
        data-testid="avanzamento-dai-sal"
      >
        <p className="m-0 text-[12.5px] text-muted">
          {t("projects.voci.declared.viaClaims", { name: claim.one, names: claim.many })}
        </p>
        {entries.length > 0 && <ProgressHistory entries={entries} />}
      </section>
    );
  if (!canRecord && entries.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("projects.voci.declared.title")}>
      <SectionTitle>{t("projects.voci.declared.title")}</SectionTitle>
      {canRecord && (
        <form
          className="grid grid-cols-1 gap-2 sm:grid-cols-[110px_minmax(0,1fr)_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            if (valid) {
              onRecord(n, note.trim());
              setPercent("");
              setNote("");
            }
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("projects.voci.declared.percent")}</span>
            <input
              type="number"
              inputMode="numeric"
              min={0}
              max={100}
              step={1}
              className="field tabular"
              value={percent}
              onChange={(e) => setPercent(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("projects.voci.declared.note")}</span>
            <input
              className="field"
              maxLength={500}
              placeholder={t("projects.voci.declared.notePlaceholder")}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary touch-44" disabled={busy || !valid}>
            {t("projects.voci.declared.record")}
          </button>
        </form>
      )}
      {entries.length > 0 && (
        <>
          <h4 className="label m-0 mt-1">{t("projects.voci.history.title")}</h4>
          <ProgressHistory entries={entries} />
        </>
      )}
    </section>
  );
}

function ProgressHistory({ entries }: { entries: ProgressEntry[] }) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-col p-0" aria-label={t("projects.voci.history.title")}>
      {entries.map((e) => (
        <li
          key={e.id}
          className="grid grid-cols-[auto_auto_minmax(0,1fr)] gap-x-4 gap-y-0.5 border-b border-hair py-2 sm:grid-cols-[100px_60px_minmax(0,1fr)_160px]"
        >
          <span className="tabular text-muted">{date(e.date)}</span>
          <span className="tabular font-semibold">{e.percent}%</span>
          <span className="min-w-0 break-words">{e.note}</span>
          <span className="col-span-3 text-[12px] text-muted sm:col-span-1">{e.member ?? ""}</span>
        </li>
      ))}
    </ul>
  );
}

function Dependencies({
  item,
  others,
  busy,
  onSave,
}: {
  item: PlanItemView;
  others: { id: string; key: string; title: string }[];
  busy: boolean;
  onSave: (deps: Dep[]) => void;
}) {
  const t = useT();
  const sig = JSON.stringify(item.deps);
  const [deps, setDeps] = useState<Dep[]>(item.deps);
  useEffect(() => setDeps(JSON.parse(sig) as Dep[]), [sig]);
  const [pick, setPick] = useState("");
  const [kind, setKind] = useState<DepKind>("fs");
  const [lag, setLag] = useState("0");
  const dirty = JSON.stringify(deps) !== sig;
  const label = (id: string) => others.find((o) => o.id === id);
  const free = others.filter((o) => !deps.some((d) => d.id === o.id));
  const lagN = Math.max(0, Math.min(365, Math.trunc(Number(lag) || 0)));
  const setDep = (id: string, p: Partial<Dep>) => setDeps(deps.map((d) => (d.id === id ? { ...d, ...p } : d)));
  const canEdit = item.can_edit;
  if (!canEdit && deps.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("projects.voci.deps.title")}>
      <SectionTitle>{t("projects.voci.deps.title")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {deps.map((d) => {
          const o = label(d.id);
          return (
            <li
              key={d.id}
              className="grid grid-cols-1 gap-2 border-b border-hair py-2 sm:grid-cols-[minmax(0,1fr)_170px_90px_auto] sm:items-center sm:gap-3"
            >
              {o ? (
                <Link
                  to="/e/$key"
                  params={{ key: o.key }}
                  className="min-w-0 truncate text-accent no-underline hover:underline"
                >
                  {o.key} · {o.title}
                </Link>
              ) : (
                <span className="text-muted">{d.id}</span>
              )}
              {canEdit ? (
                <>
                  <Select
                    className="field"
                    aria-label={t("projects.voci.deps.kindLabel")}
                    value={d.kind}
                    onChange={(e) => setDep(d.id, { kind: e.target.value as DepKind })}
                  >
                    {DEP_KINDS.map((k) => (
                      <option key={k} value={k}>
                        {t(`projects.voci.deps.kind.${k}`)}
                      </option>
                    ))}
                  </Select>
                  <input
                    type="number"
                    min={0}
                    max={365}
                    className="field tabular"
                    aria-label={t("projects.voci.deps.lag")}
                    title={t("projects.voci.deps.lag")}
                    value={d.lag}
                    onChange={(e) =>
                      setDep(d.id, { lag: Math.max(0, Math.min(365, Math.trunc(Number(e.target.value) || 0))) })
                    }
                  />
                  <button
                    type="button"
                    className="btn btn-quiet touch-44"
                    aria-label={t("projects.voci.deps.remove", { key: o?.key ?? d.id })}
                    onClick={() => setDeps(deps.filter((x) => x.id !== d.id))}
                  >
                    ×
                  </button>
                </>
              ) : (
                <>
                  <span>{t(`projects.voci.deps.kind.${d.kind}`)}</span>
                  <span className="tabular">{d.lag > 0 ? `+${d.lag}` : ""}</span>
                </>
              )}
            </li>
          );
        })}
      </ul>
      {canEdit && (
        <>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_170px_90px_auto] sm:items-end sm:gap-3">
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.pick")}</span>
              <Select className="field" value={pick} onChange={(e) => setPick(e.target.value)}>
                <option value="">{t("projects.voci.deps.pickNone")}</option>
                {free.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.key} · {o.title}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.kindLabel")}</span>
              <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as DepKind)}>
                {DEP_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {t(`projects.voci.deps.kind.${k}`)}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.lag")}</span>
              <input
                type="number"
                min={0}
                max={365}
                className="field tabular"
                value={lag}
                onChange={(e) => setLag(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn touch-44"
              disabled={!pick}
              onClick={() => {
                setDeps([...deps, { id: pick, kind, lag: lagN }]);
                setPick("");
                setLag("0");
              }}
            >
              {t("projects.voci.deps.add")}
            </button>
          </div>
          <button
            type="button"
            className="btn btn-primary touch-44 self-start"
            disabled={busy || !dirty}
            onClick={() => onSave(deps)}
          >
            {t("projects.voci.deps.save")}
          </button>
        </>
      )}
    </section>
  );
}
