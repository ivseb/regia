// Configurazione → Ambiente di prova: un tenant di prova
// collegato, con una copia della configurazione, in cui si lavora con le pagine normali; «Promuovi»
// porta nel principale gli oggetti scelti, con «Cosa cambia» per ognuno. Vedi internal/api/sandbox.go.
import { roleName } from "../elements/ElementSections";
import { useState } from "react";
import { useEnterTenant } from "./useEnterTenant";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { Definition } from "../../api";
import {
  PROVA_KINDS,
  sandboxApi,
  type TestChange,
  type TestItem,
  type TestKind,
  type TestState,
} from "../../api/sandboxApi";
import { diffList, show, type Change } from "../../configHub/differences";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

export function ProvaPage() {
  const t = useT();
  const state = useQuery({ queryKey: ["sandbox"], queryFn: sandboxApi.state });
  return (
    <>
      <PageHeader path={t("settings.prova.path")} title={t("settings.prova.title")} aiuto={t("settings.prova.intro")} />
      <div className="flex max-w-[860px] flex-col gap-6 px-4 pb-12 md:px-7">
        {state.isPending && <Loading />}
        {!state.data && <ErrorNote error={state.error} />}
        {state.data?.role === "none" && <Create canManage={state.data.can_manage} />}
        {state.data && state.data.role !== "none" && <Linked s={state.data} />}
        <Scope />
      </div>
    </>
  );
}

function Scope() {
  const t = useT();
  return (
    <section className="flex flex-col gap-2" aria-label={t("settings.prova.scope.title")}>
      <SectionTitle>{t("settings.prova.scope.title")}</SectionTitle>
      <p className="m-0 text-[13px]">
        <span className="font-semibold">{t("settings.prova.scope.copy")}</span> {t("settings.prova.scope.copyText")}
      </p>
      <p className="m-0 text-[13px]">
        <span className="font-semibold">{t("settings.prova.scope.promote")}</span>{" "}
        {t("settings.prova.scope.promoteText")}
      </p>
      <p className="m-0 text-[13px] text-muted">
        <span className="font-semibold">{t("settings.prova.scope.no")}</span> {t("settings.prova.scope.noText")}
      </p>
    </section>
  );
}

