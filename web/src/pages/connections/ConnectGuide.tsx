// La guida che collega un'applicazione, in quattro passi: quale, con che cosa, le righe da copiare, che cosa arriva.
import { useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { connectionsApi, type Connection, type Health } from "../../api/connectionsApi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { serviceNameFrom } from "../../lib/connections";
import { firstSystem, rememberSystem, SYSTEMS, TRIED, type System, type Where } from "../../lib/pipelinePieces";
import { useT } from "../../i18n/react";
import { pathVisible } from "../../modules";
import { useMe } from "../../shell";
import { Arrivals } from "./Arrivals";
import { KeyStep } from "./KeyStep";
import { Lines } from "./Lines";

const WAIT = 4000;

export function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="flex min-w-0 flex-col gap-3 border-l-2 border-rule pl-4" data-testid={`passo-${n}`}>
      <h2 className="m-0 text-lg">
        <span className="tabular text-muted">{n}.</span> {title}
      </h2>
      {children}
    </li>
  );
}

/** Senza applicazioni in anagrafica non c'è niente a cui legare una chiave: si dice da dove si comincia. */
function NoApplications() {
  const t = useT();
  const me = useMe().data;
  return (
    <p className="m-0">
      {t("connections.s1.empty")}{" "}
      {pathVisible(me, "/architecture") && (
        <Link to="/architecture" className="text-accent underline">
          {t("connections.s1.register")}
        </Link>
      )}
    </p>
  );
}

function PickApplication({ h, app, onApp }: { h: Health; app: string; onApp: (id: string) => void }) {
  const t = useT();
  if (h.applications.length === 0) return <NoApplications />;
  if (h.can_configure)
    return (
      <EntitySelect
        kind="application"
        aria-label={t("connections.s1.label")}
        className="field max-w-xl"
        value={app}
        onChange={onApp}
        noneLabel={t("connections.s1.pick")}
      />
    );
  const mine = h.applications.filter((a) => a.can_connect);
  if (mine.length === 0) return <p className="m-0">{t("connections.s1.nobody")}</p>;
  return (
    <Select
      className="field max-w-xl"
      aria-label={t("connections.s1.label")}
      value={app}
      onChange={(e) => onApp(e.target.value)}
    >
      <option value="">{t("connections.s1.pick")}</option>
      {mine.map((a) => (
        <option key={a.id} value={a.id}>
          {a.title}
        </option>
      ))}
    </Select>
  );
}

function PickSystem({ value, onPick }: { value: System; onPick: (k: System) => void }) {
  const t = useT();
  const name = (k: System, n: string | null) =>
    n ?? t(k === "curl" ? "prepare.piece.sistema.curl" : "prepare.piece.sistema.altro");
  return (
    <>
      <div role="group" aria-label={t("connections.s2.label")} className="flex flex-wrap gap-2">
        {SYSTEMS.map((s) => (
          <button
            key={s.k}
            type="button"
            aria-pressed={s.k === value}
            className={`min-h-11 border px-3 py-1.5 ${s.k === value ? "border-accent bg-sel font-semibold" : "border-hair"}`}
            onClick={() => onPick(s.k)}
          >
            {name(s.k, s.name)}
          </button>
        ))}
      </div>
      {!TRIED.includes(value) && value !== "curl" && (
        <p className="m-0 text-[13px] text-muted">{t("connections.s2.untried")}</p>
      )}
    </>
  );
}

/** Dal secondo passo in poi: l'applicazione c'è. */
function Connect({ c, error }: { c: Connection; error: unknown }) {
  const t = useT();
  const a = c.application;
  const [system, setSystem] = useState<System>(() => firstSystem(a.services[0]?.provider ?? ""));
  const [service, setService] = useState(() => a.services[0]?.name ?? serviceNameFrom(a.title));
  const [where, setWhere] = useState<Where>({ environment: "prod", platform: "", exposure: "", address: "" });
  const ready = c.keys.length > 0;
  return (
    <>
      <Step n={2} title={t("connections.s2.title")}>
        <PickSystem value={system} onPick={(k) => (setSystem(k), rememberSystem(k))} />
      </Step>
      <Step n={3} title={t("connections.s3.title")}>
        <KeyStep c={c} system={system} service={service} onService={setService} />
        {ready && service && <Lines system={system} service={service} where={where} onWhere={setWhere} />}
      </Step>
      {ready && (
        <Step n={4} title={t("connections.s4.title")}>
          <Arrivals c={c} service={service} where={where} />
          <ErrorNote error={error} />
        </Step>
      )}
    </>
  );
}

export function ConnectGuide({
  app,
  onApp,
  onClose,
}: {
  app: string;
  onApp: (id: string) => void;
  onClose: () => void;
}) {
  const t = useT();
  const health = useQuery({ queryKey: ["connections"], queryFn: connectionsApi.health });
  // Finché c'è una chiave si aspetta il primo invio: la pagina si aggiorna da sola.
  const one = useQuery({
    queryKey: ["connections", app],
    queryFn: () => connectionsApi.one(app),
    enabled: !!app,
    refetchInterval: (q) => (q.state.data?.keys.length ? WAIT : false),
  });
  // Un collegamento può portare il codice dell'applicazione: la scelta vuole l'identificativo.
  const chosen = one.data?.application.id ?? app;
  return (
    <div className="flex min-w-0 flex-col gap-5" data-testid="guida-collegamento">
      <div>
        <button type="button" className="btn" onClick={onClose}>
          {t("connections.back")}
        </button>
      </div>
      <ol className="m-0 flex list-none flex-col gap-7 p-0">
        <Step n={1} title={t("connections.s1.title")}>
          {health.isPending && <Loading rows={1} />}
          <ErrorNote error={health.error} />
          {health.data && <PickApplication h={health.data} app={chosen} onApp={onApp} />}
        </Step>
        {app && one.isPending && <Loading rows={3} />}
        {app && !one.data && <ErrorNote error={one.error} />}
        {one.data && <Connect c={one.data} error={one.error} />}
      </ol>
    </div>
  );
}
