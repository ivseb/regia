// Referente di un team: il passo «Spazi» di «Inizia da qui» conta i team senza
// referente e porta qui; prima la persona si sceglieva solo alla creazione del team.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { EntitySelect } from "../../components/select";
import { useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { TeamView } from "../../api/tempoApi";

export function TeamContact({ team }: { team: TeamView }) {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const can = perms.includes("*") || perms.includes("architecture.write") || perms.includes("tenant.admin");
  const [lead, setLead] = useState(team.lead_id ?? "");
  const [name, setName] = useState(team.name);
  const refresh = () => {
    for (const k of [["tempo", "teams"], ["teams"], ["work", "spaces"], ["avvio"]])
      qc.invalidateQueries({ queryKey: k });
  };
  const save = useMutation({
    mutationFn: (id: string) => api.updateTeam(team.id, team.name, id || undefined),
    onSuccess: refresh,
  });
  // Il nome si cambia con «Rinomina»: il referente resta quello scelto.
  const rename = useMutation({
    mutationFn: () => api.updateTeam(team.id, name.trim(), lead || undefined),
    onSuccess: refresh,
  });
  if (!can)
    return team.lead ? (
      <p className="m-0 text-[13px] text-muted">{t("work.referente.di", { name: team.lead })}</p>
    ) : null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px]" data-testid={`team-referente-${team.id}`}>
      <span className="label text-muted">{t("work.referente.label")}</span>
      <EntitySelect
        kind="member"
        noneLabel={t("work.referente.nessuno")}
        className="field"
        value={lead}
        onChange={(v) => {
          setLead(v);
          save.mutate(v);
        }}
      />
      <ErrorNote error={save.error} />
      <form
        className="flex flex-wrap items-center gap-x-3 gap-y-1"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim() && name.trim() !== team.name) rename.mutate();
        }}
      >
        <label className="flex items-center gap-2">
          <span className="label text-muted">{t("work.referente.nome")}</span>
          <input
            className="field"
            required
            maxLength={120}
            value={name}
            onChange={(e) => setName(e.target.value)}
            data-testid={`team-nome-${team.id}`}
          />
        </label>
        <button className="btn touch-44" disabled={rename.isPending || !name.trim() || name.trim() === team.name}>
          {t("work.referente.rename")}
        </button>
        <ErrorNote error={rename.error} />
      </form>
    </div>
  );
}
