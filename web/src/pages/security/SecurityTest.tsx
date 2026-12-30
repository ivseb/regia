// Un test di sicurezza (pentest, DAST, revisione del codice, audit): dati, lista di preparazione, rilievi in blocco e verifica
// in blocco dei requisiti coperti. La pagina propria e la scheda dell'elemento mostrano lo stesso corpo.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { featureOn } from "../../modules";
import { SecureAssignments } from "../suppliers/Assignments";
import { Transitions } from "../elements/Transitions";
import {
  sectestApi,
  TEST_KINDS,
  TEST_OUTCOMES,
  type BulkResult,
  type ChecklistItem,
  type FindingInput,
  type TestKind,
  type TestView,
} from "../../api/sectestApi";

const SEVERITIES = ["critical", "high", "medium", "low"] as const;
const METHODS = ["pentest", "audit", "manual", "evidence"] as const;

export function TestSecurityPage({ refKey }: { refKey: string }) {
  const t = useT();
  const v = useQuery({ queryKey: ["sectest", refKey], queryFn: () => sectestApi.get(refKey) });
  return (
    <div>
      <PageHeader path={t("security.path")} title={v.data ? `${v.data.key} · ${v.data.title}` : t("security.title")} />
      <div className="px-4 pb-8 md:px-7">
        <TestSecurityBody refKey={refKey} />
      </div>
    </div>
  );
}

export function TestSecurityBody({ refKey, embedded = false }: { refKey: string; embedded?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const v = useQuery({ queryKey: ["sectest", refKey], queryFn: () => sectestApi.get(refKey) });
  const detail = useQuery({
    queryKey: ["sectest", refKey, "detail"],
    queryFn: () => api.element(refKey),
    enabled: !embedded,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["sectest", refKey] });
    void qc.invalidateQueries({ queryKey: ["element", refKey] });
  };
  const d = v.data;
  if (v.isPending) return <Loading />;
  if (!d) return <ErrorNote error={v.error} />;
  return (
    <div className="flex max-w-[980px] flex-col gap-6">
      {!embedded && detail.data && <Transitions detail={detail.data} onDone={refresh} />}
      <Summary d={d} />
      {d.can.findings && featureOn(me.data, "changes") && featureOn(me.data, "security_tests") && (
        <SecureAssignments test={d.key} concluded={d.stage === "concluded"} />
      )}
      {d.can.edit && d.stage !== "cancelled" && <EditForm d={d} onDone={refresh} />}
      {(d.checklist_items.length > 0 || d.stage === "preparing") && <Checklist d={d} onDone={refresh} />}
      <Findings d={d} onDone={refresh} />
      {d.stage === "concluded" && d.outcome !== "failed" && d.can.verify && <VerifyBlock d={d} onDone={refresh} />}
      {d.stage === "concluded" && d.verified_requirements > 0 && (
        <p className="m-0 text-muted">{t("security.verified.count", { n: d.verified_requirements })}</p>
      )}
    </div>
  );
}

