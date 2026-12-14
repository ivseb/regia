import { QueryClient } from "@tanstack/react-query";
import { readMe } from "./authApi";
import { followServerAppearance } from "./appearance";
import { followServerLanguage } from "./i18n/core";

export const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 10_000, retry: false, refetchOnWindowFocus: false } },
});

export const sessionQuery = { queryKey: ["me"], queryFn: readMe };

// Il profilo ["me", "profilo"] è una query distinta e non contiene le preferenze.
queryClient.getQueryCache().subscribe((e) => {
  if (e.type !== "updated" || e.action.type !== "success") return;
  const key = e.query.queryKey;
  if (key.length !== 1 || key[0] !== "me") return;
  followServerAppearance(e.query.state.data);
  followServerLanguage(e.query.state.data);
});
