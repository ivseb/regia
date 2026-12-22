// Pezzi di interfaccia dei responsabili della configurazione, usati dalle pagine di configurazione:
// la riga «Lo gestisce: <gruppo> (n persone)» e la sezione «Le mie aree» di Impostazioni.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { OwnerEditor } from "../pages/configuration/OwnersEdit";
import {
  myAreas,
  ownersOf,
  useConfigOwners,
  type ConfigArea,
  type ConfigKind,
  type ConfigOwner,
} from "../api/ownersApi";

type T = ReturnType<typeof useT>;

/** Un responsabile in parole: «Sicurezza (4 persone)» per un gruppo o un'unità, il nome per una persona. */
export function ownerText(t: T, o: Pick<ConfigOwner, "group" | "member" | "unit" | "people">): string {
  const set = o.group ?? o.unit;
  if (set) return t("owners.owns.group", { name: set, people: t("owners.people", { count: o.people }) });
  return o.member ?? "";
}

/**
 * «Lo gestisce: <gruppo> (n persone)» in una scheda d'oggetto. Senza responsabili decide l'amministratore.
 * `readOnly`: la persona che guarda non può modificarlo; lo si dice in una frase.
 * `quiet`: senza responsabili (e senza sola lettura) non mostra nulla, per le schede compatte.
 */
export function OwnerLine({
  area,
  kind,
  objectKey,
  readOnly,
  quiet,
  className,
}: {
  area: ConfigArea;
  kind: ConfigKind;
  objectKey: string;
  readOnly?: boolean;
  quiet?: boolean;
  className?: string;
}) {
  const t = useT();
  const me = useMe();
  const [editing, setEditing] = useState(false);
  const owners = useConfigOwners(area);
  if (owners.isPending || owners.error) return null;
  const perms = me.data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("tenant.admin") || perms.includes("*");
  const mine = ownersOf(owners.data.items, area, kind, objectKey);
  if (quiet && !mine.length && !readOnly && !admin) return null;
  const who = mine.length ? mine.map((o) => ownerText(t, o)).join(", ") : t("owners.owns.admin");
  return (
    <div className={`flex flex-col gap-2 ${className ?? ""}`}>
      <p className="m-0 flex flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted" data-testid="lo-gestisce">
        <span>{t("owners.owns.label", { who })}</span>
        {readOnly && <span className="font-semibold">{t("owners.owns.readOnly")}</span>}
        {admin && (
          <button
            type="button"
            className="btn btn-quiet touch-44"
            aria-expanded={editing}
            onClick={() => setEditing((v) => !v)}
            data-testid="lo-gestisce-cambia"
          >
            {editing ? t("owners.owns.close") : t("owners.owns.change")}
          </button>
        )}
      </p>
      {admin && editing && <OwnerEditor area={area} kind={kind} objectKey={objectKey} owners={mine} />}
    </div>
  );
}

/** Il nome di chi gestisce un oggetto, per «chiedi a …» (vuoto se nessuno: allora l'amministratore). */
export function useOwnerNames(area: ConfigArea, kind: ConfigKind, objectKey: string): string {
  const t = useT();
  const owners = useConfigOwners(area);
  const mine = ownersOf(owners.data?.items, area, kind, objectKey);
  return (
    mine
      .map((o) => o.group ?? o.unit ?? o.member ?? "")
      .filter(Boolean)
      .join(", ") || t("owners.owns.admin")
  );
}

/** Dove si configura ciascuna area, per i link di «Le mie aree». */
const AREA_HOME: Record<ConfigArea, string> = {
  processes: "/processes",
  reviews: "/settings/assessments",
  requirements: "/settings/requirements",
  devsecops: "/settings/devsecops",
  approvals: "/settings/who-approves",
  portal: "/settings/portal",
  governance: "/governance",
  organization: "/settings/calendars",
  compliance: "/compliance",
  risks: "/risks",
  continuity: "/architecture/continuity",
  documents: "/documents",
};

/** Per un oggetto, la pagina in cui si modifica (dove la rotta lo permette). */
export function objectLink(
  area: ConfigArea,
  kind: string,
  key: string,
): { to: string; params?: Record<string, string> } {
  if (area === "processes" && kind === "process") return { to: "/processes/$key", params: { key } };
  return { to: AREA_HOME[area] };
}

/** «Le mie aree»: ciò che la persona gestisce senza essere amministratrice. Niente se non ne ha. */
export function MyAreas() {
  const t = useT();
  const me = useMe();
  const areas = myAreas(me.data);
  if (areas.length === 0) return null;
  return (
    <section className="flex flex-col md:max-w-3xl" aria-labelledby="mie-aree" data-testid="mie-aree">
      <div className="flex flex-wrap items-baseline gap-x-3 border-b-2 border-rule pb-1.5">
        <h2 id="mie-aree" className="m-0 text-[18px] font-bold">
          {t("owners.mine.title")}
        </h2>
        <span className="text-[12.5px] text-muted">{t("owners.mine.intro")}</span>
      </div>
      <ul className="m-0 list-none p-0">
        {areas.map((a) => (
          <li
            key={a.area}
            className="flex flex-col gap-1 border-b border-hair py-2.5"
            data-testid={`mia-area-${a.area}`}
          >
            <Link
              to={AREA_HOME[a.area] as never}
              className="flex min-h-11 flex-wrap items-baseline gap-x-2 text-fg no-underline hover:text-accent"
            >
              <span className="font-semibold">{t(`owners.area.${a.area}` as const)}</span>
              {a.all && (
                <span className="border border-rule px-1.5 text-[11.5px] font-semibold text-muted">
                  {t("owners.mine.all")}
                </span>
              )}
              <span className="text-[12.5px] text-muted">{t(`owners.area.${a.area}.d` as const)}</span>
            </Link>
            {!a.all && a.objects.length > 0 && (
              <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 pl-3">
                {a.objects.map((o) => {
                  const l = objectLink(a.area, o.kind, o.key);
                  return (
                    <li key={`${o.kind}|${o.key}`}>
                      <Link
                        to={l.to as never}
                        params={l.params as never}
                        className="inline-flex min-h-11 items-center gap-1.5 text-fg hover:text-accent md:min-h-0"
                      >
                        <span>{o.name || o.key}</span>
                        <span className="text-[11.5px] text-muted">
                          {t(`owners.kind.${o.kind as ConfigKind}` as const)}
                        </span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
