// Avvisi dell'organizzazione (docs/org-notices.md, docs/development/org-notices.md): regole
// «quando una richiesta entra in una fase, avvisa un gruppo». Le configura il responsabile del processo
// (o chi amministra). Due viste sulle stesse regole: la scheda «Avvisi» del processo e la pagina
// Configurazione → Avvisi dell'organizzazione, con tutte le regole che la persona vede.
// Gruppi e persone si scelgono con il selettore unico; ruoli e organi con quello a lista.
import { Fragment, useMemo, useState, type ReactNode, useEffect, useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import {
  noticesApi,
  emptyInput,
  inputOf,
  inputReady,
  ORG_EVENTS,
  ORG_RECIPIENT_KINDS,
  type OrgEvent,
  type OrgRecipient,
  type OrgRecipientKind,
  type OrgRule,
  type OrgRuleInput,
  type OrgRuleList,
} from "../../api/orgNoticesApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { hasPerm } from "../../components/riskUi";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { PageHeader, useMe } from "../../shell";
import { managesAll } from "../configuration/ownersModel";
import { LatestChanges } from "../../configHub/LatestChanges";
import { DeviceAlertsSetting } from "./DeviceAlertsSetting";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { describeCondition } from "../processEditor/model";
import { ConfirmButton, MutError } from "../../components/adminUi";
import { getLang } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";

const strong = (children: ReactNode) => <strong className="font-semibold">{children}</strong>;

/** Chi riceve, come lo direbbe una persona: «il gruppo PMO», «Maria Rossi», «chi ha il ruolo Sponsor…». */
function whoNodes(t: ReturnType<typeof useT>, recipients: OrgRecipient[]): ReactNode[] {
  return recipients.map((c) =>
    strong(t(`settings.avvisi.who.${c.kind}` as const, { name: c.name || c.id || c.key || "?" })),
  );
}

/** Elenco con virgole e «e» nella lingua corrente, tenendo i pezzi di JSX. */
function joinNodes(nodes: ReactNode[]): ReactNode {
  if (nodes.length === 0) return null;
  const tokens = nodes.map((_, i) => `\u0000${i}\u0000`);
  const parts = new Intl.ListFormat(getLang(), { type: "conjunction" }).formatToParts(tokens);
  return (
    <>
      {parts.map((p, i) => {
        const m = p.type === "element" ? /\u0000(\d+)\u0000/.exec(p.value) : null;
        return <Fragment key={i}>{m ? nodes[Number(m[1])] : p.value}</Fragment>;
      })}
    </>
  );
}

/** La regola in una frase: «Quando una richiesta di Demand entra in Approvazione, avvisa il gruppo PMO in app e per email.» */
export function RuleSentence({
  rule,
}: {
  rule: Pick<OrgRule, "process_name" | "event" | "stage" | "when" | "recipients" | "email" | "message">;
}) {
  const t = useT();
  const key = rule.event === "approval_opened" && rule.stage ? "approval_opened_stage" : rule.event;
  const slots = {
    process: strong(rule.process_name),
    stage: strong(rule.stage),
    who: joinNodes(whoNodes(t, rule.recipients)) ?? strong(t("settings.avvisi.s.nobody")),
    channel: t(rule.email ? "settings.avvisi.s.channelEmail" : "settings.avvisi.s.channelApp"),
  };
  return (
    <span className="flex min-w-0 flex-col gap-0.5">
      <span className="[overflow-wrap:anywhere]">
        <Trans k={`settings.avvisi.s.${key}` as const} slots={slots} />
      </span>
      {rule.when.trim() !== "" && (
        <span className="text-[12.5px] text-muted [overflow-wrap:anywhere]">
          {t("settings.avvisi.s.when", { when: describeCondition(rule.when) })}
        </span>
      )}
      {rule.message !== "" && (
        <span className="text-[12.5px] text-muted [overflow-wrap:anywhere]">
          {t("settings.avvisi.s.message", { message: rule.message })}
        </span>
      )}
    </span>
  );
}

const plain = (r: OrgRule, t: ReturnType<typeof useT>) =>
  `${r.process_name}: ${t(`settings.avvisi.f.event.${r.event}` as const)}${r.stage ? ` · ${r.stage}` : ""}`;

// ---------------------------------------------------------------------------------------------------
// Elenco e azioni

/**
 * Le regole di un processo (`processKey`) o di tutti quelli che la persona vede. Con «Nuova regola» e la
 * modifica sul posto; cancellare chiede conferma.
 */
export function AlertRules({ processKey }: { processKey?: string }) {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({
    queryKey: ["org-rules", processKey ?? "all"],
    queryFn: () => noticesApi.list(processKey),
    retry: false,
  });
  const [editing, setEditing] = useState<string | null>(null); // id della regola, "new" per una nuova
  const refresh = () => qc.invalidateQueries({ queryKey: ["org-rules"] });
  const save = useMutation({
    mutationFn: ({ id, input }: { id: string | null; input: OrgRuleInput }) =>
      id ? noticesApi.update(id, input) : noticesApi.create(input),
    onSuccess: () => {
      setEditing(null);
      void refresh();
    },
  });
  const toggle = useMutation({
    mutationFn: (r: OrgRule) => noticesApi.update(r.id, { ...inputOf(r), enabled: !r.enabled }),
    onSuccess: () => void refresh(),
  });
  const remove = useMutation({ mutationFn: (r: OrgRule) => noticesApi.remove(r.id), onSuccess: () => void refresh() });

  if (list.isPending) return <Loading className="text-muted" />;
  if (list.error instanceof ApiError && list.error.status === 403)
    return (
      <p className="m-0 text-muted" role="status">
        {t("settings.avvisi.noProcess")}
      </p>
    );
  if (list.error) return <ErrorNote error={list.error} />;
  const data = list.data;
  const editable = data.processes.filter((p) => p.can_edit);
  const byProcess = new Map<string, OrgRule[]>();
  for (const r of data.items) byProcess.set(r.process, [...(byProcess.get(r.process) ?? []), r]);
  const groups = [...byProcess.entries()];

  return (
    <div className="flex min-w-0 max-w-3xl flex-col gap-4" data-testid="avvisi-regole">
      {data.items.length === 0 && editing !== "new" && (
        <p className="m-0 text-muted" role="status">
          {t(processKey ? "settings.avvisi.empty" : "settings.avvisi.emptyAll")}
        </p>
      )}
      {groups.map(([key, rules]) => (
        <section key={key} className="flex min-w-0 flex-col" aria-label={rules[0].process_name}>
          {!processKey && <SectionTitle>{rules[0].process_name}</SectionTitle>}
          <ul className="m-0 flex list-none flex-col p-0">
            {rules.map((r) =>
              editing === r.id ? (
                <li key={r.id} className="border-b border-hair py-3">
                  <RuleForm
                    initial={inputOf(r)}
                    data={data}
                    lockProcess
                    editingExisting
                    pending={save.isPending}
                    error={save.error}
                    onCancel={() => {
                      setEditing(null);
                      save.reset();
                    }}
                    onSave={(input) => save.mutate({ id: r.id, input })}
                  />
                </li>
              ) : (
                <li
                  key={r.id}
                  className="flex min-w-0 flex-col gap-2 border-b border-hair py-3"
                  data-testid="avvisi-regola"
                >
                  <div className="flex min-w-0 flex-wrap items-start gap-x-3 gap-y-1">
                    <span className={`min-w-0 flex-1 basis-64 ${r.enabled ? "" : "text-muted"}`}>
                      <RuleSentence rule={r} />
                    </span>
                    <span
                      className={`border px-1.5 text-[11.5px] font-semibold ${r.enabled ? "border-rule text-fg" : "border-hair text-muted"}`}
                    >
                      {t(r.enabled ? "settings.avvisi.on" : "settings.avvisi.off")}
                    </span>
                  </div>
                  {r.created_by_name && (
                    <span className="text-[12px] text-muted">
                      {t("settings.avvisi.createdBy", { name: r.created_by_name })}
                    </span>
                  )}
                  {r.can_edit ? (
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        className="btn touch-44"
                        aria-label={t("settings.avvisi.editAria", { sentence: plain(r, t) })}
                        onClick={() => {
                          save.reset();
                          setEditing(r.id);
                        }}
                      >
                        {t("settings.avvisi.edit")}
                      </button>
                      <button
                        type="button"
                        className="btn touch-44"
                        disabled={toggle.isPending}
                        onClick={() => toggle.mutate(r)}
                      >
                        {t(r.enabled ? "settings.avvisi.turnOff" : "settings.avvisi.turnOn")}
                      </button>
                      <ConfirmButton
                        label={t("settings.avvisi.delete")}
                        confirm={t("settings.avvisi.deleteConfirm")}
                        danger
                        pending={remove.isPending}
                        title={t("settings.avvisi.deleteAria", { sentence: plain(r, t) })}
                        onConfirm={() => remove.mutate(r)}
                      />
                    </div>
                  ) : (
                    <span className="text-[12.5px] text-muted">{t("settings.avvisi.readOnly")}</span>
                  )}
                </li>
              ),
            )}
          </ul>
        </section>
      ))}
      <MutError errors={[toggle.error, remove.error]} />
      {editing === "new" ? (
        <RuleForm
          // Il processo lo sceglie la persona, non l'ordine dell'elenco; con uno solo non c'è niente da scegliere.
          initial={emptyInput(processKey ?? (editable.length === 1 ? editable[0].key : ""))}
          data={data}
          lockProcess={!!processKey}
          pending={save.isPending}
          error={save.error}
          onCancel={() => {
            setEditing(null);
            save.reset();
          }}
          onSave={(input) => save.mutate({ id: null, input })}
        />
      ) : (
        editable.length > 0 && (
          <div>
            <button
              type="button"
              className="btn btn-primary touch-44"
              data-testid="avvisi-nuova"
              onClick={() => {
                save.reset();
                setEditing("new");
              }}
            >
              {t("settings.avvisi.new")}
            </button>
          </div>
        )
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------------------------------
// Modulo

function RuleForm({
  initial,
  data,
  lockProcess,
  editingExisting,
  pending,
  error,
  onSave,
  onCancel,
}: {
  initial: OrgRuleInput;
  data: OrgRuleList;
  lockProcess: boolean;
  editingExisting?: boolean;
  pending: boolean;
  error: unknown;
  onSave: (r: OrgRuleInput) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [r, setR] = useState<OrgRuleInput>(initial);
  const patch = (p: Partial<OrgRuleInput>) => setR((x) => ({ ...x, ...p }));
  // All'apertura il fuoco va sul primo campo, come negli altri moduli.
  const formRef = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const first = formRef.current?.querySelector<HTMLElement>("input:not([type=hidden]), select, textarea, button");
    first?.focus();
  }, []);
  const proc = data.processes.find((p) => p.key === r.process);
  const processOptions = useMemo(
    () => data.processes.filter((p) => p.can_edit).map((p) => ({ value: p.key, label: p.name })),
    [data.processes],
  );
  const stageOptions = (proc?.phases ?? []).map((s) => ({ value: s, label: s }));
  const ready = inputReady(r);
  return (
    <form
      ref={formRef}
      className="flex min-w-0 flex-col gap-4 border border-hair p-3"
      aria-label={t("settings.avvisi.f.title")}
      data-testid="avvisi-modulo"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) onSave(r);
      }}
    >
      <h4 className="m-0 text-[14px] font-bold">{t("settings.avvisi.f.title")}</h4>
      {!lockProcess && (
        <label className="flex min-w-0 flex-col gap-1 md:max-w-md">
          <span className="label">{t("settings.avvisi.process")}</span>
          <OptionSelect
            aria-label={t("settings.avvisi.process")}
            value={r.process}
            options={processOptions}
            placeholder={t("settings.avvisi.processPlaceholder")}
            onChange={(v) => patch({ process: v, stage: "", when: "" })}
          />
        </label>
      )}
      <div className="flex min-w-0 flex-col gap-3 md:flex-row">
        <label className="flex min-w-0 flex-col gap-1 md:w-72">
          <span className="label">{t("settings.avvisi.f.event")}</span>
          <OptionSelect
            aria-label={t("settings.avvisi.f.event")}
            value={r.event}
            options={ORG_EVENTS.map((e) => ({ value: e, label: t(`settings.avvisi.f.event.${e}` as const) }))}
            onChange={(v) => patch({ event: v as OrgEvent, stage: v === "created" ? "" : r.stage })}
          />
        </label>
        {r.event !== "created" && (
          <label className="flex min-w-0 flex-1 flex-col gap-1 md:max-w-sm">
            <span className="label">{t("settings.avvisi.f.stage")}</span>
            <OptionSelect
              aria-label={t("settings.avvisi.f.stage")}
              value={r.stage}
              options={stageOptions}
              placeholder={t("settings.avvisi.f.stagePlaceholder")}
              noneLabel={r.event === "approval_opened" ? t("settings.avvisi.f.stageAny") : undefined}
              onChange={(v) => patch({ stage: v })}
            />
            {proc && proc.phases.length === 0 && (
              <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.noStages")}</span>
            )}
          </label>
        )}
      </div>
      {proc && (
        <div className="min-w-0">
          <ConditionBuilder
            key={proc.key}
            label={t("settings.avvisi.f.when")}
            value={r.when}
            onChange={(v) => patch({ when: v })}
            type={proc.type}
            empty={t("settings.avvisi.f.whenAlways")}
          />
        </div>
      )}
      <Recipients data={data} value={r.recipients} onChange={(recipients) => patch({ recipients })} />
      <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
        <legend className="label p-0">{t("settings.avvisi.f.channel")}</legend>
        <span className="font-medium">{t("settings.avvisi.f.inApp")}</span>
        <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.inAppHint")}</span>
        <label className="flex min-h-11 items-center gap-2 md:min-h-0">
          <input
            type="checkbox"
            className="size-4 accent-[var(--accent)]"
            checked={r.email}
            disabled={!data.email_available && !r.email}
            onChange={(e) => patch({ email: e.target.checked })}
          />
          {t("settings.avvisi.f.email")}
        </label>
        {!data.email_available && <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.emailOff")}</span>}
      </fieldset>
      <label className="flex min-w-0 flex-col gap-1 md:max-w-xl">
        <span className="label">{t("settings.avvisi.f.message")}</span>
        <input
          className="field"
          maxLength={300}
          value={r.message}
          placeholder={t("settings.avvisi.f.messagePlaceholder")}
          onChange={(e) => patch({ message: e.target.value })}
        />
        <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.messageHelp")}</span>
      </label>
      {editingExisting && (
        <label className="flex min-h-11 items-center gap-2 md:min-h-0">
          <input
            type="checkbox"
            className="size-4 accent-[var(--accent)]"
            checked={r.enabled}
            onChange={(e) => patch({ enabled: e.target.checked })}
          />
          {t("settings.avvisi.f.enabled")}
        </label>
      )}
      <MutError errors={[error]} />
      {!ready && (
        <span className="text-[12.5px] text-muted">
          {t(r.process ? "settings.avvisi.f.missing" : "settings.avvisi.f.missingProcess")}
        </span>
      )}
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={!ready || pending}>
          {pending
            ? t("settings.avvisi.saving")
            : t(editingExisting ? "settings.avvisi.save" : "settings.avvisi.create")}
        </button>
        <button type="button" className="btn touch-44" onClick={onCancel}>
          {t("settings.avvisi.cancel")}
        </button>
      </div>
    </form>
  );
}

/** I destinatari: una riga per destinatario, con il tipo e la scelta della persona, del gruppo, del ruolo o dell'organo. */
function Recipients({
  data,
  value,
  onChange,
}: {
  data: OrgRuleList;
  value: OrgRecipient[];
  onChange: (v: OrgRecipient[]) => void;
}) {
  const t = useT();
  const set = (i: number, c: OrgRecipient) => onChange(value.map((x, j) => (j === i ? c : x)));
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
      <legend className="label p-0">{t("settings.avvisi.f.recipients")}</legend>
      {value.map((c, i) => (
        <div
          key={i}
          className="flex min-w-0 flex-col gap-2 md:flex-row md:items-start"
          data-testid="avvisi-destinatario"
        >
          <OptionSelect
            className="field md:w-56"
            aria-label={`${t("settings.avvisi.f.kind")} (${t("settings.avvisi.f.recipient", { n: i + 1 })})`}
            value={c.kind}
            options={ORG_RECIPIENT_KINDS.map((k) => ({
              value: k,
              label: t(`settings.avvisi.f.kind.${k}` as const),
            }))}
            onChange={(k) => set(i, { kind: k as OrgRecipientKind })}
          />
          <div className="min-w-0 flex-1 md:max-w-md">
            <RecipientPick data={data} c={c} n={i + 1} onChange={(next) => set(i, next)} />
          </div>
          <button
            type="button"
            className="btn touch-44 self-start"
            aria-label={t("settings.avvisi.f.removeRecipient", { n: i + 1 })}
            onClick={() => onChange(value.filter((_, j) => j !== i))}
          >
            {t("settings.avvisi.delete")}
          </button>
        </div>
      ))}
      <div>
        <button
          type="button"
          className="btn touch-44"
          data-testid="avvisi-aggiungi-destinatario"
          onClick={() => onChange([...value, { kind: "group" }])}
        >
          {t("settings.avvisi.f.addRecipient")}
        </button>
      </div>
    </fieldset>
  );
}

function RecipientPick({
  data,
  c,
  n,
  onChange,
}: {
  data: OrgRuleList;
  c: OrgRecipient;
  n: number;
  onChange: (c: OrgRecipient) => void;
}) {
  const t = useT();
  const label = t("settings.avvisi.f.recipient", { n });
  if (c.kind === "group" || c.kind === "member") {
    return (
      <EntitySelect
        key={c.kind}
        kind={c.kind}
        className="field min-w-0"
        aria-label={label}
        memory={`avvisi.${c.kind}`}
        value={c.id ?? ""}
        onChange={(id) => onChange({ kind: c.kind, id })}
      />
    );
  }
  if (c.kind === "role") {
    return (
      <>
        <OptionSelect
          aria-label={label}
          value={c.key ?? ""}
          placeholder={t("settings.avvisi.f.rolePlaceholder")}
          options={data.roles.map((x) => ({ value: x.key, label: x.name }))}
          onChange={(key) => onChange({ kind: "role", key })}
        />
        {data.roles.length === 0 && <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.noRoles")}</span>}
      </>
    );
  }
  return (
    <>
      <OptionSelect
        aria-label={label}
        value={c.id ?? ""}
        placeholder={t("settings.avvisi.f.bodyPlaceholder")}
        options={data.bodies.map((x) => ({ value: x.key, label: x.name }))}
        onChange={(id) => onChange({ kind: "body", id })}
      />
      {data.bodies.length === 0 && <span className="text-[12.5px] text-muted">{t("settings.avvisi.f.noBodies")}</span>}
    </>
  );
}

// ---------------------------------------------------------------------------------------------------
// Viste

/** Scheda «Avvisi» della pagina di un processo. */
export function ProcessAlerts({ processKey }: { processKey: string }) {
  const t = useT();
  return (
    <div className="flex min-w-0 max-w-4xl flex-col gap-4" data-testid="avvisi-processo">
      <p className="m-0 text-[13px] text-muted">{t("settings.avvisi.intro")}</p>
      <AlertRules processKey={processKey} />
    </div>
  );
}

/** Le azioni di questa pagina: le pubblicazioni dei processi stanno nella pagina del processo. */
const NOTICE_ACTIONS = ["notification_rule"];

/** Configurazione → Avvisi dell'organizzazione: tutte le regole che la persona vede, e «Ultime modifiche qui». */
export function AvvisiOrganizzazione() {
  const t = useT();
  const me = useMe();
  const canAll = managesAll(me.data, "processes");
  const list = useQuery({ queryKey: ["org-rules", "all"], queryFn: () => noticesApi.list(), retry: false });
  const editable = (list.data?.processes ?? []).filter((p) => p.can_edit);
  return (
    <>
      <PageHeader path={t("settings.avvisi.path")} title={t("settings.avvisi.title")} />
      <div className="flex min-w-0 flex-col gap-5 px-4 pb-12 md:px-7">
        <div className="flex max-w-3xl flex-col gap-2">
          <p className="m-0 text-muted">{t("settings.avvisi.intro")}</p>
          <p className="m-0 text-muted">{t("settings.avvisi.intro2")}</p>
        </div>
        <AlertRules />
        {hasPerm(me.data?.active_tenant?.permissions ?? [], "tenant.admin") && <DeviceAlertsSetting />}
        {/* L'area intera a chi gestisce tutti i processi; a chi ne gestisce alcuni, quelli suoi. */}
        {canAll ? (
          <LatestChanges area="processes" azioni={NOTICE_ACTIONS} />
        ) : (
          editable
            .slice(0, 3)
            .map((p) => (
              <LatestChanges key={p.key} area="processes" kind="process" objectKey={p.key} azioni={NOTICE_ACTIONS} />
            ))
        )}
      </div>
    </>
  );
}
