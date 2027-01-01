// «Chi può farlo» (internal/api/responsibilities/who_does_what.go): per chi si trova davanti un'azione che non può fare,
// al posto di un pulsante che manca o di un elenco vuoto. Dice quale ruolo serve, chi fa l'azione oggi
// (a chi chiederla) e chi concede il ruolo; se nessuno ce l'ha, lo dice.
import { useT } from "../i18n/react";
import { grantorsText } from "../lib/chiConcede";
import { namesText, useWhoCan } from "../lib/whoDoesWhat";

export function WhoCanDoIt({ perm, what, className = "" }: { perm: string; what?: string; className?: string }) {
  const t = useT();
  const q = useWhoCan(perm);
  if (!q.data) return null;
  const d = q.data;
  const role = d.roles.length > 0 ? d.roles.map((r) => `«${r}»`).join(` ${t("whoDoesWhat.or")} `) : "";
  const grantors = grantorsText(d.grantors);
  return (
    <p
      role="note"
      className={`m-0 flex max-w-3xl flex-col gap-0.5 border-l-2 border-flag pl-3 text-[13px] ${className}`}
      data-testid={`chi-puo-${perm}`}
    >
      <span>
        {what ? `${what} ` : ""}
        {role ? t("whoDoesWhat.who.role", { role }) : t("whoDoesWhat.who.noRole")}
      </span>
      <span className="text-muted">
        {d.holders.length > 0
          ? t("whoDoesWhat.who.holders", { names: namesText(d.holders, d.more), grantors })
          : t("whoDoesWhat.who.nobody", { grantors })}
      </span>
    </p>
  );
}
