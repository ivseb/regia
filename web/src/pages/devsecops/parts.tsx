// Parti comuni dei cinque pannelli DevSecOps: la testata di una sezione, critiche e alte, il nome
// dell'applicazione (apre il suo percorso), le scelte a pulsanti, e il pulsante di un'azione.
// Il pulsante c'è solo se l'azione si può avviare adesso (GET /devsecops/ops/ready): altrimenti, se
// si conosce l'indirizzo, c'è il collegamento per farlo sulla piattaforma. Regia coordina, non obbliga.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ThirdPartyLabel } from "../../components/environments";
import { tr, type Key } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import { panelsApi } from "../../api/panelsApi";
import { ErrorNote } from "../../components/ui";
import type { OpKind } from "../vulnerabilities/vulnOps";
import { opsApi, type RequestInput } from "../../api/vulnOpsApi";
import { PageHeader } from "../../shell";
import { crumbs } from "../../lib/crumbs";
import { DevsecopsTabs, ReleasesTabs } from "../../components/portfolio-ui";
import { Dialog } from "../../components/work-ui";

/** La cornice di un pannello: titolo, schede, e il contenuto con il testo dei pannelli. */
/** `aiuto`: la frase che spiega il pannello, dietro il «?» del titolo (chiusa di partenza, ricordata per persona). */
export function Panel({
  title,
  testid,
  actions,
  rilasci,
  aiuto,
  children,
}: {
  title: string;
  testid: string;
  actions?: ReactNode;
  rilasci?: boolean;
  aiuto?: ReactNode;
  children: ReactNode;
}) {
  return (
    <>
      <PageHeader path={crumbs(rilasci ? "delivery" : "devsecops")} title={title} actions={actions} aiuto={aiuto} />
      {rilasci ? <ReleasesTabs /> : <DevsecopsTabs />}
      <div className="pannello flex max-w-[1320px] min-w-0 flex-col gap-8 px-4 pt-5 pb-24 md:px-7" data-testid={testid}>
        {children}
      </div>
    </>
  );
}

export function Sezione({
  title,
  note,
  testid,
  children,
}: {
  title: ReactNode;
  note?: ReactNode;
  testid?: string;
  children: ReactNode;
}) {
  return (
    <section className="flex min-w-0 flex-col" data-testid={testid}>
      <div className="flex flex-col gap-1 border-b-2 border-rule pb-2">
        <h2>{title}</h2>
        {note && <p className="m-0 max-w-[90ch] text-[13.5px] text-muted">{note}</p>}
      </div>
      {children}
    </section>
  );
}

/** «7 dicembre»; con l'anno solo se non è quello corrente. */
export function giorno(iso: string | null | undefined): string {
  if (!iso) return "";
  const d = new Date(iso);
  return fmtDate(iso, {
    day: "numeric",
    month: "long",
    ...(d.getFullYear() === new Date().getFullYear() ? {} : { year: "numeric" }),
  });
}

/** «oggi», «ieri» o la data: per le tabelle, dove «3 ore fa» cambia a ogni sguardo. */
export function quando(iso: string | null | undefined): string {
  if (!iso) return "";
  const mezzanotte = new Date();
  mezzanotte.setHours(0, 0, 0, 0);
  const t = new Date(iso).getTime();
  if (t >= mezzanotte.getTime() && t < mezzanotte.getTime() + 86_400_000) return tr("panels.oggi");
  if (t >= mezzanotte.getTime() - 86_400_000 && t < mezzanotte.getTime()) return tr("panels.ieri");
  return giorno(iso);
}

/** «1 critica, 4 alte» a parole; vuoto se non ce ne sono. */
export function gravi(critical: number, high: number): string {
  return [
    critical > 0 ? tr("environments.matrice.critiche", { count: critical }) : "",
    high > 0 ? tr("environments.matrice.high_pl", { count: high }) : "",
  ]
    .filter(Boolean)
    .join(", ");
}

/** Critiche e alte di una versione. `analyzed` falso: mai analizzata, che non vuol dire pulita. */
export function Severe({ analyzed, critical, high }: { analyzed: boolean; critical: number; high: number }) {
  if (!analyzed)
    return (
      <span
        className="font-semibold text-flag"
        title={tr("environments.matrice.never_analyzed_title")}
        data-testid="mai-analizzata"
      >
        {tr("panels.never_analyzed")}
      </span>
    );
  if (critical + high === 0) return <span className="text-ok">{tr("panels.none_severe")}</span>;
  return <span className={`font-semibold ${critical > 0 ? "text-danger" : "text-flag"}`}>{gravi(critical, high)}</span>;
}

/** Il nome del servizio: apre il percorso dell'applicazione, se è associato a una. */
export function ServiceName({
  name,
  app,
  title,
  origin,
}: {
  name: string;
  app: string | null;
  title?: string | null;
  origin?: string | null;
}) {
  return (
    <span className="inline-flex min-w-0 flex-wrap items-baseline gap-x-2">
      {app ? (
        <Link
          to="/devsecops/applications/$key"
          params={{ key: app }}
          className="touch-44 max-md:inline-flex max-md:items-center nome font-semibold [overflow-wrap:anywhere]"
          title={title ?? undefined}
        >
          {name}
        </Link>
      ) : (
        <span className="font-semibold">{name}</span>
      )}
      <ThirdPartyLabel origin={origin} />
    </span>
  );
}