function Create({ canManage }: { canManage: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [sample, setSample] = useState(false);
  const create = useSingleSubmission({
    mutationFn: () => sandboxApi.create(sample),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["sandbox"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    },
  });
  return (
    <section
      className="flex flex-col gap-3 border border-rule p-4"
      aria-label={t("settings.prova.none.title")}
      data-testid="prova-crea"
    >
      <h2 className="m-0 text-[16px] font-bold">{t("settings.prova.none.title")}</h2>
      <p className="m-0 text-muted">{t("settings.prova.none.text")}</p>
      <label className="flex min-h-11 items-start gap-2.5">
        <input type="checkbox" className="mt-1 size-5" checked={sample} onChange={(e) => setSample(e.target.checked)} />
        <span className="flex flex-col">
          <span>{t("settings.prova.none.sample")}</span>
          <span className="text-[12.5px] text-muted">{t("settings.prova.none.sampleHelp")}</span>
        </span>
      </label>
      <ErrorNote error={create.error} />
      <div>
        <button className="btn btn-primary" disabled={!canManage || create.isPending} onClick={() => create.mutate()}>
          {create.isPending ? t("settings.prova.none.creating") : t("settings.prova.none.create")}
        </button>
      </div>
    </section>
  );
}

function Linked({ s }: { s: TestState }) {
  const t = useT();
  const qc = useQueryClient();
  const enter = useEnterTenant();
  const [confirm, setConfirm] = useState(false);
  const inTest = s.role === "sandbox";
  const recreate = useMutation({
    mutationFn: sandboxApi.recreate,
    onSuccess: () => {
      setConfirm(false);
      qc.invalidateQueries({ queryKey: ["sandbox"] });
    },
  });
  return (
    <>
      <section
        className="flex flex-col gap-3 border border-rule p-4"
        aria-label={t("settings.prova.linked.title")}
        data-testid="prova-collegata"
      >
        <h2 className="m-0 text-[16px] font-bold">
          {inTest ? t("settings.prova.linked.inTest") : t("settings.prova.linked.title")}
        </h2>
        <p className="m-0">
          {inTest
            ? t("settings.prova.linked.principale", { name: s.linked?.name ?? "" })
            : t("settings.prova.linked.prova", { name: s.linked?.name ?? "" })}
        </p>
        <p className="m-0 text-[12.5px] text-muted">
          {t("settings.prova.linked.date", { created: date(s.created_at), refreshed: date(s.refreshed_at) })}
          {s.with_sample ? ` · ${t("settings.prova.linked.campione")}` : ""}
        </p>
        <div className="flex flex-wrap gap-2">
          {s.linked && (
            <button
              className="btn btn-primary"
              disabled={enter.isPending}
              onClick={() => enter.mutate(s.linked!.tenant_id)}
            >
              {inTest ? t("settings.prova.linked.backToPrimary") : t("settings.prova.linked.entra")}
            </button>
          )}
          {s.can_manage && !confirm && (
            <button className="btn" onClick={() => setConfirm(true)}>
              {t("settings.prova.linked.recreate")}
            </button>
          )}
        </div>
        {confirm && (
          <div
            role="alertdialog"
            aria-label={t("settings.prova.linked.recreate")}
            className="flex flex-col gap-2 border border-flag p-3"
            data-testid="prova-ricrea"
          >
            <p className="m-0 text-[13px]">{t("settings.prova.linked.recreateExplain")}</p>
            <div className="flex flex-wrap gap-2">
              <button className="btn btn-primary" disabled={recreate.isPending} onClick={() => recreate.mutate()}>
                {recreate.isPending
                  ? t("settings.prova.linked.recreating")
                  : t("settings.prova.linked.recreateConfirm")}
              </button>
              <button className="btn" onClick={() => setConfirm(false)}>
                {t("settings.common.annulla")}
              </button>
            </div>
          </div>
        )}
        <ErrorNote error={enter.error ?? recreate.error} />
      </section>
      {s.can_manage && <Promote inTest={inTest} />}
      {s.can_manage && <History />}
    </>
  );
}

// ---------------------------------------------------------------------
// Promuovi

function Promote({ inTest }: { inTest: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const diff = useQuery({ queryKey: ["sandbox", "diff"], queryFn: sandboxApi.diff });
  const [off, setOff] = useState<Set<string>>(new Set());
  const [touched, setTouched] = useState(false);
  const [done, setDone] = useState<number | null>(null);
  const items = diff.data?.items ?? [];
  const id = (i: TestItem) => `${i.kind}/${i.key}`;
  // Preselezionati gli oggetti senza conflitto; chi ha toccato le caselle decide da sé.
  const checked = (i: TestItem) => (touched ? !off.has(id(i)) : !i.conflict);
  const picked = items.filter(checked);
  const promote = useMutation({
    mutationFn: () => sandboxApi.promote(picked.map((i) => ({ kind: i.kind, key: i.key }))),
    onSuccess: (r) => {
      setDone(r.promoted.length);
      setTouched(false);
      setOff(new Set());
      qc.invalidateQueries({ queryKey: ["sandbox"] });
      // Le pagine di configurazione del principale mostrano subito il nuovo.
      qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== "me" && q.queryKey[0] !== "sandbox" });
    },
  });
  const toggle = (i: TestItem) => {
    const next = new Set(touched ? off : items.filter((x) => !checked(x)).map(id));
    if (next.has(id(i))) next.delete(id(i));
    else next.add(id(i));
    setTouched(true);
    setOff(next);
  };
  return (
    <section
      className="flex flex-col gap-3"
      aria-label={t("settings.prova.promote.title")}
      data-testid="prova-promuovi"
    >
      <SectionTitle>{t("settings.prova.promote.title")}</SectionTitle>
      <p className="m-0 text-[13px] text-muted">
        {inTest ? t("settings.prova.promote.fromTest") : t("settings.prova.promote.fromMain")}
      </p>
      {diff.isPending && <Loading />}
      <ErrorNote error={diff.error} />
      {diff.data && items.length === 0 && (
        <p className="m-0 text-muted" role="status">
          {t("settings.prova.promote.nessuna")}
        </p>
      )}
      {done !== null && (
        <p role="status" className="m-0 font-semibold text-ok" data-testid="prova-promosso">
          {t("settings.prova.promote.fatto", { count: done })}
        </p>
      )}
      {PROVA_KINDS.map((kind) => {
        const rows = items.filter((i) => i.kind === kind);
        if (rows.length === 0) return null;
        return (
          <div key={kind} className="flex flex-col">
            <span className="label">{t(`settings.prova.kind.${kind}` as Key)}</span>
            {rows.map((i) => (
              <ItemRow key={id(i)} item={i} on={checked(i)} onToggle={() => toggle(i)} />
            ))}
          </div>
        );
      })}
      {items.length > 0 && (
        <div className="flex flex-wrap items-center gap-3">
          <button
            className="btn btn-primary"
            disabled={picked.length === 0 || promote.isPending}
            onClick={() => promote.mutate()}
          >
            {promote.isPending
              ? t("settings.prova.promote.promoting")
              : t("settings.prova.promote.button", { count: picked.length })}
          </button>
          <span className="text-[12.5px] text-muted">{t("settings.prova.promote.nota")}</span>
        </div>
      )}
      <ErrorNote error={promote.error} />
    </section>
  );
}

