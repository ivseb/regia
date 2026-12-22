import type { MfaSetup } from "../../api/authApi";
import { CopyBox } from "../../components/CopyBox";
import { useT } from "../../i18n/react";

export function QR({ setup }: { setup: MfaSetup }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
      <img
        src={`data:image/svg+xml;charset=utf-8,${encodeURIComponent(setup.qr_svg)}`}
        alt={t("auth.mfa.qrAlt")}
        width={196}
        height={196}
        className="shrink-0 border border-hair"
      />
      <div className="flex min-w-0 flex-col gap-1.5">
        <span>{t("auth.mfa.qrText")}</span>
        <code className="block select-all break-all font-mono text-[14px] tracking-wide">{setup.secret}</code>
        <span className="text-[12px] text-muted">{t("auth.mfa.qrType")}</span>
      </div>
    </div>
  );
}

export function CodeField({
  value,
  onChange,
  recovery,
  autoFocus,
}: {
  value: string;
  onChange: (v: string) => void;
  recovery?: boolean;
  autoFocus?: boolean;
}) {
  const t = useT();
  return (
    <label className="flex flex-col gap-1.5">
      <span className="label">{recovery ? t("auth.mfa.codeRecovery") : t("auth.mfa.codeDigits")}</span>
      <input
        className="field font-mono text-[16px] tracking-widest sm:max-w-[220px]"
        required
        autoFocus={autoFocus}
        autoComplete="one-time-code"
        inputMode={recovery ? "text" : "numeric"}
        maxLength={recovery ? 14 : 7}
        placeholder={recovery ? "xxxxx-xxxxx" : "123456"}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </label>
  );
}

export function RecoveryCodes({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  const t = useT();
  return (
    <CopyBox
      title={t("auth.mfa.recoveryTitle")}
      value={codes.join("\n")}
      note={t("auth.mfa.recoveryNote")}
      onDone={onDone}
    />
  );
}
