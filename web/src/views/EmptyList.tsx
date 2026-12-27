// Stato vuoto delle liste di un'organizzazione senza nemmeno un elemento di quel tipo: una frase e
// l'azione giusta, al posto della barra della query e della tabella vuota.
import { Link } from "@tanstack/react-router";
import { EmptyState } from "../components/emptyState";
import { createsRequests } from "../lib/orgReach";
import { useMe } from "../shell";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";

type Def = { to?: string; search?: Record<string, string>; perm?: string };

/** I tipi che hanno uno stato vuoto, e dove porta il pulsante. */
const DEFS: Record<string, Def> = {
  business_request: { to: "/requests/new" },
  risk: { to: "/risks", search: { tab: "risks" }, perm: "element.write" },
  incident: { to: "/risks", search: { tab: "incidents" } },
  control: { to: "/compliance", search: { tab: "controls" } },
  page: { to: "/documents" },
  application: { to: "/architecture", search: { tab: "applications" } },
  logical_asset: { to: "/architecture", search: { tab: "asset" } },
  impact: {},
};

export const hasEmptyState = (typeKey: string) => typeKey in DEFS;

export function EmptyList({ typeKey }: { typeKey: string }) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const has = (p?: string) => !p || perms.includes("*") || perms.includes(p);
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const d = DEFS[typeKey];
  const may = typeKey === "business_request" ? createsRequests(me) : has(d?.perm);
  if (!d) return null;
  return (
    <div className="flex flex-col gap-3 px-4 py-4 md:px-7" data-testid="lista-vuota">
      <EmptyState
        title={t(`work.vuoti.${typeKey}.titolo` as Key)}
        text={t(`work.vuoti.${typeKey}.testo` as Key)}
        action={
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            {d.to && may && (
              <Link to={d.to as never} search={d.search as never} className="btn btn-primary no-underline">
                {t(`work.vuoti.${typeKey}.azione` as Key)}
              </Link>
            )}
            {admin && (
              <Link
                to="/settings/setup"
                search={{ tab: "start" }}
                className="touch-44 inline-flex items-center text-accent underline"
              >
                {t("work.vuoti.modello")}
              </Link>
            )}
          </div>
        }
      />
    </div>
  );
}
