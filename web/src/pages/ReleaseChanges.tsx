// «Cosa è stato rilasciato» nella pagina di un rilascio (/rilasci/$id): i commit fra il rilascio
// precedente e questo (anche senza chiavi di elementi), le vulnerabilità chiuse e introdotte e i
// pacchetti cambiati. Dove il dato manca lo dice, con il motivo: mai uno zero muto.
import { tr } from "../i18n/core";
import { SectionTitle, date } from "../ui";
import type { CveChange, PackageChange, ReleaseChanges, ReleaseDetail } from "../releasesApi";

export function ReleaseChangesSection({ d }: { d: ReleaseDetail }) {
  const c = d.changes;
  if (!c) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-label={tr("contesto.rilascio.titolo")}
      data-testid="cosa-rilasciato"
    >
      <SectionTitle>{tr("contesto.rilascio.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("contesto.rilascio.aiuto")}</p>
      <CommitList c={c} />
      <CveBlock c={c} />
      <SbomBlock c={c} />
    </section>
  );
}

function CommitList({ c }: { c: ReleaseChanges }) {
  const l = c.log;
  return (
    <div className="flex min-w-0 flex-col gap-1.5" data-testid="commit-rilascio">
      <h3 className="label m-0">
        {tr("contesto.rilascio.commit.titolo")}
        {l.available && (
          <span className="ml-2 font-mono normal-case tabular">
            {tr("contesto.rilascio.commit.conteggio", { count: l.total })}
          </span>
        )}
      </h3>
      {!l.available && <p className="m-0 text-[13px] text-flag">{tr("contesto.rilascio.commit.no_log")}</p>}
      {l.available && l.commits.length === 0 && (
        <p className="m-0 text-[13px] text-muted">
          {c.previous_version
            ? tr("contesto.rilascio.commit.nessuno", { precedente: c.previous_version })
            : tr("contesto.rilascio.commit.nessuno_primo")}
        </p>
      )}
      {l.commits.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {l.commits.map((x) => (
            <li
              key={x.sha}
              className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13.5px] sm:grid-cols-[72px_minmax(0,1fr)_auto]"
              data-testid="commit-voce"
            >
              {x.url ? (
                <a
                  href={x.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="hidden font-mono text-[12px] sm:inline"
                  aria-label={tr("contesto.rilascio.commit.apri", { sha: x.sha.slice(0, 7) })}
                >
                  {x.sha.slice(0, 7)}
                </a>
              ) : (
                <span className="hidden font-mono text-[12px] text-muted sm:inline">{x.sha.slice(0, 7)}</span>
              )}
              {x.url ? (
                <a href={x.url} target="_blank" rel="noopener noreferrer" className="min-w-0 break-words text-fg">
                  {x.title || x.sha.slice(0, 7)}
                </a>
              ) : (
                <span className="min-w-0 break-words">{x.title || x.sha.slice(0, 7)}</span>
              )}
              <span className="col-span-2 text-[12px] text-muted tabular sm:col-span-1">
                {[x.author, date(x.at)].filter(Boolean).join(" · ")}
              </span>
            </li>
          ))}
        </ul>
      )}
      {l.available && l.total > l.commits.length && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("contesto.rilascio.commit.troncato", { mostrati: l.commits.length, totale: l.total })}
        </p>
      )}
      {l.available && l.partial && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("contesto.rilascio.commit.parziale")}</p>
      )}
    </div>
  );
}

const REASON_CVE = ["no_previous", "no_previous_scan", "no_current_scan"];
const REASON_SBOM = ["no_previous", "no_previous_sbom", "no_current_sbom"];

function CveRows({ title, rows, total, tone }: { title: string; rows: CveChange[]; total: number; tone: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="label">{title}</span>
      {rows.length === 0 ? (
        <span className="text-[13px] text-muted">{tr("contesto.rilascio.cve.nessuna")}</span>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0 text-[13px]">
          {rows.map((r) => (
            <li
              key={`${r.cve}|${r.package}`}
              className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1"
              data-testid="cve-cambiata"
            >
              <span className={`font-mono ${tone}`}>{r.cve || "—"}</span>
              <span className="text-muted">{r.severity}</span>
              <span>
                {r.package}
                {r.installed ? ` ${r.installed}` : ""}
              </span>
              {r.fixed_in && (
                <span className="text-muted">{tr("contesto.rilascio.cve.correzione", { versione: r.fixed_in })}</span>
              )}
            </li>
          ))}
        </ul>
      )}
      {total > rows.length && (
        <span className="text-[12px] text-muted">{tr("contesto.rilascio.cve.altre", { n: total - rows.length })}</span>
      )}
    </div>
  );
}

