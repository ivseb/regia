// Archiviare un team (verifica di usabilità, F20): i doppioni dell'import e i team sciolti escono
// da elenchi, board e capacità; ore e assegnazioni restano. internal/api/team_archivio.go.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../api";
import { ErrorNote } from "../ui";
import { tr } from "../i18n/core";

const q = encodeURIComponent;
const archive = (id: string, archived: boolean) => call<void>("POST", `/teams/${q(id)}/archive`, { archived });

function useRefresh() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["tempo", "teams"] });
    qc.invalidateQueries({ queryKey: ["teams"] });
    qc.invalidateQueries({ queryKey: ["teams-archived"] });
    qc.invalidateQueries({ queryKey: ["work", "spaces"] });
  };
}

/** «Archivia il team», con conferma. */
export function ArchiviaTeam({ id, name }: { id: string; name: string }) {
  const refresh = useRefresh();
  const [confirm, setConfirm] = useState(false);
  const m = useMutation({ mutationFn: () => archive(id, true), onSuccess: refresh });
  return (
    <div className="flex flex-col gap-1 text-[12.5px]">
      {confirm ? (
        <span className="flex flex-wrap items-center gap-2">
          <span>{tr("usabilita.b4.team.conferma", { name })}</span>
          <button className="btn btn-danger py-1" disabled={m.isPending} onClick={() => m.mutate()}>
            {tr("usabilita.b4.team.archivia")}
          </button>
          <button className="btn py-1" onClick={() => setConfirm(false)}>
            {tr("governance.compliance.annulla")}
          </button>
        </span>
      ) : (
        <button className="self-start text-[12px] text-muted underline hover:text-fg" onClick={() => setConfirm(true)}>
          {tr("usabilita.b4.team.archivia")}
        </button>
      )}
      <ErrorNote error={m.error} />
    </div>
  );
}

/** I team archiviati, da ripristinare. Niente se non ce ne sono. */
export function TeamArchiviati() {
  const refresh = useRefresh();
  const list = useQuery({
    queryKey: ["teams-archived"],
    queryFn: () => call<{ items: { id: string; name: string }[] }>("GET", "/teams/archived"),
  });
  const m = useMutation({ mutationFn: (id: string) => archive(id, false), onSuccess: refresh });
  const items = list.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <details data-testid="team-archiviati">
      <summary className="cursor-pointer text-[12.5px] text-muted">
        {tr("usabilita.b4.team.archiviati", { count: items.length })}
      </summary>
      <ul className="m-0 mt-1 flex list-none flex-col p-0">
        {items.map((x) => (
          <li key={x.id} className="flex items-baseline gap-3 border-b border-hair py-1.5 text-[13px]">
            <span className="min-w-0 flex-1">{x.name}</span>
            <button className="text-[12.5px] text-accent" disabled={m.isPending} onClick={() => m.mutate(x.id)}>
              {tr("usabilita.b4.team.ripristina")}
            </button>
          </li>
        ))}
      </ul>
      <ErrorNote error={m.error} />
    </details>
  );
}
