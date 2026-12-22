// «Ricevilo ogni mese»: il primo del mese arriva un avviso che riapre il report con questi filtri.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { filterQuery, postureApi, type PostureSearch } from "./model";

export function Monthly({ search }: { search: PostureSearch }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["posture-monthly"], queryFn: postureApi.monthly });
  const set = useMutation({
    mutationFn: (on: boolean) => postureApi.setMonthly(on, on ? filterQuery(search) : ""),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["posture-monthly"] }),
  });
  if (!q.data) return null;
  return (
    <>
      {q.data.on && <span className="text-muted">{t("posture.rep.monthlyOn")}</span>}
      <button type="button" className="btn btn-quiet" disabled={set.isPending} onClick={() => set.mutate(!q.data.on)}>
        {t(q.data.on ? "posture.rep.monthlyStop" : "posture.rep.monthly")}
      </button>
      <ErrorNote error={set.error} />
    </>
  );
}
