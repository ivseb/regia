// Archiviare un team: i doppioni dell'import e i team sciolti escono
// da elenchi, board e capacità; ore e assegnazioni restano. internal/api/team_archive.go.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, call, q } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { ErrorNote } from "../../components/ui";
import { tr } from "../../i18n/core";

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

/** «Archivia il team», con conferma. Un team proprietario di applicazioni il server lo rifiuta: lo si dice al posto del pulsante. */
export function ArchiveTeam({ id, name }: { id: string; name: string }) {
  const refresh = useRefresh();
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams });
  const m = useMutation({ mutationFn: () => archive(id, true), onSuccess: refresh });
  const owned = teams.data?.items.find((x) => x.id === id)?.applications ?? 0;
  if (owned > 0)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="team-archivia-no">
        {tr("governance.teamArchive.owns", { count: owned })}
      </p>
    );
  return (
    <div className="flex flex-col items-start gap-1 text-[12.5px]">
      <ConfirmStep
        link
        danger
        className="text-[12px]"
        label={tr("governance.teamArchive.archive")}
        question={tr("governance.teamArchive.conferma", { name })}
        confirmLabel={tr("governance.teamArchive.archive")}
        disabled={m.isPending || teams.isPending}
        onConfirm={() => m.mutate()}
        testId="team-archivia"
      />
      <ErrorNote error={m.error} />
    </div>
  );
}

/** I team archiviati, da ripristinare. Niente se non ce ne sono. */
export function ArchivedTeams() {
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
        {tr("governance.teamArchive.archived_pl", { count: items.length })}
      </summary>
      <ul className="m-0 mt-1 flex list-none flex-col p-0">
        {items.map((x) => (
          <li key={x.id} className="flex items-baseline gap-3 border-b border-hair py-1.5 text-[13px]">
            <span className="min-w-0 flex-1">{x.name}</span>
            <button className="text-[12.5px] text-accent" disabled={m.isPending} onClick={() => m.mutate(x.id)}>
              {tr("governance.teamArchive.ripristina")}
            </button>
          </li>
        ))}
      </ul>
      <ErrorNote error={m.error} />
    </details>
  );
}