function Summary({ d }: { d: TestView }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.summary")}>
      <SectionTitle>{t("security.summary")}</SectionTitle>
      <dl className="m-0 grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1">
        <dt className="text-muted">{t("security.f.kind")}</dt>
        <dd className="m-0">{t(`security.kind.${d.kind}`)}</dd>
        <dt className="text-muted">{t("security.f.stage")}</dt>
        <dd className="m-0">{t(`security.stage.${d.stage}`)}</dd>
        <dt className="text-muted">{t("security.f.applications")}</dt>
        <dd className="m-0 flex flex-wrap gap-x-3">
          {d.applications.map((a) => (
            <Link key={a.id} to="/e/$key" params={{ key: a.key }}>
              {a.code ?? a.key}
              {d.versions[a.key] || d.versions[a.code ?? ""] ? ` ${d.versions[a.key] ?? d.versions[a.code ?? ""]}` : ""}
            </Link>
          ))}
        </dd>
        {d.project && (
          <>
            <dt className="text-muted">{t("security.f.project")}</dt>
            <dd className="m-0">
              <Link to="/e/$key" params={{ key: d.project.key }}>
                {d.project.title}
              </Link>
            </dd>
          </>
        )}
        {d.provider && (
          <>
            <dt className="text-muted">{t("security.f.provider")}</dt>
            <dd className="m-0">
              {d.provider}
              {d.external_ref ? ` · ${d.external_ref}` : ""}
            </dd>
          </>
        )}
        {(d.window_from || d.window_to) && (
          <>
            <dt className="text-muted">{t("security.f.window")}</dt>
            <dd className="m-0">{[d.window_from, d.window_to].filter(Boolean).join(" → ")}</dd>
          </>
        )}
        {d.outcome && (
          <>
            <dt className="text-muted">{t("security.f.outcome")}</dt>
            <dd className="m-0">{t(`security.outcome.${d.outcome}`)}</dd>
          </>
        )}
        {d.scope && (
          <>
            <dt className="text-muted">{t("security.f.scope")}</dt>
            <dd className="m-0 whitespace-pre-wrap">{d.scope}</dd>
          </>
        )}
        {d.report_url && (
          <>
            <dt className="text-muted">{t("security.f.report")}</dt>
            <dd className="m-0 break-all">
              <a href={d.report_url} target="_blank" rel="noreferrer noopener">
                {d.report_url}
              </a>
            </dd>
          </>
        )}
        <dt className="text-muted">{t("security.f.owner")}</dt>
        <dd className="m-0">{d.owners.map((o) => o.name).join(", ") || "—"}</dd>
      </dl>
    </section>
  );
}

