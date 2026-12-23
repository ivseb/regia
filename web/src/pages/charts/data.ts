// I grafici salvati: quelli della persona e quelli condivisi con lei, come le viste delle liste.
import { useQuery } from "@tanstack/react-query";
import { viewsApi } from "../../views/viewsApi";

/** La pagina con cui i grafici stanno tra le viste salvate. */
export const CHARTS_PAGE = "charts";

export const useSavedCharts = (enabled = true) =>
  useQuery({
    queryKey: ["views", CHARTS_PAGE],
    queryFn: () => viewsApi.list(CHARTS_PAGE),
    enabled,
    select: (d) => d.items.filter((v) => v.kind === "report"),
  });
