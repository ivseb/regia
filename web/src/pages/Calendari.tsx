// Configurazione → Calendari (docs/calendario-aziendale.md): giorni lavorativi della settimana,
// giorni speciali (santo patrono, chiusure, festività, giorni lavorati), calendari per sede, team
// o persona, e l'anteprima del mese. Modifica → anteprima → salva con il componente comune
// «Bozza»; ogni salvataggio finisce nel registro di audit con la versione prima e dopo.
import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../select";
import { PageHeader } from "../shell";
import { UltimeModifiche } from "../casa/UltimeModifiche";
import { ErrorNote, Loading, SectionTitle } from "../ui";
import { useT } from "../i18n/react";
import { tr } from "../i18n/core";
import { loc } from "../i18n/format";
import { BozzaBar, useBozza } from "../casa/Bozza";
import { diffFields, diffList, type Change } from "../casa/differenze";
import {
  DAY_KINDS,
  calendariApi,
  type CalendarDef,
  type CalendarInput,
  type CalLink,
  type DayKind,
  type LinkKind,
  type MonthDay,
  type SpecialDay,
} from "../calendariApi";

/** Nomi dei giorni della settimana abbreviati, dal lunedì (1) alla domenica (7). */
const weekdayNames = (style: "short" | "long" = "short") =>
  Array.from({ length: 7 }, (_, i) =>
    new Intl.DateTimeFormat(loc(), { weekday: style, timeZone: "UTC" }).format(new Date(Date.UTC(2024, 0, i + 1))),
  );

const kindName = (k: string) => tr(`calendari.kind.${k}` as "calendari.kind.patron");

function blank(): CalendarInput {
  return { name: "", country: "IT", national: true, week: [1, 2, 3, 4, 5], days: [], links: [] };
}

/** Dal calendario del server alla bozza: senza id dei giorni, con il giorno finale sempre pieno. */
function toDraft(c: CalendarDef): CalendarInput {
  return {
    name: c.name,
    country: c.country,
    national: c.national,
    week: [...c.week].sort((a, b) => a - b),
    days: c.days.map((d) => ({ kind: d.kind, name: d.name, from: d.from, to: d.to || d.from, yearly: d.yearly })),
    links: c.links.map((l) => ({ kind: l.kind, id: l.id, name: l.name })),
  };
}

/** Cosa non va nella bozza, in parole (vuoto = si può salvare). */
function problems(d: CalendarInput): string[] {
  const out: string[] = [];
  if (!d.name.trim()) out.push(tr("calendari.problem.name"));
  if (d.week.length === 0) out.push(tr("calendari.problem.week"));
  if (d.days.some((x) => !x.name.trim())) out.push(tr("calendari.problem.dayName"));
  if (d.days.some((x) => !x.from)) out.push(tr("calendari.problem.dayDate"));
  if (d.days.some((x) => x.from && x.to && x.to < x.from)) out.push(tr("calendari.problem.dayOrder"));
  return out;
}

const dayText = (d: SpecialDay) =>
  `${kindName(d.kind)}, ${d.from}${d.to && d.to !== d.from ? ` → ${d.to}` : ""}${d.yearly ? `, ${tr("calendari.change.yearly")}` : ""}`;

