import { Link } from "@tanstack/react-router";
import { EmptyState } from "../../components/emptyState";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { useHeaderScope } from "./ScopePicker";

// Con un perimetro scelto in testata, nessuno spazio vuol dire che il perimetro li nasconde, non che mancano:
// crearne uno dalla pagina dei team sarebbe il consiglio sbagliato.
export function SpacesEmptyState({ title, text, goTeams }: { title: string; text: string; goTeams: string }) {
  const t = useT();
  const { filter, select } = useHeaderScope(useMe().data?.active_tenant?.member_id ?? "");
  if (filter)
    return (
      <EmptyState
        title={t("programs.noSpacesInScope")}
        text={t("programs.noSpacesInScopeText")}
        action={
          <button type="button" className="btn" onClick={() => select("")}>
            {t("programs.showUnfiltered")}
          </button>
        }
      />
    );
  return (
    <EmptyState
      title={title}
      text={text}
      action={
        <Link to="/time/team" className="btn no-underline">
          {goTeams}
        </Link>
      }
    />
  );
}