/** Versioni, rami e codici. I corti non si spezzano a metà; i lunghi vanno a capo dove serve. */
export const Mono = ({ children }: { children: ReactNode }) => (
  <span
    className={`font-mono text-[13px] tabular ${typeof children === "string" && children.length <= 16 ? "whitespace-nowrap" : "[overflow-wrap:anywhere]"}`}
  >
    {children}
  </span>
);

/** Una scelta a pulsanti affiancati, con un solo valore acceso. */
export function Scelta<T extends string>({
  label,
  value,
  options,
  onChange,
  testid,
}: {
  label: string;
  value: T;
  options: { key: T; label: string }[];
  onChange: (v: T) => void;
  testid?: string;
}) {
  return (
    <div role="group" aria-label={label} className="ux-switch" data-testid={testid}>
      {options.map((o, i) => (
        <button
          key={o.key}
          type="button"
          aria-pressed={value === o.key}
          onClick={() => onChange(o.key)}
          className={`cursor-pointer border-0 px-3 py-1.5 text-[13.5px] max-md:min-h-[44px] ${i > 0 ? "border-l border-rule" : ""} ${value === o.key ? "bg-fg font-semibold text-bg" : "bg-transparent text-fg hover:bg-sel"}`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

// ---------------------------------------------------------------------
// Azioni

const CHE_COSA: Record<OpKind, Key[]> = {
  rescan: ["panels.az.rescan.1", "panels.az.rescan.2"],
  prepare_fix: ["panels.az.prepare_fix.1", "panels.az.prepare_fix.2"],
  renovate: ["panels.az.renovate.1", "panels.az.renovate.2"],
  rerun: ["panels.az.rerun.1", "panels.az.rerun.2"],
  rebuild_image: ["panels.az.rebuild_image.1", "panels.az.rebuild_image.2", "panels.az.rebuild_image.3"],
  close_update: ["panels.az.close_update.1"],
  merge_update: ["panels.az.merge_update.1", "panels.az.merge_update.2"],
  prepare_release: ["panels.az.prepare_release.1", "panels.az.prepare_release.2"],
  remove_environment: ["panels.az.remove_environment.1", "panels.az.remove_environment.2"],
};

/** Le azioni che chi guarda può avviare adesso, per servizio. Una sola chiamata per pagina. */
export function useReady(): (service: string, kind: string) => boolean {
  const q = useQuery({ queryKey: ["ops-ready"], queryFn: panelsApi.readyF, staleTime: 60_000, retry: false });
  return (service, kind) => (q.data?.services[service] ?? []).includes(kind as OpKind);
}

type Richiesta = Omit<RequestInput, "kind" | "service"> & { kind: OpKind; service: string };

/**
 * Il pulsante di un'azione. Se adesso non si può avviare da qui e `url` c'è, il collegamento alla
 * piattaforma; altrimenti `altrimenti` (per esempio il rimando al pannello col dettaglio).
 */
export function Azione({
  r,
  label,
  primary,
  url,
  urlLabel,
  otherwise = null,
}: {
  r: Richiesta;
  label?: string;
  primary?: boolean;
  url?: string | null;
  urlLabel?: string;
  otherwise?: ReactNode;
}) {
  const pronta = useReady();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const m = useMutation({
    mutationFn: () => opsApi.request(r),
    onSuccess: () => {
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["vuln-ops"] });
      qc.invalidateQueries({ queryKey: ["ops-availability"] });
      qc.invalidateQueries({ queryKey: ["pannelli"] });
    },
  });
  if (m.data) {
    return (
      <span role="status" className="text-[13.5px]">
        {tr(
          m.data.status === "rejected" || m.data.status === "blocked"
            ? "panels.az.halted"
            : m.data.deduplicated
              ? "panels.az.already"
              : "panels.az.started",
        )}{" "}
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "operations", op: m.data.code }}
          className="font-mono font-semibold"
        >
          {m.data.code}
        </Link>
      </span>
    );
  }
  if (!pronta(r.service, r.kind)) return url ? <Apri url={url} label={urlLabel} /> : <>{otherwise}</>;
  const nome = label ?? tr(`panels.az.${r.kind}`);
  return (
    <>
      <button
        type="button"
        className={`btn py-1.5 ${primary ? "btn-primary" : ""}`}
        onClick={() => setOpen(true)}
        data-testid={`azione-${r.kind}`}
      >
        {nome}
      </button>
      {open && (
        <Dialog title={nome} onClose={() => setOpen(false)} wide>
          <form
            className="flex flex-col gap-3 text-left text-[14px] whitespace-normal"
            onSubmit={(e) => {
              e.preventDefault();
              m.mutate();
            }}
          >
            <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
              {CHE_COSA[r.kind].map((k) => (
                <li key={k}>{tr(k)}</li>
              ))}
            </ul>
            {r.branch && (
              <p className="m-0 text-muted">
                {tr("panels.az.ramo")} <Mono>{r.branch}</Mono>
              </p>
            )}
            <p className="m-0 text-muted">{tr("panels.az.registrata")}</p>
            <ErrorNote error={m.error} />
            <div className="flex flex-wrap gap-2">
              <button className="btn btn-primary" disabled={m.isPending} data-testid="azione-conferma">
                {nome}
              </button>
              <button type="button" className="btn" onClick={() => setOpen(false)}>
                {tr("common.cancel")}
              </button>
            </div>
          </form>
        </Dialog>
      )}
    </>
  );
}

/** Il collegamento alla piattaforma: ciò che da qui non si fa, si fa lì. */
export function Apri({ url, label }: { url: string; label?: string }) {
  return (
    <a href={url} target="_blank" rel="noreferrer" className="btn py-1.5 no-underline">
      {label ?? tr("panels.open_repository")}
    </a>
  );
}
