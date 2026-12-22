import { bindScopeMember, observeScope } from "./lib/scopeContext";
import { QueryClient } from "@tanstack/react-query";
import { readMe } from "./api/authApi";
import { followServerAppearance } from "./appearance";
import { followServerLanguage } from "./i18n/core";

export const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 10_000, retry: false, refetchOnWindowFocus: false } },
});

// Il filtro cambia anche gli elenchi condivisi e le ricerche già aperte.
observeScope(() => {
  void queryClient.resetQueries({
    predicate: (q) => !["me", "org", "areas", "admin-groups"].includes(String(q.queryKey[0])),
  });
});

export const sessionQuery = { queryKey: ["me"], queryFn: readMe };

// Il profilo ["me", "profilo"] è una query distinta e non contiene le preferenze.
queryClient.getQueryCache().subscribe((e) => {
  if (e.type !== "updated" || e.action.type !== "success") return;
  const key = e.query.queryKey;
  if (key.length !== 1 || key[0] !== "me") return;
  bindScopeMember((e.query.state.data as Awaited<ReturnType<typeof readMe>>)?.active_tenant?.member_id ?? "");
  followServerAppearance(e.query.state.data);
  followServerLanguage(e.query.state.data);
});
