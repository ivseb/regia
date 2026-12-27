import { Select } from "../../components/select";
import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview, type ImportMapping, type ImportRun, type ImportTarget } from "../../api";
import { fmtDuration } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { money } from "../../components/finance-ui";
import { Field, Status, Table, Td, Th, useInvalidate } from "./finance-parts";

// Importazione da file in due tempi (prova, poi conferma): costi e, con le ore accese, ore.

// Import CSV in due tempi
const DATE_FORMATS = ["AAAA-MM-GG", "GG/MM/AAAA", "GG.MM.AAAA", "GG-MM-AAAA", "MM/GG/AAAA"];

/** Import CSV: si sceglie che cosa si importa (costi od ore), poi lo stesso flusso. */
export function ImportTab({ ov }: { ov: FinOverview }) {
  const t = useT();
  const [target, setTarget] = useState<ImportTarget>("cost_entries");
  const hoursOn = moduleOn(useMe().data, "timesheet");
  return (
    <>
      {hoursOn && (
        <nav
          aria-label={t("import.ore.target.label")}
          className="flex flex-wrap items-center gap-2"
          data-testid="import-target"
        >
          <span className="label">{t("import.ore.target.label")}</span>
          {(["cost_entries", "work_logs"] as const).map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={target === k}
              className={`btn ${target === k ? "border-accent bg-sel font-semibold" : ""}`}
              onClick={() => setTarget(k)}
            >
              {t(k === "cost_entries" ? "import.ore.target.costs" : "import.ore.target.hours")}
            </button>
          ))}
        </nav>
      )}
      {target === "work_logs" && <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("import.ore.help")}</p>}
      <ImportFlow key={target} ov={ov} target={target} />
    </>
  );
}

