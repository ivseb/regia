// Separazione dei compiti sui ruoli (internal/platform/separation): la regola dell'organizzazione e, per ogni
// ruolo, con quali altri non dovrebbe stare sulla stessa persona; e se chi apre una richiesta può approvarla. Si legge e si cambia dove si vedono i ruoli.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AdminRole } from "../../api/adminApi";
import { separationApi, type SeparationMode } from "../../api/separationApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

const KEY = ["role-separation"];

/** L'interruttore dell'organizzazione: avviso o blocco. */
export function SeparationRule() {
  const t = useT();
  const qc = useQueryClient();
  const sep = useQuery({ queryKey: KEY, queryFn: separationApi.get });
  const save = useMutation({
    mutationFn: (mode: SeparationMode) => separationApi.setMode(mode),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  });
  if (!sep.data) return null;
  return (
    <fieldset
      className="m-0 mx-4 mt-3 flex max-w-3xl flex-col gap-1.5 border-0 p-0 text-[13px] md:mx-7"
      data-testid="regola-separazione"
    >
      <legend className="label mb-1 p-0">{t("separation.mode.title")}</legend>
      <p className="m-0 text-muted">{t("separation.mode.help")}</p>
      <span className="text-muted">{t("separation.mode.label")}</span>
      {(["warn", "block"] as const).map((m) => (
        <label key={m} className="flex min-h-11 items-center gap-2">
          <input
            type="radio"
            name="separation-mode"
            checked={sep.data.mode === m}
            disabled={save.isPending}
            onChange={() => save.mutate(m)}
          />
          {t(`separation.mode.${m}`)}
        </label>
      ))}
      <ErrorNote error={save.error} />
    </fieldset>
  );
}

/** Se chi apre una richiesta può esserne lo sponsor e approvarla: di partenza no. */
export function OpenerRule() {
  const t = useT();
  const qc = useQueryClient();
  const sep = useQuery({ queryKey: KEY, queryFn: separationApi.get });
  const save = useMutation({
    mutationFn: separationApi.setOpenerMaySign,
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  });
  if (!sep.data) return null;
  return (
    <fieldset
      className="m-0 mx-4 mt-4 flex max-w-3xl flex-col gap-1.5 border-0 p-0 text-[13px] md:mx-7"
      data-testid="opener-rule"
    >
      <legend className="label mb-1 p-0">{t("separation.opener.title")}</legend>
      <p className="m-0 text-muted">{t("separation.opener.help")}</p>
      <label className="flex min-h-11 items-center gap-2">
        <input
          type="checkbox"
          checked={sep.data.opener_may_sign}
          disabled={save.isPending}
          onChange={(e) => save.mutate(e.target.checked)}
        />
        {t("separation.opener.allow")}
      </label>
      <ErrorNote error={save.error} />
    </fieldset>
  );
}

/** «Incompatibile con»: i ruoli che non dovrebbero stare sulla stessa persona insieme a questo. */
export function RoleIncompatibility({ role, roles }: { role: AdminRole; roles: AdminRole[] }) {
  const t = useT();
  const qc = useQueryClient();
  const sep = useQuery({ queryKey: KEY, queryFn: separationApi.get });
  const current = (sep.data?.pairs ?? []).flatMap(([a, b]) => (a === role.id ? [b] : b === role.id ? [a] : []));
  // Finché non si cambia nulla, o se si passa a un altro ruolo, si mostra l'elenco salvato.
  const [edited, setEdited] = useState<{ role: string; ids: string[] } | null>(null);
  const chosen = edited?.role === role.id ? edited.ids : current;
  const setChosen = (ids: string[] | null) => setEdited(ids && { role: role.id, ids });
  const save = useMutation({
    mutationFn: () => separationApi.setIncompatible(role.id, chosen),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: KEY });
      setChosen(null);
    },
  });
  const others = roles.filter((r) => r.id !== role.id && !r.admin);
  if (!sep.data || others.length === 0) return null;
  const dirty = [...chosen].sort().join(",") !== [...current].sort().join(",");
  return (
    <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0" data-testid="ruoli-incompatibili">
      <legend className="label mb-1 p-0">{t("separation.role.title")}</legend>
      <p className="m-0 text-[12.5px] text-muted">{t("separation.role.help")}</p>
      {others.map((r) => (
        <label key={r.id} className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={chosen.includes(r.id)}
            onChange={(e) => setChosen(e.target.checked ? [...chosen, r.id] : chosen.filter((x) => x !== r.id))}
          />
          {r.name}
        </label>
      ))}
      <ErrorNote error={save.error} />
      <div>
        <button type="button" className="btn" disabled={!dirty || save.isPending} onClick={() => save.mutate()}>
          {t("separation.role.save")}
        </button>
        {save.isSuccess && !dirty && (
          <span className="ml-3 text-[12.5px] text-muted">{t("separation.role.saved")}</span>
        )}
      </div>
    </fieldset>
  );
}