const SHORT = 160;
const short = (v: unknown) => {
  const s = show(v);
  return s.length > SHORT ? `${s.slice(0, SHORT)}…` : s;
};

function ItemRow({ item, on, onToggle }: { item: TestItem; on: boolean; onToggle: () => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const defChanges = item.before_def || item.after_def ? diffDefinitions(item.before_def, item.after_def, t) : [];
  return (
    <div
      className="flex flex-col border-b border-hair py-1"
      data-testid={`prova-voce-${item.kind}-${item.key}`}
      data-change={item.change}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <label className="flex min-h-11 min-w-0 flex-1 basis-56 items-center gap-2.5">
          <input
            type="checkbox"
            className="size-5 shrink-0"
            checked={on}
            onChange={onToggle}
            aria-label={t("settings.prova.promote.choose", { name: item.name })}
          />
          <span className="min-w-0 break-words font-semibold">{item.name}</span>
        </label>
        <span className="font-mono text-[11.5px] text-muted">{t(`settings.prova.change.${item.change}` as Key)}</span>
        <button className="btn btn-quiet touch-44 text-[13px]" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
          {t("settings.prova.whatChanges")}
        </button>
      </div>
      {item.conflict && (
        <p role="note" className="m-0 pb-1 pl-8 text-[12.5px] text-danger">
          {t("settings.prova.conflitto")}
        </p>
      )}
      {open && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0 pb-2 pl-0 md:pl-8" data-testid="prova-cosa-cambia">
          {item.changes.length === 0 && defChanges.length === 0 && (
            <li className="text-[13px] text-muted">{t("settings.prova.noDetail")}</li>
          )}
          {item.changes.map((c, i) => (
            <ChangeLine key={i} c={c} />
          ))}
          {defChanges.map((c, i) => (
            <li key={`d${i}`} className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]">
              <span className="font-semibold">{c.label}</span>
              <span className="break-words text-muted">
                {t("settings.prova.inMain")}: {c.before}
              </span>
              <span className="break-words">
                {t("settings.prova.inSandbox")}: {c.after}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const ATTRS = new Set([
  "name",
  "description",
  "data_type",
  "multi",
  "settings",
  "aliases",
  "help",
  "default",
  "archived",
  "options",
  "plural_name",
  "icon",
  "color",
  "portal",
  "labels",
  "fields",
  "type",
  "priority",
  "applies_when",
  "mode",
  "rules",
  "override_enabled",
  "override_hours",
  "kind",
  "approval_limit_cents",
  "quorum",
  "inline_decision",
  "definition",
  "required",
  "ordinal",
  "private",
  "show_in_list",
  "condition",
  "section",
  "visible_when",
  "required_from",
  "category",
  // Blocchi per fase (migrazione 0181): dei campi e dei dati del modulo, con il modo dei predefiniti.
  "editable_until",
  "data_locks",
  "lock_corrections",
  "lock_mode",
]);

function ChangeLine({ c }: { c: TestChange }) {
  const t = useT();
  const lab = (a: string) => (ATTRS.has(a) ? t(`settings.prova.attr.${a}` as Key) : a);
  let label = lab(c.attr);
  if ((c.attr === "data_locks" || c.attr === "lock_corrections") && c.sub) {
    // Blocco per fase di un dato del modulo: «fino a Valutazione» → «fino a Triage» (vuoto = mai bloccato);
    // e come si corregge quando è bloccato (vuoto = si torna indietro di fase).
    const fix = c.attr === "lock_corrections";
    const until = (v: unknown) =>
      fix
        ? v
          ? t("sandbox.block.fixHere", { who: String(v).split(",").map(roleName).join(", ") })
          : t("sandbox.block.fixBack")
        : v
          ? t("sandbox.block.upTo", { phase: String(v) })
          : t("sandbox.block.neverBlocked");
    return (
      <li className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]">
        <span className="font-semibold">
          {t(fix ? "sandbox.block.fix" : "sandbox.block.blocco", { name: c.sub_name || c.sub })}
        </span>
        <span className="break-words text-muted">
          {t("settings.prova.inMain")}: {until(c.before)}
        </span>
        <span className="break-words">
          {t("settings.prova.inSandbox")}: {until(c.after)}
        </span>
      </li>
    );
  }
  if (c.attr === "lock_mode") {
    const mode = (v: unknown) =>
      t(`sandbox.block.modo.${v === "configured" || v === "proposed" || v === "dismissed" ? v : "default"}`);
    return (
      <li className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]">
        <span className="font-semibold">{lab(c.attr)}</span>
        <span className="break-words text-muted">
          {t("settings.prova.inMain")}: {mode(c.before)}
        </span>
        <span className="break-words">
          {t("settings.prova.inSandbox")}: {mode(c.after)}
        </span>
      </li>
    );
  }
  if (c.sub) {
    const sub =
      c.attr === "options"
        ? t("settings.prova.sub.option", { name: c.sub })
        : t("settings.prova.sub.field", { name: c.sub });
    label = c.detail && c.detail !== "+" && c.detail !== "-" ? `${sub} · ${lab(c.detail)}` : sub;
  }
  if (c.detail === "+" || c.detail === "-") {
    return (
      <li className="border-b border-hair pb-2 text-[13px]">
        <span className="font-semibold">{label}</span> —{" "}
        {c.detail === "+" ? t("settings.prova.sub.added") : t("settings.prova.sub.removed")}
      </li>
    );
  }
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair pb-2 text-[13px]">
      <span className="font-semibold">{label}</span>
      <span className="break-words text-muted">
        {t("settings.prova.inMain")}: {short(c.before)}
      </span>
      <span className="break-words">
        {t("settings.prova.inSandbox")}: {short(c.after)}
      </span>
    </li>
  );
}

/** Differenze di un processo, in parole: fasi, passaggi, gate e regole (come «Cosa è applicato»). */
function diffDefinitions(
  before: Definition | undefined,
  after: Definition | undefined,
  t: ReturnType<typeof useT>,
): Change[] {
  const b = before ?? ({ phases: [], transitions: [] } as unknown as Definition);
  const a = after ?? ({ phases: [], transitions: [] } as unknown as Definition);
  const phase = (x: Definition["phases"][number]) =>
    `${x.category}${x.description ? ` · ${x.description}` : ""}${x.off_path ? ` · ${t("settings.avvio.offPath")}` : ""}`;
  const step = (x: Definition["transitions"][number]) =>
    [
      x.label,
      (x.roles ?? []).join(", "),
      (x.gates ?? []).length ? `${t("settings.avvio.gate")}: ${(x.gates ?? []).join(", ")}` : "",
      x.when ?? "",
    ]
      .filter(Boolean)
      .join(" · ") || "—";
  return [
    ...diffList(
      t("settings.avvio.fase"),
      b.phases ?? [],
      a.phases ?? [],
      (x) => x.name,
      (x) => x.name,
      phase,
    ),
    ...diffList(
      t("settings.avvio.passaggio"),
      b.transitions ?? [],
      a.transitions ?? [],
      (x) => `${(x.from ?? []).join("+")}>${x.to}`,
      (x) => `${(x.from ?? []).join(", ")} → ${x.to}`,
      step,
    ),
    ...diffList(
      t("settings.avvio.gate"),
      b.gates ?? [],
      a.gates ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => x.condition || x.check || x.message || "—",
    ),
    ...diffList(
      t("settings.avvio.regola"),
      b.rules ?? [],
      a.rules ?? [],
      (x) => x.key,
      (x) => x.name || x.key,
      (x) => `${x.on}${x.when ? ` · ${x.when}` : ""} · ${(x.actions ?? []).map((k) => k.kind).join(", ")}`,
    ),
  ];
}

// ---------------------------------------------------------------------
// Storico

function History() {
  const t = useT();
  const h = useQuery({ queryKey: ["sandbox", "history"], queryFn: sandboxApi.history });
  const rows = h.data?.items ?? [];
  return (
    <section className="flex flex-col" aria-label={t("settings.prova.storico.title")}>
      <SectionTitle>{t("settings.prova.storico.title")}</SectionTitle>
      {h.isPending && <Loading />}
      {h.data && rows.length === 0 && <p className="m-0 text-muted">{t("settings.prova.storico.vuoto")}</p>}
      {rows.map((r) => (
        <div key={r.id} className="flex flex-col gap-0.5 border-b border-hair py-2" data-testid="prova-storico-riga">
          <span className="text-[13px] font-semibold">
            {t("settings.prova.storico.riga", {
              date: date(r.promoted_at),
              who: r.promoted_by || "—",
              count: r.items.length,
            })}
          </span>
          <span className="break-words text-[12.5px] text-muted">
            {r.items.map((i) => `${t(`settings.prova.kind.${i.kind}` as Key)}: ${i.name}`).join(" · ")}
          </span>
        </div>
      ))}
    </section>
  );
}

export type { TestKind };