function EditForm({ d, onDone }: { d: TestView; onDone: () => void }) {
  const t = useT();
  const locked = d.stage === "concluded";
  // Esito e rapporto si chiedono da quando il test è in corso; se ci sono già, restano modificabili.
  const results = locked || d.stage === "running" || !!d.outcome || !!d.report_url;
  const [f, setF] = useState({
    provider: d.provider,
    external_ref: d.external_ref ?? "",
    window_from: d.window_from ?? "",
    window_to: d.window_to ?? "",
    scope: d.scope,
    outcome: d.outcome ?? "",
    report_url: d.report_url ?? "",
  });
  // Tipo, applicazioni con la versione provata e progetto. Il tipo si cambia solo finché il test è «Richiesto».
  const versionOf = (a: { key: string; code?: string }) => d.versions[a.key] ?? d.versions[a.code ?? ""] ?? "";
  const [kind, setKind] = useState<TestKind>(d.kind);
  const [apps, setApps] = useState<string[]>(d.applications.map((a) => a.id));
  const [versions, setVersions] = useState<Record<string, string>>(() =>
    Object.fromEntries(d.applications.map((a) => [a.id, versionOf(a)])),
  );
  const [project, setProject] = useState(d.project?.id ?? "");
  const hints = Object.fromEntries(d.applications.map((a) => [a.id, a.title]));
  const m = useMutation({
    mutationFn: () =>
      sectestApi.update(
        d.key,
        locked
          ? { report_url: f.report_url }
          : {
              ...f,
              ...(d.stage === "requested" && kind !== d.kind ? { kind } : {}),
              applications: apps,
              versions: Object.fromEntries(apps.map((id) => [id, (versions[id] ?? "").trim()])),
              project,
            },
      ),
    onSuccess: onDone,
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.edit")}>
      <SectionTitle>{t("security.edit")}</SectionTitle>
      <form
        className="grid grid-cols-1 gap-3 md:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        {!locked && (
          <>
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.provider")}</span>
              <input className="field" value={f.provider} onChange={set("provider")} />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.externalRef")}</span>
              <input className="field" value={f.external_ref} onChange={set("external_ref")} />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.windowFrom")}</span>
              <input className="field" type="date" value={f.window_from} onChange={set("window_from")} />
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.windowTo")}</span>
              <input className="field" type="date" value={f.window_to} onChange={set("window_to")} />
            </label>
            {d.stage === "requested" && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.f.kind")}</span>
                <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as TestKind)}>
                  {TEST_KINDS.map((k) => (
                    <option key={k} value={k}>
                      {t(`security.kind.${k}`)}
                    </option>
                  ))}
                </Select>
              </label>
            )}
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.project")}</span>
              <EntitySelect
                kind="element"
                types={["project"]}
                memory="test-sicurezza-progetto"
                value={project}
                onChange={setProject}
                hints={d.project ? { [d.project.id]: d.project.title } : undefined}
                noneLabel={t("security.edit.noProject")}
                placeholder={t("security.edit.searchProject")}
                aria-label={t("security.f.project")}
              />
            </label>
            <div className="flex flex-col gap-1 md:col-span-2">
              <span className="label">{t("security.f.applications")}</span>
              <EntitySelect
                kind="application"
                multiple
                value={apps}
                hints={hints}
                onChange={(v) => setApps(v as string[])}
                aria-label={t("security.f.applications")}
              />
              {apps.length === 0 && <span className="text-[12.5px] text-danger">{t("security.edit.needApp")}</span>}
            </div>
            {apps.length > 0 && (
              <div className="grid grid-cols-1 gap-2 md:col-span-2 md:grid-cols-2" data-testid="versioni-test">
                {apps.map((id) => (
                  <label key={id} className="flex min-w-0 flex-col gap-1">
                    <span className="label truncate">
                      {t("security.edit.versionOf", { name: hints[id] ?? t("security.edit.newApp") })}
                    </span>
                    <input
                      className="field font-mono"
                      maxLength={100}
                      value={versions[id] ?? ""}
                      onChange={(e) => setVersions({ ...versions, [id]: e.target.value })}
                    />
                  </label>
                ))}
              </div>
            )}
            <label className="flex flex-col gap-1 md:col-span-2">
              <span className="label">{t("security.f.scope")}</span>
              <textarea className="field" rows={2} value={f.scope} onChange={set("scope")} />
            </label>
            {results && (
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.f.outcome")}</span>
                <Select className="field" value={f.outcome} onChange={set("outcome")}>
                  <option value="">{t("security.outcome.none")}</option>
                  {TEST_OUTCOMES.map((o) => (
                    <option key={o} value={o}>
                      {t(`security.outcome.${o}`)}
                    </option>
                  ))}
                </Select>
              </label>
            )}
          </>
        )}
        {results && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("security.f.report")}</span>
            <input className="field" type="url" value={f.report_url} onChange={set("report_url")} />
          </label>
        )}
        <div className="md:col-span-2">
          <button className="btn touch-44" disabled={m.isPending || (!locked && apps.length === 0)}>
            {t("security.save")}
          </button>
        </div>
      </form>
      <ErrorNote error={m.error} />
    </section>
  );
}

