// «Processo non seguito»: che cosa è stato saltato con un motivo, che cosa manca senza che nessuno l'abbia deciso, e i conti di
// ogni progetto.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { oversightApi, oversightKeys, type OverseenProject, type Overview, type Skip } from "../../api/oversightApi";
import { usePages } from "../../components/Pages";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Cell, Head, linkButton, note, Row, Table } from "./table";
import { shortDay, skipDetail, skipText, stepName, stepNote, type Narrowed } from "./words";

type Names = Map<string, OverseenProject>;

export function SkippedTab({ o, names, onOpen }: { o: Narrowed; names: Names; onOpen: (id: string) => void }) {
  return (
    <div className="flex flex-col gap-8">
      {o.skips.length > 0 && <Skips scope={o.scope} rows={o.skips} names={names} canAct={o.can_act} />}
      {o.missing.length > 0 && <Missing scope={o.scope} rows={o.missing} names={names} />}
      {o.projects.length > 0 && <PerProject scope={o.scope} rows={o.projects} onOpen={onOpen} />}
    </div>
  );
}

const title = "m-0 text-[17px] font-bold";

function Skips({ scope, rows, names, canAct }: { scope: string; rows: Skip[]; names: Names; canAct: boolean }) {
  const t = useT();
  const paged = usePages(rows, scope);
  const action = canAct || rows.some((s) => s.read_at);
  return (
    <section className="flex flex-col gap-2" aria-labelledby="governo-saltati">
      <h2 id="governo-saltati" className={title}>
        {t("projects.oversight.skips.title")}
      </h2>
      <Table
        testId="saltati-con-motivo"
        head={[
          [t("projects.oversight.col.skipped"), "lg:w-[29%]"],
          [t("projects.oversight.col.project"), "lg:w-[20%]"],
          [t("projects.oversight.col.decidedBy"), "lg:w-[16%]"],
          [t("projects.oversight.col.reason"), "lg:w-[21%]"],
          ...(action ? [["", "lg:w-[14%]"] as [string, string]] : []),
        ]}
      >
        {paged.items.map((s) => (
          <SkipRow
            key={s.kind + s.id}
            s={s}
            project={names.get(s.project_id)?.title ?? ""}
            action={action}
            can={canAct}
          />
        ))}
      </Table>
      {rows.length > 25 && paged.controls}
    </section>
  );
}

function SkipRow({ s, project, action, can }: { s: Skip; project: string; action: boolean; can: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const read = useMutation({
    mutationFn: () => oversightApi.markRead(s),
    onSuccess: () => qc.invalidateQueries({ queryKey: oversightKeys.all }),
  });
  const text = skipText(t, s);
  const detail = skipDetail(t, s, project);
  return (
    <Row testId={`saltato-${s.kind}`}>
      <Head>
        <span className="font-semibold">{text}</span>
        {detail && <span className={note}>{detail}</span>}
        {s.date && <span className={note}>{shortDay(s.date)}</span>}
      </Head>
      <Cell name={t("projects.oversight.col.project")}>{project}</Cell>
      <Cell name={t("projects.oversight.col.decidedBy")}>{s.who || "–"}</Cell>
      <Cell name={t("projects.oversight.col.reason")}>
        {s.reason ? `«${s.reason}»` : t("projects.oversight.noReason")}
      </Cell>
      {action && (
        <Cell>
          {s.read_at ? (
            <span className="text-muted">{t("projects.oversight.skips.readOn", { date: shortDay(s.read_at) })}</span>
          ) : (
            can && (
              <button
                type="button"
                className="btn"
                disabled={read.isPending}
                aria-label={t("projects.oversight.skips.readFor", { what: text, project })}
                onClick={() => read.mutate()}
              >
                {t("projects.oversight.skips.read")}
              </button>
            )
          )}
          <ErrorNote error={read.error} />
        </Cell>
      )}
    </Row>
  );
}

function Missing({ scope, rows, names }: { scope: string; rows: Overview["missing"]; names: Names }) {
  const t = useT();
  const paged = usePages(rows, scope);
  return (
    <section className="flex flex-col gap-2" aria-labelledby="governo-mancano">
      <h2 id="governo-mancano" className={title}>
        {t("projects.oversight.missing.title")}
      </h2>
      <p className={`m-0 ${note}`}>{t("projects.oversight.missing.note")}</p>
      <Table
        testId="passi-mancanti"
        head={[
          [t("projects.oversight.col.step"), "lg:w-[36%]"],
          [t("projects.oversight.col.project"), "lg:w-[27%]"],
          [t("projects.oversight.col.status"), "lg:w-[37%]"],
        ]}
      >
        {paged.items.map((m, i) => (
          <Row key={paged.start + i}>
            <Head>
              <span className="font-semibold">{stepName(t, m)}</span>
            </Head>
            <Cell name={t("projects.oversight.col.project")}>{names.get(m.project_id)?.title ?? ""}</Cell>
            <Cell name={t("projects.oversight.col.status")}>{stepNote(t, m)}</Cell>
          </Row>
        ))}
      </Table>
      {rows.length > 25 && paged.controls}
    </section>
  );
}

function PerProject({ scope, rows, onOpen }: { scope: string; rows: OverseenProject[]; onOpen: (id: string) => void }) {
  const t = useT();
  const sorted = [...rows].sort(
    (a, b) =>
      b.counts.missed - a.counts.missed || b.counts.skipped - a.counts.skipped || a.title.localeCompare(b.title),
  );
  const paged = usePages(sorted, scope);
  const cols = [
    [t("projects.oversight.col.due"), (p: OverseenProject) => p.counts.due, ""],
    [t("projects.oversight.col.onTime"), (p: OverseenProject) => p.counts.on_time, ""],
    [t("projects.oversight.col.late"), (p: OverseenProject) => p.counts.late, ""],
    [t("projects.oversight.col.skippedCount"), (p: OverseenProject) => p.counts.skipped, "font-semibold text-flag"],
    [t("projects.oversight.col.missed"), (p: OverseenProject) => p.counts.missed, "font-semibold text-danger"],
  ] as const;
  return (
    <section className="flex flex-col gap-2" aria-labelledby="governo-per-progetto">
      <h2 id="governo-per-progetto" className={title}>
        {t("projects.oversight.perProject.title")}
      </h2>
      <Table
        testId="progetto-per-progetto"
        head={[
          [t("projects.oversight.col.project"), "lg:w-[36%]"],
          ...cols.map(([name], i): [string, string] => [name, i === 0 ? "lg:w-[16%]" : "lg:w-[12%]"]),
        ]}
      >
        {paged.items.map((p) => (
          <Row key={p.id}>
            <Head>
              <button type="button" className={linkButton} onClick={() => onOpen(p.id)}>
                {p.title}
              </button>
            </Head>
            {cols.map(([name, of, tone], i) => {
              const n = of(p);
              return (
                <Cell key={name} name={name} className={n ? tone : "text-muted"}>
                  {n || (i === 0 ? 0 : "–")}
                </Cell>
              );
            })}
          </Row>
        ))}
      </Table>
      {rows.length > 25 && paged.controls}
    </section>
  );
}
