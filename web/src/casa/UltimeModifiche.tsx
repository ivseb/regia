// Riquadro «Ultime modifiche qui»: le ultime 5 modifiche di un'area o di un oggetto di
// configurazione, con chi e quando. Si monta in fondo (o a lato) di ogni pagina di configurazione.
// Lo vede solo chi può configurare quell'area o quell'oggetto: per gli altri la risposta è 403 e
// il riquadro non compare. Il link al registro serve solo a chi ha audit.read (can_audit).
// Vedi docs/sviluppo/registro-config.md.
import { useEffect, useRef, useState } from "react";
import { useIsMutating, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ApiError } from "../api";
import { adminApi, type ConfigAuditItem } from "../adminApi";
import { actionLabel } from "../auditLabels";
import { dateTime } from "../pages/adminUi";
import { useT } from "../i18n/react";
import { RipristinaValori } from "./ripristino";

export function UltimeModifiche({
  area,
  kind,
  objectKey,
  limit = 5,
  enabled = true,
  className = "",
  azioni,
}: {
  area: string;
  /** Tipo e chiave dell'oggetto (come in config_owners); senza, le modifiche di tutta l'area. */
  kind?: string;
  objectKey?: string;
  limit?: number;
  /** false per chi si sa già che non può modificare la pagina: nessuna chiamata. */
  enabled?: boolean;
  className?: string;
  /** Solo queste azioni dell'area (prefissi), per le pagine che ne mostrano una parte. */
  azioni?: string[];
}) {
  const t = useT();
  const q = useQuery({
    queryKey: ["config-audit", area, kind ?? "", objectKey ?? "", limit, azioni ?? []],
    queryFn: () => adminApi.configAudit(area, kind, objectKey, limit, azioni),
    retry: false,
    staleTime: 0,
    enabled,
  });
  // Dopo ogni salvataggio dell'utente (una mutazione che finisce) il riquadro si rilegge da solo.
  const mutating = useIsMutating();
  const prev = useRef(0);
  const { refetch } = q;
  useEffect(() => {
    if (prev.current > 0 && mutating === 0) void refetch();
    prev.current = mutating;
  }, [mutating, refetch]);

  // 403: la persona non configura questo oggetto, e il riquadro non esiste per lei.
  if (q.error instanceof ApiError && (q.error.status === 403 || q.error.status === 401)) return null;
  if (!enabled || q.isPending) return null;
  return (
    <aside
      aria-label={t("configurazione.recenti.title")}
      className={`flex min-w-0 flex-col gap-2 border-t border-hair pt-4 ${className}`}
      data-testid="ultime-modifiche"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 className="m-0 text-[13px] font-semibold text-muted">{t("configurazione.recenti.title")}</h2>
        {q.data?.can_audit && (
          <Link
            to="/configurazione/audit"
            search={{ area, entity_id: undefined }}
            className="inline-flex min-h-11 items-center text-[13px] md:min-h-0"
          >
            {t("configurazione.recenti.all")}
          </Link>
        )}
      </div>
      {q.error ? (
        <p className="m-0 text-[13px] text-muted">{t("configurazione.recenti.error")}</p>
      ) : q.data && q.data.items.length > 0 ? (
        <ol className="m-0 flex min-w-0 list-none flex-col p-0">
          {q.data.items.map((it) => (
            <Riga key={it.seq} it={it} />
          ))}
        </ol>
      ) : (
        <p className="m-0 text-[13px] text-muted">{t("configurazione.recenti.empty")}</p>
      )}
    </aside>
  );
}

function Riga({ it }: { it: ConfigAuditItem }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const hasPayload = Object.keys(it.payload ?? {}).length > 0;
  return (
    <li className="flex min-w-0 flex-col gap-0.5 border-b border-hair py-2 last:border-b-0">
      <span className="min-w-0 [overflow-wrap:anywhere] font-medium">{actionLabel(it.action)}</span>
      {restoredNote(it.payload, t) && <span className="text-[12.5px] text-muted">{restoredNote(it.payload, t)}</span>}
      <span className="text-[12.5px] text-muted">
        {it.actor_name ??
          (it.actor_member_id ? t("configurazione.audit.membroNonPiuPresente") : t("configurazione.recenti.system"))}
        {" · "}
        <time dateTime={it.at}>{dateTime(it.at)}</time>
        {hasPayload && (
          <>
            {" · "}
            <button
              type="button"
              className="text-muted underline"
              aria-expanded={open}
              onClick={() => setOpen((o) => !o)}
            >
              {open ? t("configurazione.recenti.hideDetails") : t("configurazione.recenti.details")}
            </button>
          </>
        )}
      </span>
      {open && (
        <pre className="m-0 mt-1 whitespace-pre-wrap break-all border-l-2 border-hair pl-3 font-mono text-[11.5px]">
          {JSON.stringify(it.payload, null, 2)}
        </pre>
      )}
      {it.restorable && <RipristinaValori seq={it.seq} />}
    </li>
  );
}

/** «Ripristino della modifica n. 12» / «Riportata la versione 3», se l'evento nasce da un ripristino. */
export function restoredNote(payload: Record<string, unknown> | undefined, t: ReturnType<typeof useT>): string | null {
  const seq = payload?.restored_from_seq;
  if (typeof seq === "number") return t("configurazione.ripristino.daRipristino", { seq });
  const n = payload?.restored_from_version;
  if (typeof n === "number") return t("configurazione.ripristino.daVersione", { n });
  return null;
}