function ImportFlow({ ov, target }: { ov: FinOverview; target: ImportTarget }) {
  const t = useT();
  const hours = target === "work_logs";
  const cur = ov.settings.base_currency;
  const profiles = useQuery({ queryKey: ["finance", "profiles", target], queryFn: () => financeApi.profiles(target) });
  const runs = useQuery({ queryKey: ["finance", "imports", target], queryFn: () => financeApi.imports(target) });
  // Etichetta di un campo della mappatura: per le ore dal catalogo, per i costi dal server.
  const fieldLabel = (k: string) =>
    hours ? t(`import.ore.field.${k}` as "import.ore.field.element") : (ov.import_fields[k] ?? k);
  const [profileID, setProfileID] = useState("");
  const [file, setFile] = useState<{ name: string; text: string } | null>(null);
  const [run, setRun] = useState<ImportRun | null>(null);
  const [skip, setSkip] = useState(false);
  const [editing, setEditing] = useState(false);
  const invalidate = useInvalidate();
  useEffect(() => {
    if (!profileID && profiles.data?.items[0]) setProfileID(profiles.data.items[0].id);
  }, [profiles.data, profileID]);
  const header = useMemo(() => {
    if (!file) return [] as string[];
    const first = file.text.replace(/^﻿/, "").split(/\r?\n/)[0] ?? "";
    const delim =
      (first.match(/;/g)?.length ?? 0) > (first.match(/,/g)?.length ?? 0) ? ";" : first.includes("\t") ? "\t" : ",";
    return first
      .split(delim)
      .map((h) => h.trim().replace(/^"|"$/g, ""))
      .filter(Boolean);
  }, [file]);
  const preview = useMutation({
    mutationFn: () => financeApi.previewImport({ profile_id: profileID, file_name: file!.name, csv: file!.text }),
    onSuccess: (r) => {
      setRun(r);
      setSkip(false);
      invalidate();
    },
  });
  const confirm = useSingleSubmission({
    mutationFn: () => financeApi.confirmImport(run!.id, file!.text, skip),
    onSuccess: (r) => {
      setRun(r);
      invalidate();
    },
  });
  const rollback = useMutation({
    mutationFn: financeApi.rollbackImport,
    onSuccess: (r) => {
      if (run?.id === r.id) setRun(r);
      invalidate();
    },
  });
  const profile = profiles.data?.items.find((p) => p.id === profileID);

  return (
    <>
      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.1Test")}</SectionTitle>
        <div className="flex flex-wrap items-end gap-3">
          <Field label={t("budget.fin.mappingProfile")}>
            <Select className="field w-auto min-w-52" value={profileID} onChange={(e) => setProfileID(e.target.value)}>
              {profiles.data?.items.length === 0 && <option value="">{t("budget.fin.noProfile")}</option>}
              {profiles.data?.items.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </Select>
          </Field>
          {ov.can_write && (
            <button className="text-[12.5px] text-accent underline" onClick={() => setEditing((v) => !v)}>
              {editing
                ? t("budget.fin.closeProfile")
                : profile
                  ? t("budget.fin.editOrNewProfile")
                  : t("budget.fin.newProfile")}
            </button>
          )}
          <Field label={t("budget.fin.fileCsv")}>
            <input
              className="field w-auto"
              type="file"
              accept=".csv,text/csv,text/plain"
              onChange={async (e) => {
                const f = e.target.files?.[0];
                setRun(null);
                setFile(f ? { name: f.name, text: await f.text() } : null);
              }}
            />
          </Field>
          <button
            className="btn btn-primary"
            disabled={!file || !profileID || preview.isPending || !ov.can_write}
            onClick={() => preview.mutate()}
          >
            {t("budget.fin.tryNoSave")}
          </button>
        </div>
        {editing && (
          <ProfileEditor
            target={target}
            fields={profiles.data?.fields ?? ov.import_fields}
            fieldLabel={fieldLabel}
            header={header}
            profile={profile}
            onSaved={(id) => {
              setProfileID(id);
              setEditing(false);
            }}
          />
        )}
        <ErrorNote error={preview.error} />
      </section>

      {run && (
        <section className="flex flex-col gap-3" aria-live="polite">
          <SectionTitle aside={<Status s={run.status} />}>
            {t("budget.fin.outcomeOf", { name: run.file_name })}
          </SectionTitle>
          <dl className="ux-money m-0">
            {(
              [
                ["rows", t("budget.fin.rowsCap"), run.rows_total],
                ["ok", run.status === "preview" ? t("budget.fin.toImport") : t("budget.fin.imported"), run.rows_ok],
                ["dup", t("budget.fin.alreadyPresent"), run.rows_duplicate],
                ["err", t("budget.fin.withErrors"), run.rows_error],
              ] as const
            ).map(([id, label, v]) => (
              <div key={id} className="flex flex-col">
                <dt className="label text-muted">{label}</dt>
                <dd
                  className={`m-0 font-mono text-[17px] font-semibold tabular ${id === "err" && Number(v) > 0 ? "text-danger" : ""}`}
                >
                  {v}
                </dd>
              </div>
            ))}
          </dl>
          {run.errors.length > 0 && (
            <Table
              head={
                <>
                  <Th>{t("budget.fin.riga")}</Th>
                  <Th>{t("budget.fin.campo")}</Th>
                  <Th>{t("budget.fin.errore")}</Th>
                </>
              }
            >
              {run.errors.slice(0, 50).map((e, i) => (
                <tr key={i} className="border-b border-hair">
                  <Td mono>{e.row}</Td>
                  <Td>{e.field ? fieldLabel(e.field) : "—"}</Td>
                  <Td className="text-danger">{e.message}</Td>
                </tr>
              ))}
            </Table>
          )}
          {run.preview.length > 0 && (
            <>
              <h3 className="label m-0 text-muted">{t("budget.fin.previewFirst", { count: run.preview.length })}</h3>
              {hours ? (
                <Table
                  head={
                    <>
                      <Th>{t("budget.fin.riga")}</Th>
                      <Th>{t("budget.fin.data")}</Th>
                      <Th>{t("import.ore.col.activity")}</Th>
                      <Th>{t("import.ore.col.person")}</Th>
                      <Th right>{t("import.ore.col.hours")}</Th>
                      <Th hide="hidden md:table-cell">{t("import.ore.col.type")}</Th>
                      <Th hide="hidden lg:table-cell">{t("budget.fin.descrizione")}</Th>
                    </>
                  }
                >
                  {run.preview.map((p) => (
                    <tr key={p.row} className={`border-b border-hair ${p.duplicate ? "text-muted" : ""}`}>
                      <Td mono>{p.row}</Td>
                      <Td mono>{date(p.entry_date)}</Td>
                      <Td mono>
                        {p.element_key}
                        {p.duplicate && (
                          <span className="ml-1.5 font-sans text-[11px]">{t("import.ore.alreadyImported")}</span>
                        )}
                      </Td>
                      <Td>{p.person}</Td>
                      <Td right mono>
                        {fmtDuration(p.minutes ?? 0)}
                      </Td>
                      <Td hide="hidden md:table-cell">{p.activity_type}</Td>
                      <Td hide="hidden lg:table-cell">
                        <span className="block max-w-72 break-words">{p.description || "—"}</span>
                      </Td>
                    </tr>
                  ))}
                </Table>
              ) : (
                <Table
                  head={
                    <>
                      <Th>{t("budget.fin.riga")}</Th>
                      <Th>{t("budget.fin.data")}</Th>
                      <Th>{t("budget.fin.richiesta")}</Th>
                      <Th hide="hidden md:table-cell">{t("budget.fin.categoria")}</Th>
                      <Th hide="hidden lg:table-cell">{t("budget.fin.descrizione")}</Th>
                      <Th right>{t("budget.fin.importo")}</Th>
                      <Th right hide="hidden sm:table-cell">
                        In {cur}
                      </Th>
                    </>
                  }
                >
                  {run.preview.map((p) => (
                    <tr key={p.row} className={`border-b border-hair ${p.duplicate ? "text-muted" : ""}`}>
                      <Td mono>{p.row}</Td>
                      <Td mono>{date(p.entry_date)}</Td>
                      <Td mono>
                        {p.element_key}
                        {p.duplicate && (
                          <span className="ml-1.5 font-sans text-[11px]">{t("budget.fin.alreadyImported")}</span>
                        )}
                      </Td>
                      <Td hide="hidden md:table-cell">{p.category}</Td>
                      <Td hide="hidden lg:table-cell">
                        <span className="block max-w-72 break-words">{p.description || "—"}</span>
                      </Td>
                      <Td right mono>
                        {money(p.amount_cents, p.currency, true)}
                      </Td>
                      <Td right mono hide="hidden sm:table-cell">
                        {money(p.amount_base_cents, cur, true)}
                      </Td>
                    </tr>
                  ))}
                </Table>
              )}
            </>
          )}
          {run.status === "preview" && ov.can_write && (
            <div className="flex flex-wrap items-center gap-3">
              {run.rows_error > 0 && (
                <label className="flex items-center gap-2">
                  <input type="checkbox" checked={skip} onChange={(e) => setSkip(e.target.checked)} />
                  {t("budget.fin.skipErrors", { count: run.rows_error })}
                </label>
              )}
              <button
                className="btn btn-primary"
                disabled={confirm.isPending || !file || (run.rows_error > 0 && !skip) || run.rows_ok === 0}
                onClick={() => confirm.mutate()}
              >
                {t("budget.fin.confirmImport", { count: run.rows_ok })}
              </button>
            </div>
          )}
          <ErrorNote error={confirm.error} />
        </section>
      )}

      <section className="flex flex-col gap-3">
        <SectionTitle>{t("budget.fin.recentImports")}</SectionTitle>
        <ErrorNote error={runs.error ?? rollback.error} />
        <Table
          head={
            <>
              <Th>{t("budget.fin.data")}</Th>
              <Th>{t("budget.fin.file")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.profilo")}</Th>
              <Th>{t("budget.fin.stato")}</Th>
              <Th right>{t("budget.fin.imported")}</Th>
              <Th right hide="hidden sm:table-cell">
                {t("budget.fin.alreadyPresent")}
              </Th>
              <Th />
            </>
          }
          empty={runs.data && runs.data.items.length === 0 ? t("budget.fin.noImports") : undefined}
        >
          {runs.data?.items.map((r) => (
            <tr key={r.id} className="border-b border-hair">
              <Td mono className="whitespace-nowrap">
                {date(r.created_at)}
              </Td>
              <Td>
                <span className="block max-w-56 [overflow-wrap:anywhere]">{r.file_name}</span>
              </Td>
              <Td hide="hidden md:table-cell">{r.profile ?? "—"}</Td>
              <Td>
                <Status s={r.status} />
              </Td>
              <Td right mono>
                {r.status === "preview" ? "—" : r.rows_ok}
              </Td>
              <Td right mono hide="hidden sm:table-cell">
                {r.rows_duplicate}
              </Td>
              <Td right>
                {r.status === "done" && ov.can_write && (
                  <button
                    className="text-[12px] text-muted underline hover:text-danger"
                    onClick={() => rollback.mutate(r.id)}
                  >
                    {t("budget.fin.annulla")}
                  </button>
                )}
              </Td>
            </tr>
          ))}
        </Table>
      </section>
    </>
  );
}

function ProfileEditor({
  target,
  fields,
  fieldLabel,
  header,
  profile,
  onSaved,
}: {
  target: ImportTarget;
  fields: Record<string, string>;
  fieldLabel: (k: string) => string;
  header: string[];
  profile?: { id: string; name: string; mapping: ImportMapping };
  onSaved: (id: string) => void;
}) {
  const t = useT();
  const [asNew, setAsNew] = useState(!profile);
  const [name, setName] = useState(profile?.name ?? "");
  const [m, setM] = useState<ImportMapping>(
    profile?.mapping ?? { columns: {}, date_format: "GG/MM/AAAA", decimal: ",", delimiter: ";", defaults: {} },
  );
  // Colonne: quelle del profilo più quelle lette dal file scelto.
  const cols = Array.from(new Set([...Object.keys(m.columns), ...header]));
  const invalidate = useInvalidate();
  const save = useSingleSubmission({
    mutationFn: () => financeApi.saveProfile(asNew ? null : profile!.id, name, m, target),
    onSuccess: (p) => {
      invalidate();
      onSaved(p.id);
    },
  });
  const setCol = (c: string, f: string) => {
    const next = { ...m.columns };
    if (f) next[c] = f;
    else delete next[c];
    setM({ ...m, columns: next });
  };
  const setDef = (f: string, v: string) => setM({ ...m, defaults: { ...(m.defaults ?? {}), [f]: v } });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-4">
        <Field label={t("budget.fin.profileName")}>
          <input className="field" required value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label={t("budget.fin.separator")}>
          <Select
            className="field"
            value={m.delimiter ?? ""}
            onChange={(e) => setM({ ...m, delimiter: e.target.value })}
          >
            <option value="">{t("budget.fin.automatico")}</option>
            <option value=";">{t("budget.fin.semicolon")}</option>
            <option value=",">{t("budget.fin.comma")}</option>
            <option value={"\t"}>{t("budget.fin.tabulation")}</option>
          </Select>
        </Field>
        <Field label={t("budget.fin.dateFormat")}>
          <Select
            className="field"
            value={m.date_format ?? ""}
            onChange={(e) => setM({ ...m, date_format: e.target.value })}
          >
            {DATE_FORMATS.map((d) => (
              <option key={d} value={d}>
                {d}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budget.fin.decimalSeparator")}>
          <Select className="field" value={m.decimal ?? ","} onChange={(e) => setM({ ...m, decimal: e.target.value })}>
            <option value=",">{t("budget.fin.commaDecimal")}</option>
            <option value=".">{t("budget.fin.dotDecimal")}</option>
          </Select>
        </Field>
      </div>
      <h4 className="label m-0 text-muted">{t("budget.fin.fileColumnsFields")}</h4>
      {cols.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("budget.fin.chooseAFileThe")}</p>}
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {cols.map((c) => (
          <label key={c} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] items-center gap-2">
            <span className="min-w-0 font-mono text-[12.5px] [overflow-wrap:anywhere]" title={c}>
              {c}
            </span>
            <Select className="field" value={m.columns[c] ?? ""} onChange={(e) => setCol(c, e.target.value)}>
              <option value="">{t("budget.fin.doNotImport")}</option>
              {Object.keys(fields).map((k) => (
                <option key={k} value={k}>
                  {fieldLabel(k)}
                </option>
              ))}
            </Select>
          </label>
        ))}
      </div>
      {target === "work_logs" ? (
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={t("import.ore.defaultElement")}>
            <input
              className="field font-mono"
              placeholder="PRJ-12"
              value={m.defaults?.element ?? ""}
              onChange={(e) => setDef("element", e.target.value.toUpperCase())}
            />
          </Field>
          <Field label={t("import.ore.defaultMember")}>
            <input
              className="field"
              type="email"
              value={m.defaults?.member ?? ""}
              onChange={(e) => setDef("member", e.target.value)}
            />
          </Field>
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={t("budget.fin.elementIfColumn")}>
            <input
              className="field font-mono"
              placeholder="DEM-12"
              value={m.defaults?.element ?? ""}
              onChange={(e) => setDef("element", e.target.value.toUpperCase())}
            />
          </Field>
          <Field label={t("budget.fin.categoryIfNoCode")}>
            <input
              className="field font-mono"
              placeholder="CONS"
              value={m.defaults?.category ?? ""}
              onChange={(e) => setDef("category", e.target.value)}
            />
          </Field>
          <Field label={t("budget.fin.typeIfMissing")}>
            <Select className="field" value={m.defaults?.kind ?? ""} onChange={(e) => setDef("kind", e.target.value)}>
              <option value="">{t("budget.fin.consuntivo")}</option>
              <option value="committed">{t("budget.fin.impegnato")}</option>
            </Select>
          </Field>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-3">
        {profile && (
          <label className="flex items-center gap-2 text-[12.5px]">
            <input type="checkbox" checked={asNew} onChange={(e) => setAsNew(e.target.checked)} />{" "}
            {t("budget.fin.saveAsNewProfile")}
          </label>
        )}
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("budget.fin.saveProfile")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