function CveBlock({ c }: { c: ReleaseChanges }) {
  const v = c.cve;
  const title = c.previous_version
    ? tr("contesto.rilascio.cve.titolo", { precedente: c.previous_version })
    : tr("contesto.rilascio.cve.titolo_senza");
  const reason = v.reason && REASON_CVE.includes(v.reason) ? v.reason : "no_previous_scan";
  return (
    <div className="flex min-w-0 flex-col gap-1.5" data-testid="cve-rilascio">
      <h3 className="label m-0">{title}</h3>
      {!v.available ? (
        <p className="m-0 text-[13px] text-flag">
          {tr(`contesto.rilascio.cve.${reason}` as "contesto.rilascio.cve.no_previous")}
        </p>
      ) : (
        <>
          <p className="m-0 text-[13.5px] tabular">
            {tr("contesto.rilascio.cve.riepilogo", {
              introdotte: v.introduced_total,
              chiuse: v.closed_total,
              invariate: v.unchanged,
            })}
          </p>
          <div className="grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2">
            <CveRows
              title={tr("contesto.rilascio.cve.introdotte")}
              rows={v.introduced}
              total={v.introduced_total}
              tone="text-danger"
            />
            <CveRows title={tr("contesto.rilascio.cve.chiuse")} rows={v.closed} total={v.closed_total} tone="text-ok" />
          </div>
        </>
      )}
    </div>
  );
}

function PackageRows({ title, rows, total }: { title: string; rows: PackageChange[]; total: number }) {
  if (total === 0) return null;
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="label">{title}</span>
      <ul className="m-0 flex list-none flex-col p-0 text-[13px]">
        {rows.map((r) => (
          <li
            key={`${r.type}|${r.name}`}
            className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1"
            data-testid="pacchetto-cambiato"
          >
            <span className="font-mono">{r.name}</span>
            <span className="text-muted tabular">{r.from && r.to ? `${r.from} → ${r.to}` : r.from || r.to}</span>
          </li>
        ))}
      </ul>
      {total > rows.length && (
        <span className="text-[12px] text-muted">{tr("contesto.rilascio.sbom.altri", { n: total - rows.length })}</span>
      )}
    </div>
  );
}

function SbomBlock({ c }: { c: ReleaseChanges }) {
  const s = c.sbom;
  const title = c.previous_version
    ? tr("contesto.rilascio.sbom.titolo", { precedente: c.previous_version })
    : tr("contesto.rilascio.sbom.titolo_senza");
  const reason = s.reason && REASON_SBOM.includes(s.reason) ? s.reason : "no_previous_sbom";
  return (
    <div className="flex min-w-0 flex-col gap-1.5" data-testid="sbom-rilascio">
      <h3 className="label m-0">{title}</h3>
      {!s.available ? (
        <p className="m-0 text-[13px] text-flag">
          {tr(`contesto.rilascio.sbom.${reason}` as "contesto.rilascio.sbom.no_previous")}
        </p>
      ) : (
        <>
          <p className="m-0 text-[13.5px] tabular">
            {tr("contesto.rilascio.sbom.riepilogo", {
              aggiunti: s.added_total,
              tolti: s.removed_total,
              cambiati: s.changed_total,
            })}
          </p>
          <div className="grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-3">
            <PackageRows title={tr("contesto.rilascio.sbom.aggiunti")} rows={s.added} total={s.added_total} />
            <PackageRows title={tr("contesto.rilascio.sbom.tolti")} rows={s.removed} total={s.removed_total} />
            <PackageRows title={tr("contesto.rilascio.sbom.cambiati")} rows={s.changed} total={s.changed_total} />
          </div>
        </>
      )}
    </div>
  );
}