function Checklist({ d, onDone }: { d: TestView; onDone: () => void }) {
  const t = useT();
  const [item, setItem] = useState("");
  const [editing, setEditing] = useState<number | null>(null);
  const set = useMutation({
    mutationFn: (p: { n: number; done: boolean }) => sectestApi.checklistSet(d.key, p.n, { done: p.done }),
    onSuccess: onDone,
  });
  const add = useMutation({
    mutationFn: () => sectestApi.checklistAdd(d.key, item.trim()),
    onSuccess: () => {
      setItem("");
      onDone();
    },
  });
  const open = d.checklist_items.filter((i) => !i.done).length;
  const editable = d.can.edit && d.stage !== "cancelled" && d.stage !== "concluded";
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.checklist")}>
      <SectionTitle
        aside={<span className="text-[12.5px] text-muted">{t("security.checklist.open", { n: open })}</span>}
      >
        {t("security.checklist")}
      </SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("security.checklist.intro")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {d.checklist_items.map((i) => (
          <li key={i.ordinal} className="flex flex-wrap items-center gap-3 border-b border-hair py-2">
            <label className="flex min-w-0 flex-1 items-center gap-2">
              <input
                type="checkbox"
                checked={i.done}
                disabled={!editable || set.isPending}
                onChange={(e) => set.mutate({ n: i.ordinal, done: e.target.checked })}
              />
              <span className={i.done ? "text-muted line-through" : ""}>{i.item}</span>
            </label>
            {i.responsible && <span className="text-[12.5px] text-muted">{i.responsible}</span>}
            {i.due_on && (
              <span className={`text-[12.5px] ${i.late ? "text-danger" : "text-muted"}`}>
                {t(i.late ? "security.checklist.late" : "security.checklist.due", { date: i.due_on })}
              </span>
            )}
            {editable && editing !== i.ordinal && (
              <button
                type="button"
                className="touch-44 text-[12.5px] text-accent underline"
                aria-label={t("security.checklist.editAria", { item: i.item })}
                onClick={() => setEditing(i.ordinal)}
              >
                {t("security.checklist.edit")}
              </button>
            )}
            {editable && editing === i.ordinal && (
              <EntryEditor d={d} i={i} onClose={() => setEditing(null)} onDone={onDone} />
            )}
          </li>
        ))}
      </ul>
      {editable && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (item.trim()) add.mutate();
          }}
        >
          <label className="flex min-w-[16rem] flex-1 flex-col gap-1">
            <span className="label">{t("security.checklist.add")}</span>
            <input className="field" value={item} onChange={(e) => setItem(e.target.value)} />
          </label>
          <button className="btn" disabled={!item.trim() || add.isPending}>
            {t("security.checklist.addBtn")}
          </button>
        </form>
      )}
      <ErrorNote error={set.error ?? add.error} />
    </section>
  );
}

