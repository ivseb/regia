// Le motivazioni fra cui sceglie chi apre una richiesta: nomi, ordine, nuove e tolte. Sta fra i campi, con gli altri dati
// che l'organizzazione decide; il permesso è lo stesso.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { driversApi, driversKey, type Driver } from "../../api/driversApi";
import { driversOf, standardDriverName } from "../../components/drivers";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

type Row = { id: string; key?: string; name: string };

const rowsOf = (items: Driver[]): Row[] =>
  driversOf(items).active.map((d) => ({ id: d.key, key: d.key, name: d.name }));

export function RequestReasons() {
  const q = useQuery({ queryKey: driversKey, queryFn: driversApi.list });
  if (!q.data) return <ErrorNote error={q.error} />;
  // La chiave è il contenuto: una rilettura che non cambia niente non deve buttare ciò che si sta scrivendo.
  return <Reasons key={JSON.stringify(q.data.items)} items={q.data.items} />;
}

function Reasons({ items }: { items: Driver[] }) {
  const t = useT();
  const qc = useQueryClient();
  const start = rowsOf(items);
  const [rows, setRows] = useState(start);
  const names = driversOf(items);
  const gone = items.filter((d) => d.archived && !rows.some((r) => r.key === d.key));
  const save = useMutation({
    // Il nome di partenza non si scrive: resta quello del catalogo, nella lingua di chi legge.
    mutationFn: () =>
      driversApi.save(
        rows.map((r) => ({
          key: r.key,
          name: r.key && r.name.trim() === standardDriverName(r.key) ? "" : r.name.trim(),
        })),
      ),
    onSuccess: () => void qc.invalidateQueries({ queryKey: driversKey }),
  });
  const move = (i: number, by: number) =>
    setRows((all) => {
      const next = [...all];
      [next[i], next[i + by]] = [next[i + by], next[i]];
      return next;
    });
  const changed = JSON.stringify(rows) !== JSON.stringify(start);
  const small = "btn touch-44 px-2 py-0.5";
  return (
    <section
      className="flex max-w-3xl flex-col gap-3 py-6"
      aria-label={t("settings.requestReasons.title")}
      data-testid="motivazioni-richiesta"
    >
      <SectionTitle>{t("settings.requestReasons.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("settings.requestReasons.intro")}</p>
      <ol className="m-0 flex list-none flex-col gap-2 p-0">
        {rows.map((r, i) => (
          <li key={r.id} className="flex flex-wrap items-center gap-1.5">
            <input
              className="field min-w-0 flex-1 basis-48"
              aria-label={t("settings.requestReasons.name", { n: i + 1 })}
              maxLength={60}
              autoFocus={!r.key && !r.name}
              value={r.name}
              onChange={(e) => setRows((all) => all.map((x) => (x.id === r.id ? { ...x, name: e.target.value } : x)))}
            />
            <button
              type="button"
              className={small}
              aria-label={t("settings.common.moveUpNamed", { name: r.name })}
              disabled={i === 0}
              onClick={() => move(i, -1)}
            >
              ↑
            </button>
            <button
              type="button"
              className={small}
              aria-label={t("settings.common.moveDownNamed", { name: r.name })}
              disabled={i === rows.length - 1}
              onClick={() => move(i, 1)}
            >
              ↓
            </button>
            <button
              type="button"
              className={small}
              aria-label={t("settings.common.removeNamed", { name: r.name })}
              disabled={rows.length === 1}
              onClick={() => setRows((all) => all.filter((x) => x.id !== r.id))}
            >
              ✕
            </button>
          </li>
        ))}
      </ol>
      {gone.length > 0 && (
        <p className="m-0 flex flex-wrap items-center gap-2 text-[12.5px] text-muted">
          {t("settings.requestReasons.gone")}
          {gone.map((d) => (
            <button
              key={d.key}
              type="button"
              className="btn touch-44 py-0.5 text-[12px]"
              onClick={() => setRows((all) => [...all, { id: d.key, key: d.key, name: names.name(d.key) }])}
            >
              {t("settings.requestReasons.back", { name: names.name(d.key) })}
            </button>
          ))}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn touch-44"
          onClick={() => setRows((all) => [...all, { id: crypto.randomUUID(), name: "" }])}
        >
          {t("settings.requestReasons.add")}
        </button>
        {changed && (
          <>
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={save.isPending || rows.some((r) => !r.name.trim())}
              onClick={() => save.mutate()}
            >
              {t("settings.common.salva")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setRows(start)}>
              {t("settings.common.annulla")}
            </button>
          </>
        )}
      </div>
      <ErrorNote error={save.error} />
    </section>
  );
}
