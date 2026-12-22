import { useState, type ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { call } from "../../http";
import { ErrorNote } from "../../components/ErrorNote";
import { useT, useLang } from "../../i18n/react";
import { Logo } from "../../components/brand";
import { Select } from "../../components/select";
import { LANGUAGES } from "../../i18n/languages";

export default function InitialSetup({ picker, ssoOnly }: { picker: ReactNode; ssoOnly: boolean }) {
  const t = useT();
  const [language, setLanguage] = useState(useLang());
  const [slug, setSlug] = useState("");
  const [edited, setEdited] = useState(false);
  const [mismatch, setMismatch] = useState(false);
  const create = useMutation({
    mutationFn: (form: HTMLFormElement) => {
      const fields = Object.fromEntries(new FormData(form));
      delete fields.confirm;
      return call<void>("POST", "/auth/setup", { ...fields, language });
    },
    onSuccess: () => window.location.replace("/settings/setup?tab=guide"),
  });
  return (
    <main className="mx-auto max-w-[660px] px-5 py-8">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="flex items-center gap-2 font-bold">
          <Logo />
          Regia
        </span>
        {picker}
      </div>
      <h1 className="mt-6 border-b-2 border-rule pb-3 text-2xl font-bold">{t("auth.setup.title")}</h1>
      <form
        className="mt-5 grid gap-4 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          const f = e.currentTarget;
          const data = new FormData(f);
          const wrong = data.get("password") !== data.get("confirm");
          setMismatch(wrong);
          if (!wrong && !create.isPending) create.mutate(f);
        }}
      >
        <p className="sm:col-span-2">{t("auth.setup.intro")}</p>
        <label className="grid gap-1 sm:col-span-2">
          {t("auth.setup.code")}
          <input className="field" name="code" type="password" autoComplete="one-time-code" required />
        </label>
        <label className="grid gap-1">
          {t("auth.setup.name")}
          <input
            className="field"
            name="name"
            required
            maxLength={120}
            onChange={(e) => {
              if (!edited)
                setSlug(
                  e.target.value
                    .normalize("NFD")
                    .replace(/[\u0300-\u036f]/g, "")
                    .toLowerCase()
                    .replace(/[^a-z0-9]+/g, "-")
                    .slice(0, 63)
                    .replace(/^-|-$/g, ""),
                );
            }}
          />
        </label>
        <label className="grid gap-1">
          {t("auth.setup.slug")}
          <input
            className="field"
            name="slug"
            pattern="[a-z0-9](?:[a-z0-9]|-){1,62}"
            required
            value={slug}
            onChange={(e) => {
              setEdited(true);
              setSlug(e.target.value);
            }}
          />
        </label>
        <label className="grid gap-1">
          {t("auth.setup.language")}
          <Select value={language} onChange={(e) => setLanguage(e.target.value as typeof language)}>
            {LANGUAGES.map((l) => (
              <option key={l.key} value={l.key}>
                {l.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="grid gap-1">
          {t("auth.setup.currency")}
          <input className="field" name="currency" defaultValue="EUR" required pattern="[A-Z]{3}" maxLength={3} />
        </label>
        <p className="border-t border-hair pt-4 sm:col-span-2">
          {t("auth.setup.admin")} {ssoOnly && t("auth.setup.sso")}
        </p>
        <label className="grid gap-1 sm:col-span-2">
          {t("auth.login.email")}
          <input className="field" type="email" name="email" autoComplete="username" required />
        </label>
        {(["password", "confirm"] as const).map((key) => (
          <label key={key} className="grid gap-1">
            {t(`auth.setup.${key}`)}
            <input className="field" name={key} type="password" autoComplete="new-password" minLength={12} required />
          </label>
        ))}
        <div className="grid gap-3 sm:col-span-2">
          {mismatch && (
            <p role="alert" className="text-danger">
              {t("auth.setup.mismatch")}
            </p>
          )}
          <ErrorNote error={create.error} />
          <button className="btn btn-primary justify-center" disabled={create.isPending}>
            {t("auth.setup.submit")}
          </button>
        </div>
      </form>
    </main>
  );
}
