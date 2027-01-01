import { useQuery } from "@tanstack/react-query";
import { aiApi } from "../../api/aiApi";

/** Il racconto si offre solo se la funzione è accesa e si può usare davvero. */
export function useGuidedAssistant(tenant?: string) {
  const status = useQuery({ queryKey: ["ai-status", tenant], queryFn: aiApi.status, staleTime: 0, retry: false });
  const online = !!status.data?.enabled && !!status.data.features?.drafts && !status.isError;
  const blocked = status.data?.budget?.state === "blocked";
  const paused = !!status.data?.billing_paused?.drafts;
  return { status, online, blocked, paused, talks: online && !blocked && !paused, local: !!status.data?.local };
}