/** Responsabile e scadenza di una voce della preparazione, e «Togli la voce» con la conferma in pagina. */
function EntryEditor({
  d,
  i,
  onClose,
  onDone,
}: {
  d: TestView;
  i: ChecklistItem;
  onClose: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const [who, setWho] = useState(i.responsible_id ?? "");
  const [due, setDue] = useState(i.due_on ?? "");
  const [confirm, setConfirm] = useState(false);
  const save = useMutation({
    mutationFn: () => sectestApi.checklistSet(d.key, i.ordinal, { responsible: who, due_on: due }),
    onSuccess: () => {
      onDone();
      onClose();
    },
  });
  const del = useMutation({
    mutationFn: () => sectestApi.checklistRemove(d.key, i.ordinal),
    onSuccess: () => {
      onDone();
      onClose();
    },
  });
  return (
    <div className="flex basis-full flex-col gap-2 border-l-2 border-hair pl-3" data-testid="voce-editor">
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-[14rem] flex-col gap-1">
          <span className="label">{t("security.checklist.responsible")}</span>
          <EntitySelect
            kind="member"
            value={who}
            onChange={setWho}
            hints={i.responsible_id && i.responsible ? { [i.responsible_id]: i.responsible } : undefined}
            noneLabel={t("security.checklist.nobody")}
            aria-label={t("security.checklist.responsible")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("security.checklist.dueLabel")}</span>
          <input className="field" type="date" value={due} onChange={(e) => setDue(e.target.value)} />
        </label>
        <button type="button" className="btn touch-44" disabled={save.isPending} onClick={() => save.mutate()}>
          {t("security.checklist.saveItem")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {t("security.checklist.cancel")}
        </button>
        {!confirm && (
          <button
            type="button"
            className="touch-44 text-[12.5px] text-muted underline"
            onClick={() => setConfirm(true)}
          >
            {t("security.checklist.remove")}
          </button>
        )}
      </div>
      {confirm && (
        <div
          role="alertdialog"
          aria-labelledby={`togli-voce-${i.ordinal}`}
          className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="conferma-togli-voce"
        >
          <p id={`togli-voce-${i.ordinal}`} className="m-0 font-semibold">
            {t("security.checklist.removeTitle", { item: i.item })}
          </p>
          <p className="m-0 text-[13px] text-muted">
            {i.done ? t("security.checklist.removeDone") : t("security.checklist.removeText")}
          </p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={del.isPending}
              onClick={() => del.mutate()}
            >
              {t("security.checklist.removeYes")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setConfirm(false)}>
              {t("security.checklist.removeNo")}
            </button>
          </div>
        </div>
      )}
      <ErrorNote error={save.error ?? del.error} />
    </div>
  );
}

type Row = { title: string; severity: string; requirements: string; application: string };
const emptyRow = (): Row => ({ title: "", severity: "high", requirements: "", application: "" });

function Findings({ d, onDone }: { d: TestView; onDone: () => void }) {
  const t = useT();
  const [rows, setRows] = useState<Row[]>([emptyRow()]);
  const can = d.can.findings && (d.stage === "running" || d.stage === "concluded");
  const m = useMutation({
    mutationFn: () => {
      const list: FindingInput[] = rows
        .filter((r) => r.title.trim())
        .map((r) => ({
          title: r.title.trim(),
          severity: r.severity,
          application: r.application || undefined,
          requirements: r.requirements
            .split(/[\s,;]+/)
            .map((x) => x.trim())
            .filter(Boolean),
        }));
      return sectestApi.addFindings(d.key, list);
    },
    onSuccess: () => {
      setRows([emptyRow()]);
      onDone();
    },
  });
  const upd = (i: number, k: keyof Row, v: string) => setRows(rows.map((r, j) => (j === i ? { ...r, [k]: v } : r)));
  // Con più applicazioni il server vuole sapere a quale si riferisce ogni rilievo (sectest/findings.go).
  const many = d.applications.length > 1;
  const missingApp = many && rows.some((r) => r.title.trim() && !r.application);
  if (!can && d.findings.length === 0) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.findings")}>
      <SectionTitle>{t("security.findings")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {d.findings.map((f) => (
          <li key={f.id} className="flex flex-wrap items-baseline gap-3 border-b border-hair py-2">
            <span className="font-mono text-[12.5px]">{f.reference}</span>
            <span className="min-w-0 flex-1 break-words">{f.title}</span>
            <span className="text-[12.5px]">{t(`security.sev.${f.severity}`)}</span>
            <span className="text-[12.5px] text-muted">
              {f.open ? t("security.findings.open") : t("security.findings.closed")}
            </span>
            {f.requirements.length > 0 && <span className="text-[12.5px] text-muted">{f.requirements.join(", ")}</span>}
          </li>
        ))}
      </ul>
      {can && (
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            m.mutate();
          }}
        >
          <p className="m-0 text-[12.5px] text-muted">{t("security.findings.intro")}</p>
          {rows.map((r, i) => (
            <div
              key={i}
              className={`grid grid-cols-1 items-end gap-2 ${many ? "md:grid-cols-[2fr_1fr_8rem_1fr]" : "md:grid-cols-[2fr_8rem_1fr]"}`}
            >
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.findings.title")}</span>
                <input className="field" value={r.title} onChange={(e) => upd(i, "title", e.target.value)} />
              </label>
              {many && (
                <label className="flex flex-col gap-1">
                  <span className="label">{t("security.findings.application")}</span>
                  <Select
                    className="field"
                    value={r.application}
                    onChange={(e) => upd(i, "application", e.target.value)}
                    data-testid="rilievo-applicazione"
                  >
                    <option value="">{t("security.findings.chooseApp")}</option>
                    {d.applications.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.title}
                      </option>
                    ))}
                  </Select>
                </label>
              )}
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.findings.severity")}</span>
                <Select className="field" value={r.severity} onChange={(e) => upd(i, "severity", e.target.value)}>
                  {SEVERITIES.map((s) => (
                    <option key={s} value={s}>
                      {t(`security.sev.${s}`)}
                    </option>
                  ))}
                </Select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{t("security.findings.requirements")}</span>
                <input
                  className="field"
                  value={r.requirements}
                  placeholder="REQ-12, REQ-14"
                  onChange={(e) => upd(i, "requirements", e.target.value)}
                />
              </label>
            </div>
          ))}
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn" onClick={() => setRows([...rows, emptyRow()])}>
              {t("security.findings.addRow")}
            </button>
            <button
              className="btn btn-primary"
              disabled={m.isPending || !rows.some((r) => r.title.trim()) || missingApp}
            >
              {t("security.findings.save")}
            </button>
            {missingApp && (
              <span className="self-center text-[12.5px] text-muted">{t("security.findings.needApp")}</span>
            )}
          </div>
        </form>
      )}
      <ErrorNote error={m.error} />
    </section>
  );
}

