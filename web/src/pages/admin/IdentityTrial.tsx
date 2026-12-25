// La prova dell'accesso aziendale: chi amministra entra con il suo account e vede quali gruppi Regia riconosce. Se il
// campo impostato non è quello giusto, gli altri campi possibili si scelgono da un elenco, con i valori che contengono.
import { useQuery } from "@tanstack/react-query";
import { idpApi, type GroupsTest } from "../../api/adminApi";
import { ErrorNote, ago } from "../../components/ui";
import { useT } from "../../i18n/react";

export function IdentityTrial({
  claim,
  separator,
  onUse,
}: {
  claim: string;
  separator: string;
  onUse: (path: string, separator: string) => void;
}) {
  const t = useT();
  const last = useQuery({ queryKey: ["admin-idp", "test"], queryFn: idpApi.lastTest });
  const test = last.data?.test;
  return (
    <section
      className="flex flex-col gap-2 border border-hair p-3"
      aria-label={t("identity.trial.title")}
      data-testid="identity-trial"
    >
      <div className="flex flex-wrap items-baseline gap-3">
        <h3 className="m-0 text-[15px] font-bold">{t("identity.trial.title")}</h3>
        <a href="/api/v1/auth/oidc/test" className="btn ml-auto no-underline">
          {t(test ? "identity.trial.again" : "identity.trial.start")}
        </a>
      </div>
      <p className="m-0 text-[12.5px] text-muted">{t("identity.trial.help")}</p>
      {test && <Outcome test={test} claim={claim} separator={separator} onUse={onUse} />}
      <ErrorNote error={last.error} />
    </section>
  );
}

function Outcome({
  test,
  claim,
  separator,
  onUse,
}: {
  test: GroupsTest;
  claim: string;
  separator: string;
  onUse: (path: string, separator: string) => void;
}) {
  const t = useT();
  if (test.problem)
    return (
      <p className="m-0 border-l-2 border-danger pl-3" role="status">
        {t(`identity.trial.problem.${test.problem}`)}
      </p>
    );
  const good = test.status === "read" && test.groups.length > 0;
  const others = test.candidates.filter((c) => c.path !== test.claim || c.separator !== test.separator);
  return (
    <div className="flex flex-col gap-2" role="status">
      <span className="text-[12.5px] text-muted">
        {t("identity.trial.who", { account: test.account, when: ago(test.at) })}
      </span>
      <p className={`m-0 border-l-2 pl-3 ${good ? "border-ok" : "border-flag"}`}>
        {good
          ? t("identity.trial.recognised", { count: test.groups.length, names: test.groups.join(", ") })
          : t(`identity.trial.status.${test.status || "absent"}`, { claim: test.claim })}
      </p>
      {others.length > 0 && (
        <>
          <span className="label">{t(good ? "identity.trial.othersGood" : "identity.trial.others")}</span>
          <ul className="m-0 flex list-none flex-col p-0">
            {others.map((c) => (
              <li
                key={c.path + c.separator}
                className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2"
              >
                <span className="min-w-0 flex-1">
                  <code className="break-all font-mono text-[12.5px]">{c.path}</code>
                  <span className="block text-[12.5px] break-words text-muted">{c.values.join(", ")}</span>
                </span>
                {c.path === claim && c.separator === separator ? (
                  <span className="text-[12.5px] text-flag">{t("identity.trial.toSave")}</span>
                ) : (
                  <button
                    type="button"
                    className="btn py-1"
                    aria-label={t("identity.trial.useNamed", { claim: c.path })}
                    onClick={() => onUse(c.path, c.separator)}
                  >
                    {t("identity.trial.use")}
                  </button>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
