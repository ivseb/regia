// Come si ricorda nel browser l'origine scelta («» = tutte): «all» è una scelta, l'assenza è «mai scelto».
type Source = "internal" | "third_party";

export const writeSource = (o: "" | Source): string => o || "all";

export const readSource = (saved: string | null, fallback: "" | Source): "" | Source =>
  saved === "all" ? "" : saved === "internal" || saved === "third_party" ? saved : fallback;
