// Referente di un team (verifica Voltaria, G2): il passo «Spazi» di «Inizia da qui» conta i team senza
// referente e porta qui; prima la persona si sceglieva solo alla creazione del team.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { EntitySelect } from "../select";
import { useMe } from "../shell";
import { ErrorNote } from "../ui";
import { useT } from "../i18n/react";
import type { TeamView } from "../tempoApi";

export function TeamReferente({ team }: { team: TeamView }) {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const can = perms.includes("*") || perms.includes("architecture.write") || perms.includes("tenant.admin");
  const [lead, setLead] = useState(team.lead_id ?? "");
  const save = useMutation({
    mutationFn: (id: string) => api.updateTeam(team.id, team.name, id || undefined),
    onSuccess: () => {
      for (const k of [["tempo", "teams"], ["teams"], ["work", "spaces"], ["avvio"]]) qc.invalidateQueries({ queryKey: k });
    },
  });
  if (!can) return team.lead ? <p className="m-0 text-[13px] text-muted">{t("lavoro.referente.di", { name: team.lead })}</p> : null;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px]" data-testid={`team-referente-${team.id}`}>
      <span className="label text-muted">{t("lavoro.referente.label")}</span>
      <EntitySelect
        kind="member"
        noneLabel={t("lavoro.referente.nessuno")}
        className="field"
        value={lead}
        onChange={(v) => {
          setLead(v);
          save.mutate(v);
        }}
      />
      <ErrorNote error={save.error} />
    </div>
  );
}