/** «Cosa cambia»: le differenze tra il calendario salvato e la bozza. */
function changes(before: CalendarInput, after: CalendarInput): Change[] {
  const names = weekdayNames();
  const dayList = (w: unknown) => (w as number[]).map((n) => names[n - 1]).join(", ");
  const countLinks = (l: unknown) =>
    (l as CalLink[]).length
      ? tr("calendari.appliesN", { count: (l as CalLink[]).length })
      : tr("calendari.change.nobody");
  return [
    ...diffFields([
      { label: tr("calendari.change.name"), before: before.name, after: after.name },
      {
        label: tr("calendari.change.country"),
        before: before.country,
        after: after.country,
        format: (v) => (v ? String(v) : tr("calendari.country.none")),
      },
      { label: tr("calendari.change.national"), before: before.national, after: after.national },
      { label: tr("calendari.change.week"), before: before.week, after: after.week, format: dayList },
    ]),
    ...diffList(
      tr("calendari.change.days"),
      before.days,
      after.days,
      (d) => `${d.kind}|${d.from}|${d.name}`,
      (d) => d.name,
      dayText,
    ),
    ...diffFields([
      {
        label: tr("calendari.change.links"),
        before: before.links.map((l) => l.kind + l.id).sort(),
        after: after.links.map((l) => l.kind + l.id).sort(),
        format: () => "",
      },
    ]).map((c) => ({ ...c, before: countLinks(before.links), after: countLinks(after.links) })),
  ];
}

export function CalendariPage() {
  return <CalendariPageForm />;
}

export function CalendariPageForm({ embedded = false }: { embedded?: boolean }) {
  const t = useT();
  const list = useQuery({ queryKey: ["calendars"], queryFn: calendariApi.list });
  const [sel, setSel] = useState<string>("");
  const items = list.data?.items ?? [];
  const current =
    sel === "new"
      ? null
      : (items.find((c) => c.id === sel) ??
        (sel === "default" ? items.find((c) => c.is_default) : undefined) ??
        items[0]);
  const canEdit = list.data?.can_edit ?? false;
  return (
    <>
      {!embedded && <PageHeader path={t("calendari.path")} title={t("calendari.title")} aiuto={t("calendari.intro")} />}
      <div className="flex min-w-0 flex-col gap-6 px-4 pb-12 md:px-7" data-testid="calendari-pagina">
        {list.data && !canEdit && (
          <p
            className="m-0 max-w-3xl border border-hair border-l-2 border-l-accent bg-sel/40 p-3 text-[13px]"
            data-testid="calendari-sola-lettura"
          >
            {t("calendari.readOnly")}
          </p>
        )}
        <ErrorNote error={list.error} />
        <UltimeModifiche area="calendars" enabled={canEdit} />
        {list.isPending && <Loading className="m-0 text-muted" />}
        {list.data && (
          <div className="grid min-w-0 grid-cols-1 gap-6 lg:grid-cols-[minmax(0,17rem)_minmax(0,1fr)]">
            <nav
              className="flex min-w-0 flex-col gap-2"
              aria-label={t("calendari.list")}
              data-testid="calendari-elenco"
            >
              {items.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  className={`flex min-w-0 flex-col gap-0.5 border px-3 py-2 text-left ${current?.id === c.id ? "border-accent bg-sel" : "border-hair"}`}
                  aria-current={current?.id === c.id ? "true" : undefined}
                  onClick={() => setSel(c.id)}
                  data-testid="calendario-voce"
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <span className="min-w-0 truncate font-semibold">{c.name}</span>
                    {c.is_default && (
                      <span className="shrink-0 border border-hair px-1.5 text-[11px] text-muted">
                        {t("calendari.default")}
                      </span>
                    )}
                  </span>
                  <span className="text-[12px] text-muted">
                    {c.is_default
                      ? t("calendari.appliesAll")
                      : c.links.length
                        ? t("calendari.appliesN", { count: c.links.length })
                        : t("calendari.appliesNone")}
                  </span>
                </button>
              ))}
              {canEdit && (
                <button
                  type="button"
                  className={`btn touch-44 ${sel === "new" ? "btn-primary" : ""}`}
                  onClick={() => setSel("new")}
                  data-testid="calendario-nuovo"
                >
                  {t("calendari.new")}
                </button>
              )}
            </nav>
            <div className="min-w-0">
              {sel === "new" ? (
                <Editor key="new" cal={null} canEdit={canEdit} onSaved={(id) => setSel(id)} />
              ) : (
                current && (
                  <Editor
                    key={current.id}
                    cal={current}
                    canEdit={canEdit}
                    onSaved={(id) => setSel(id)}
                    onGone={() => setSel("")}
                  />
                )
              )}
            </div>
          </div>
        )}
      </div>
    </>
  );
}

