// «E se c'è un errore?»: un dato bloccato si cambia riportando indietro l'elemento, che si riapprova, oppure
// sul posto con il motivo, e in quel caso chi può farlo.
import { useState } from "react";
import { tr } from "../../i18n/core.ts";
import { useT } from "../../i18n/react";
import { listed, ownRoles, type Panel } from "./context";
import { Options, TextButton } from "./parts";

const roleOf = (p: Panel, key: string) => p.meta.roles.find((r) => r.key === key)?.name ?? key;

/** La scelta in vigore, in una riga. */
export function fixText(p: Panel, id: string): string {
  const by = p.s.corrections[id] ?? [];
  return by.length
    ? tr("elementPanel.fix.inPlaceBy", { who: listed(by.map((k) => roleOf(p, k))) })
    : tr("elementPanel.fix.goBackShort");
}

/** Chi si propone per primo: i responsabili dell'elemento, o un ruolo che il suo processo già nomina. */
function firstRoles(p: Panel, own: Set<string>): string[] {
  const known = (k: string) => p.meta.roles.some((r) => r.key === k);
  const first = p.responsible.filter(known);
  if (first.length) return first;
  const one = p.meta.roles.find((r) => own.has(r.key.toLowerCase())) ?? p.meta.roles[0];
  return one ? [one.key] : [];
}

export function FixChoice({ p, id, name }: { p: Panel; id: string; name: string }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const by = p.s.corrections[id] ?? [];
  const own = ownRoles(p.meta, p.s.def);
  const set = (roles: string[]) => p.edit((s) => (s.corrections[id] = roles));
  const near = p.meta.roles.filter(
    (r) => all || by.includes(r.key) || p.responsible.includes(r.key) || own.has(r.key.toLowerCase()),
  );
  return (
    <div data-testid="se-sbagliato">
      <Options
        ask={t("elementPanel.fix.ask", { name })}
        stacked
        options={[
          {
            id: "back",
            name: t("elementPanel.fix.goBack"),
            note: t("elementPanel.fix.goBackNote"),
            on: !by.length,
            pick: () => set([]),
          },
          {
            id: "here",
            name: t("elementPanel.fix.inPlace"),
            note: t("elementPanel.fix.inPlaceNote"),
            on: by.length > 0,
            pick: () => by.length || set(firstRoles(p, own)),
          },
        ]}
      />
      {by.length > 0 && (
        <Options
          ask={t("elementPanel.fix.who")}
          many
          options={near.map((r) => ({
            id: r.key,
            name: r.name,
            on: by.includes(r.key),
            // Almeno uno resta: senza nessuno la scelta sarebbe un'altra, e si fa qui sopra.
            pick: () => {
              const next = by.includes(r.key) ? by.filter((k) => k !== r.key) : [...by, r.key];
              if (next.length) set(next);
            },
          }))}
        >
          <p className="m-0 text-[13px] text-muted">{t("elementPanel.fix.adminNote")}</p>
          {near.length < p.meta.roles.length && (
            <TextButton onClick={() => setAll(true)}>{t("elementPanel.allRoles")}</TextButton>
          )}
        </Options>
      )}
    </div>
  );
}
