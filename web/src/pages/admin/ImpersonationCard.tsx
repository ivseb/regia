import type { SimulatePerson } from "../../api/impersonationApi";
import { ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { profileNames, typeLabel } from "./impersonationLabels";

/** Una riga della scheda: l'etichetta e i valori. Senza valori non c'è. */
function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-x-3 gap-y-0.5 border-t border-hair py-2 sm:grid-cols-[150px_minmax(0,1fr)]">
      <dt className="text-[12.5px] text-muted">{label}</dt>
      <dd className="m-0 text-[13.5px] [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

export function ImpersonationCard({
  p,
  start,
}: {
  p: SimulatePerson;
  start: { mutate: (input: { member_id: string; read_only: boolean }) => void; isPending: boolean };
}) {
  const t = useT();
  const names = profileNames(p.profiles, p.bodies);
  return (
    <div className="flex flex-col gap-3" data-testid="simula-scheda">
      <div className="flex flex-col gap-0.5">
        <span className="hidden text-[16px] font-bold [overflow-wrap:anywhere] md:block">{p.display_name}</span>
        <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
          {p.email} · {typeLabel(p.member_type)}
        </span>
        <span className="text-[12.5px] text-muted">
          {p.last_login_at
            ? t("impersonate.card.lastLogin", { when: ago(p.last_login_at) })
            : t("impersonate.card.neverLogin")}
        </span>
      </div>
      <div>
        {!p.current && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={start.isPending}
            data-testid="simula-anteprima"
            onClick={() => start.mutate({ member_id: p.member_id, read_only: true })}
          >
            {t("impersonate.preview")}
          </button>
        )}
        {!p.current && <p className="my-2 text-[12.5px] text-muted">{t("impersonate.warning")}</p>}
        <button
          type="button"
          className="btn touch-44"
          disabled={start.isPending || p.current}
          data-testid="simula-entra"
          onClick={() => start.mutate({ member_id: p.member_id, read_only: false })}
        >
          {p.current ? t("impersonate.current") : t("impersonate.enter", { name: p.display_name })}
        </button>
        {p.admin && !p.current && <p className="m-0 mt-1.5 text-[12.5px] text-muted">{t("impersonate.card.admin")}</p>}
      </div>
      <dl className="m-0 border-b border-hair">
        <Row label={t("impersonate.card.profiles")}>
          {names.length > 0 ? (
            <strong data-testid="simula-profili">{names.join(", ")}</strong>
          ) : (
            <span className="text-muted">{t("impersonate.card.noProfiles")}</span>
          )}
        </Row>
        {p.supplier && <Row label={t("impersonate.card.supplier")}>{p.supplier}</Row>}
        {p.roles.length > 0 && (
          <Row label={t("impersonate.card.roles")}>
            <ul className="m-0 list-none p-0">
              {p.roles.map((r, i) => (
                <li key={`${r.name}-${r.via_group ?? ""}-${i}`}>
                  {r.name}
                  {r.via_group && (
                    <span className="text-muted"> · {t("impersonate.card.viaGroup", { group: r.via_group })}</span>
                  )}
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.object_roles.length > 0 && (
          <Row label={t("impersonate.card.objectRoles")}>
            <ul className="m-0 list-none p-0">
              {p.object_roles.map((r) => (
                <li key={r.key}>
                  {r.name} <span className="text-muted">· {t("impersonate.card.elements", { count: r.elements })}</span>
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.teams.length > 0 && <Row label={t("impersonate.card.teams")}>{p.teams.join(", ")}</Row>}
        {p.groups.length > 0 && <Row label={t("impersonate.card.groups")}>{p.groups.join(", ")}</Row>}
        {p.bodies.length > 0 && (
          <Row label={t("impersonate.card.bodies")}>
            <ul className="m-0 list-none p-0">
              {p.bodies.map((b) => (
                <li key={b.id}>
                  {b.name} <span className="text-muted">· {t(`impersonate.body.${b.role}` as const)}</span>
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.units.length > 0 && (
          <Row label={t("impersonate.card.units")}>
            <ul className="m-0 list-none p-0">
              {p.units.map((u) => (
                <li key={u.name}>
                  {u.name}
                  {u.role !== "member" && (
                    <span className="text-muted"> · {t(`impersonate.unit.${u.role}` as const)}</span>
                  )}
                </li>
              ))}
            </ul>
          </Row>
        )}
      </dl>
    </div>
  );
}