function Editor({
  cal,
  canEdit,
  onSaved,
  onGone,
}: {
  cal: CalendarDef | null;
  canEdit: boolean;
  onSaved: (id: string) => void;
  onGone?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const saved = useMemo(() => (cal ? toDraft(cal) : blank()), [cal]);
  const bozza = useBozza<CalendarInput>(saved, `calendario.${cal?.id ?? "new"}`);
  const { draft, setDraft } = bozza;
  const isDefault = cal?.is_default ?? false;
  const probs = problems(draft);
  const save = useMutation({
    mutationFn: () => (cal ? calendariApi.save(cal.id, draft) : calendariApi.create(draft)),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ["calendars"] });
      void qc.invalidateQueries({ queryKey: ["cal-preview"] });
      void qc.invalidateQueries({ queryKey: ["audit"] });
      if (!cal) bozza.discard();
      onSaved(c.id);
    },
  });
  const [confirmDelete, setConfirmDelete] = useState(false);
  const del = useMutation({
    mutationFn: () => calendariApi.remove(cal!.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["calendars"] });
      onGone?.();
    },
  });
  const patch = (p: Partial<CalendarInput>) => setDraft({ ...draft, ...p });
  const setDay = (i: number, p: Partial<SpecialDay>) =>
    patch({ days: draft.days.map((d, j) => (j === i ? { ...d, ...p } : d)) });
  // Il giorno aggiunto riceve il fuoco sul nome (quinta ondata): si scrive subito, senza cercarlo.
  const [added, setAdded] = useState<number | null>(null);
  const addDay = (kind: DayKind) => {
    setAdded(draft.days.length);
    patch({ days: [...draft.days, { kind, name: "", from: "", to: "", yearly: kind === "patron" }] });
  };
  const names = weekdayNames();
  const dirtyChanges = changes(saved, draft);
  const links = (kind: LinkKind) => draft.links.filter((l) => l.kind === kind).map((l) => l.id);
  const setLinks = (kind: LinkKind, ids: string[]) =>
    patch({
      links: [
        ...draft.links.filter((l) => l.kind !== kind),
        ...ids.map((id) => draft.links.find((l) => l.kind === kind && l.id === id) ?? { kind, id }),
      ],
    });
  const hints = (kind: LinkKind) =>
    Object.fromEntries(draft.links.filter((l) => l.kind === kind && l.name).map((l) => [l.id, l.name as string]));

  return (
    <div className="flex min-w-0 flex-col gap-7" data-testid="calendario-editor">
      <fieldset className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0" disabled={!canEdit}>
        <div className="grid min-w-0 grid-cols-1 gap-4 md:grid-cols-2">
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("calendari.name")}</span>
            <input
              className="field"
              maxLength={100}
              value={draft.name}
              placeholder={t("calendari.newName")}
              onChange={(e) => patch({ name: e.target.value })}
              data-testid="calendario-nome"
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("calendari.country")}</span>
            <Select
              aria-label={t("calendari.country")}
              value={draft.country}
              onChange={(e) => patch({ country: e.target.value })}
              data-testid="calendario-paese"
            >
              <option value="IT">{t("calendari.country.IT")}</option>
              <option value="">{t("calendari.country.none")}</option>
            </Select>
          </label>
        </div>
        {draft.country !== "" && (
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-1"
              checked={draft.national}
              onChange={(e) => patch({ national: e.target.checked })}
              data-testid="calendario-nazionali"
            />
            <span>
              {t("calendari.national")}
              <span className="block text-[12.5px] text-muted">{t("calendari.nationalHelp")}</span>
            </span>
          </label>
        )}

        <div className="flex min-w-0 flex-col gap-2" role="group" aria-label={t("calendari.week")}>
          <SectionTitle>{t("calendari.week")}</SectionTitle>
          <p className="m-0 text-[12.5px] text-muted">{t("calendari.weekHelp")}</p>
          <div className="flex flex-wrap gap-2">
            {names.map((n, i) => {
              const day = i + 1;
              const on = draft.week.includes(day);
              return (
                <button
                  key={day}
                  type="button"
                  aria-pressed={on}
                  className={`btn touch-44 min-w-[3.25rem] ${on ? "btn-primary" : ""}`}
                  onClick={() =>
                    patch({
                      week: on ? draft.week.filter((x) => x !== day) : [...draft.week, day].sort((a, b) => a - b),
                    })
                  }
                  data-testid={`calendario-giorno-${day}`}
                >
                  {n}
                </button>
              );
            })}
          </div>
        </div>

        <div className="flex min-w-0 flex-col gap-3" role="group" aria-label={t("calendari.days")}>
          <SectionTitle>{t("calendari.days")}</SectionTitle>
          <p className="m-0 text-[12.5px] text-muted">{t("calendari.daysHelp")}</p>
          {draft.days.length === 0 && <p className="m-0 text-muted">{t("calendari.daysEmpty")}</p>}
          <ul className="m-0 flex list-none flex-col gap-3 p-0" data-testid="calendario-giorni">
            {draft.days.map((d, i) => (
              <li
                key={i}
                className="grid min-w-0 grid-cols-1 gap-2 border border-hair p-3 sm:grid-cols-2 lg:grid-cols-[10rem_minmax(0,1fr)_9.5rem_9.5rem]"
                data-testid="calendario-giorno-speciale"
              >
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.day.kind")}</span>
                  <Select
                    aria-label={t("calendari.day.kind")}
                    value={d.kind}
                    onChange={(e) => setDay(i, { kind: e.target.value as DayKind })}
                  >
                    {DAY_KINDS.map((k) => (
                      <option key={k} value={k}>
                        {kindName(k)}
                      </option>
                    ))}
                  </Select>
                </label>
                <label className="flex min-w-0 flex-col gap-1 sm:col-span-1">
                  <span className="label">{t("calendari.day.name")}</span>
                  <input
                    className="field"
                    maxLength={100}
                    autoFocus={added === i}
                    value={d.name}
                    placeholder={t("calendari.day.namePlaceholder")}
                    aria-label={t("calendari.day.nameFor", { n: i + 1 })}
                    onChange={(e) => setDay(i, { name: e.target.value })}
                  />
                </label>
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.day.from")}</span>
                  <input
                    type="date"
                    className="field"
                    value={d.from}
                    onChange={(e) =>
                      setDay(i, { from: e.target.value, to: d.to && d.to >= e.target.value ? d.to : "" })
                    }
                  />
                </label>
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.day.to")}</span>
                  <input
                    type="date"
                    className="field"
                    min={d.from || undefined}
                    value={d.to === d.from ? "" : d.to}
                    onChange={(e) => setDay(i, { to: e.target.value })}
                  />
                </label>
                <div className="flex flex-wrap items-center gap-4 sm:col-span-2 lg:col-span-4">
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={d.yearly}
                      onChange={(e) => setDay(i, { yearly: e.target.checked })}
                    />
                    <span>{t("calendari.day.yearly")}</span>
                  </label>
                  <button
                    type="button"
                    className="btn touch-44 ml-auto"
                    onClick={() => patch({ days: draft.days.filter((_, j) => j !== i) })}
                  >
                    {t("calendari.day.remove")}
                  </button>
                </div>
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            {DAY_KINDS.map((k) => (
              <button
                key={k}
                type="button"
                className="btn touch-44"
                onClick={() => addDay(k)}
                data-testid={`calendario-aggiungi-${k}`}
              >
                {t(`calendari.add.${k}` as "calendari.add.patron")}
              </button>
            ))}
          </div>
        </div>

        <div className="flex min-w-0 flex-col gap-3" role="group" aria-label={t("calendari.applies")}>
          <SectionTitle>{t("calendari.applies")}</SectionTitle>
          {isDefault ? (
            <p className="m-0 text-muted">{t("calendari.appliesDefault")}</p>
          ) : (
            <>
              <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("calendari.appliesHelp")}</p>
              <div className="grid min-w-0 grid-cols-1 gap-4 md:grid-cols-3">
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.units")}</span>
                  <EntitySelect
                    kind="unit"
                    aria-label={t("calendari.units")}
                    multiple
                    value={links("org_unit")}
                    hints={hints("org_unit")}
                    onChange={(v) => setLinks("org_unit", v)}
                    data-testid="calendario-sedi"
                  />
                  <span className="text-[12px] text-muted">{t("calendari.unitsHelp")}</span>
                </label>
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.teams")}</span>
                  <EntitySelect
                    kind="team"
                    aria-label={t("calendari.teams")}
                    multiple
                    value={links("team")}
                    hints={hints("team")}
                    onChange={(v) => setLinks("team", v)}
                    data-testid="calendario-team"
                  />
                </label>
                <label className="flex min-w-0 flex-col gap-1">
                  <span className="label">{t("calendari.people")}</span>
                  <EntitySelect
                    kind="member"
                    aria-label={t("calendari.people")}
                    multiple
                    value={links("member")}
                    hints={hints("member")}
                    onChange={(v) => setLinks("member", v)}
                    data-testid="calendario-persone"
                  />
                </label>
              </div>
            </>
          )}
        </div>
      </fieldset>

      <Preview draft={draft} valid={probs.length === 0} />

      {canEdit && (
        <div className="flex min-w-0 flex-col gap-3">
          {probs.length > 0 && (
            <ul className="m-0 list-disc pl-5 text-[13px] text-danger" role="alert" data-testid="calendario-problemi">
              {probs.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          )}
          <BozzaBar
            changes={dirtyChanges}
            blocked={probs.length > 0}
            pending={save.isPending}
            error={save.error}
            published={save.isSuccess && !bozza.dirty}
            publishLabel={cal ? t("calendari.publish") : t("calendari.create")}
            impact={isDefault ? t("calendari.impactDefault") : t("calendari.impact")}
            onPublish={() => save.mutate()}
            onDiscard={() => {
              bozza.discard();
              save.reset();
            }}
          />
          {cal && !isDefault && (
            <div className="flex flex-wrap items-center gap-3">
              {!confirmDelete ? (
                <button
                  type="button"
                  className="btn touch-44"
                  onClick={() => setConfirmDelete(true)}
                  data-testid="calendario-elimina"
                >
                  {t("calendari.remove")}
                </button>
              ) : (
                <div
                  className="flex flex-wrap items-center gap-2"
                  role="alertdialog"
                  aria-label={t("calendari.remove")}
                >
                  <span className="text-[13px]">{t("calendari.removeConfirm", { name: cal.name })}</span>
                  <button
                    type="button"
                    className="btn touch-44"
                    disabled={del.isPending}
                    onClick={() => del.mutate()}
                    data-testid="calendario-elimina-si"
                  >
                    {t("calendari.removeYes")}
                  </button>
                  <button type="button" className="btn touch-44" onClick={() => setConfirmDelete(false)}>
                    {t("calendari.removeNo")}
                  </button>
                </div>
              )}
              <ErrorNote error={del.error} />
            </div>
          )}
        </div>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------
// Anteprima del mese: i giorni non lavorativi segnati, anche senza il colore (numero barrato, elenco sotto).

const thisMonth = () => {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};

function shiftMonth(m: string, by: number): string {
  const [y, mo] = m.split("-").map(Number);
  const d = new Date(Date.UTC(y!, mo! - 1 + by, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

function useDebounced<T>(v: T, ms: number): T {
  const [d, setD] = useState(v);
  useEffect(() => {
    const id = setTimeout(() => setD(v), ms);
    return () => clearTimeout(id);
  }, [v, ms]);
  return d;
}

function reasonText(d: MonthDay): string {
  switch (d.kind) {
    case "national":
      return tr("calendari.preview.national");
    case "weekend":
      return tr("calendari.preview.weekend");
    case "":
      return tr("calendari.preview.workday");
    case "working":
      return d.name ? `${d.name} (${tr("calendari.preview.working").toLowerCase()})` : tr("calendari.preview.working");
    default:
      return `${d.name} (${kindName(d.kind).toLowerCase()})`;
  }
}

function Preview({ draft, valid }: { draft: CalendarInput; valid: boolean }) {
  const t = useT();
  const [month, setMonth] = useState(thisMonth);
  const body = useDebounced(JSON.stringify(draft), 300);
  const q = useQuery({
    queryKey: ["cal-preview", month, body],
    queryFn: () => calendariApi.preview(JSON.parse(body) as CalendarInput, month),
    enabled: valid,
    placeholderData: (prev) => prev,
  });
  const label = new Intl.DateTimeFormat(loc(), { month: "long", year: "numeric", timeZone: "UTC" }).format(
    new Date(`${month}-01T00:00:00Z`),
  );
  const names = weekdayNames();
  const days = q.data?.days ?? [];
  const lead = days.length ? days[0]!.weekday - 1 : 0;
  const notable = days.filter((d) => d.kind !== "" && d.kind !== "weekend");
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={t("calendari.preview")}
      data-testid="calendario-anteprima"
    >
      <SectionTitle>{t("calendari.preview")}</SectionTitle>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="btn touch-44"
          aria-label={t("calendari.preview.prev")}
          onClick={() => setMonth(shiftMonth(month, -1))}
        >
          ‹
        </button>
        <span
          className="min-w-[10rem] text-center font-semibold capitalize"
          aria-live="polite"
          data-testid="anteprima-mese"
        >
          {label}
        </span>
        <button
          type="button"
          className="btn touch-44"
          aria-label={t("calendari.preview.next")}
          onClick={() => setMonth(shiftMonth(month, 1))}
        >
          ›
        </button>
        {q.data && (
          <span className="text-[13px] text-muted" data-testid="anteprima-conto">
            {t("calendari.preview.count", { count: q.data.workdays })}
          </span>
        )}
      </div>
      <ErrorNote error={q.error} />
      <div className="grid max-w-xl grid-cols-7 gap-1" role="grid" aria-label={label}>
        {names.map((n, i) => (
          <div key={i} role="columnheader" className="truncate text-center text-[11px] text-muted">
            {n}
          </div>
        ))}
        {Array.from({ length: lead }, (_, i) => (
          <div key={`v${i}`} aria-hidden="true" />
        ))}
        {days.map((d) => {
          const special = d.kind !== "" && d.kind !== "weekend" && d.kind !== "national";
          return (
            <div
              key={d.date}
              role="gridcell"
              aria-label={`${Number(d.date.slice(8))}: ${reasonText(d)}`}
              title={reasonText(d)}
              data-workday={d.workday ? "1" : "0"}
              data-kind={d.kind || "workday"}
              className={`flex min-w-0 flex-col items-center border py-1 text-[13px] tabular ${d.workday ? "border-hair" : "border-transparent bg-sel text-muted"} ${special ? "border-accent font-bold" : ""}`}
            >
              <span className={d.workday ? "" : "line-through decoration-1"}>{Number(d.date.slice(8))}</span>
            </div>
          );
        })}
      </div>
      {notable.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12.5px]" data-testid="anteprima-speciali">
          {notable.map((d) => (
            <li key={d.date}>
              <span className="font-mono">{Number(d.date.slice(8))}</span> · {reasonText(d)}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