function VerifyBlock({ d, onDone }: { d: TestView; onDone: () => void }) {
  const t = useT();
  const [methods, setMethods] = useState<string[]>(d.kind === "pentest" || d.kind === "audit" ? [d.kind] : ["manual"]);
  const [preview, setPreview] = useState<BulkResult | null>(null);
  const body = { methods, dry_run: true };
  const prev = useMutation({ mutationFn: () => sectestApi.verify(d.key, body), onSuccess: setPreview });
  const run = useMutation({
    mutationFn: () => sectestApi.verify(d.key, { methods, dry_run: false }),
    onSuccess: (r) => {
      setPreview(r);
      onDone();
    },
  });
  const toggle = (m: string) => {
    setMethods(methods.includes(m) ? methods.filter((x) => x !== m) : [...methods, m]);
    setPreview(null);
  };
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.verify")}>
      <SectionTitle>{t("security.verify")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("security.verify.intro")}</p>
      <fieldset className="m-0 flex flex-wrap gap-4 border-0 p-0">
        <legend className="label mb-1">{t("security.verify.methods")}</legend>
        {METHODS.map((m) => (
          <label key={m} className="flex items-center gap-2">
            <input type="checkbox" checked={methods.includes(m)} onChange={() => toggle(m)} />
            {t(`security.method.${m}`)}
          </label>
        ))}
      </fieldset>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn"
          disabled={methods.length === 0 || prev.isPending}
          onClick={() => prev.mutate()}
        >
          {t("security.verify.preview")}
        </button>
        {preview?.dry_run && preview.verified.length > 0 && (
          <button type="button" className="btn btn-primary" disabled={run.isPending} onClick={() => run.mutate()}>
            {t("security.verify.run", { n: preview.verified.length })}
          </button>
        )}
      </div>
      <ErrorNote error={prev.error ?? run.error} />
      {preview && <Result r={preview} />}
    </section>
  );
}

function Result({ r }: { r: BulkResult }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-2 border border-hair p-3" role="status">
      <p className="m-0 font-semibold">{r.message}</p>
      {r.applications.length > 0 && (
        <ul className="m-0 flex list-none flex-wrap gap-x-4 p-0 text-[12.5px] text-muted">
          {r.applications.map((a) => (
            <li key={a.application}>
              {t("security.verify.perApp", {
                app: a.application,
                verified: a.verified,
                rejected: a.rejected,
                skipped: a.skipped,
              })}
            </li>
          ))}
        </ul>
      )}
      {r.rejected.length > 0 && (
        <details>
          <summary>{t("security.verify.rejected", { n: r.rejected.length })}</summary>
          <ul className="m-0 mt-1 list-none p-0 text-[13px]">
            {r.rejected.map((l, i) => (
              <li key={i}>
                {l.requirement} {l.title} · {l.application} · {l.finding}
              </li>
            ))}
          </ul>
        </details>
      )}
      {r.skipped.length > 0 && (
        <details>
          <summary>{t("security.verify.skipped", { n: r.skipped.length })}</summary>
          <ul className="m-0 mt-1 list-none p-0 text-[13px]">
            {r.skipped.map((l, i) => (
              <li key={i}>
                {l.requirement} {l.title} · {l.application} · {l.detail}
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
