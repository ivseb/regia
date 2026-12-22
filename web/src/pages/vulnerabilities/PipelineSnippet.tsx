// «Il pezzo da incollare nella tua pipeline»: per il sistema di CI scelto, il minimo che lancia
// `regia-ci scan` (SBOM e vulnerabilità), coerente con gli esempi di ci/ nel repository. L'indirizzo
// di Regia è già quello della pagina; il token non compare mai: solo il riferimento al segreto.
import { useEffect, useRef, useState } from "react";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";

type Sistema = "github" | "gitea" | "gitlab" | "jenkins" | "azure" | "bitbucket" | "circleci" | "altro" | "curl";

const CHIAVE = "regia.pipeline.sistema";
const DOCS_PIPELINE = "https://ivseb.github.io/regia/documentazione/integrazione-pipeline/";

// Nomi di prodotto (gli ultimi due si traducono).
const SISTEMI: { k: Sistema; nome: string | null }[] = [
  { k: "github", nome: "GitHub Actions" }, // i18n-ok: nomi di prodotto
  { k: "gitea", nome: "Gitea Actions" }, // i18n-ok: nomi di prodotto
  { k: "gitlab", nome: "GitLab CI" }, // i18n-ok: nomi di prodotto
  { k: "jenkins", nome: "Jenkins" }, // i18n-ok: nomi di prodotto
  { k: "azure", nome: "Azure DevOps" }, // i18n-ok: nomi di prodotto
  { k: "bitbucket", nome: "Bitbucket Pipelines" }, // i18n-ok: nomi di prodotto
  { k: "circleci", nome: "CircleCI" }, // i18n-ok: nomi di prodotto
  { k: "altro", nome: null },
  { k: "curl", nome: null },
];

const PROVATI: Sistema[] = ["github", "gitea"];

/** Il sistema predefinito: quello scelto in passato, altrimenti quello del connettore, altrimenti GitHub. */
function iniziale(kind: string): Sistema {
  try {
    const s = window.localStorage.getItem(CHIAVE);
    if (SISTEMI.some((x) => x.k === s)) return s as Sistema;
  } catch {
    /* localStorage non disponibile: si usa il predefinito */
  }
  return kind === "gitea" || kind === "gitlab" ? kind : "github";
}

// Esempio per curl e jq (comandi, non testo dell'interfaccia).
const ESEMPIO_CURL = `grype "$IMAGE" -o json > grype.json
jq -n --slurpfile r grype.json --arg s "$SERVICE" --arg v "$VERSION" \\
  '{format:"regia.devsecops/v1", service:{name:$s}, version:$v, scanner:"grype",
    scanned_at:(now|todate), report:$r[0]}' \\
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/vuln-reports" \\
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-`; // i18n-ok: comandi

/** Il pezzo del sistema, con l'indirizzo di Regia e (se noto) il nome del servizio. */
export function piece(k: Sistema, url: string, servizio: string): string {
  switch (k) {
    case "github": // i18n-ok: comandi
      return `- uses: actions/checkout@v4
- name: Regia, analisi
  uses: ivseb/regia/ci/github@main
  with:
    comando: scan --dir .
    regia-url: ${url}
    regia-token: \${{ secrets.REGIA_TOKEN }}${servizio ? `\n    service: ${servizio}` : ""}`;
    case "gitea": // i18n-ok: comandi
      return `- uses: actions/checkout@v4
- name: Installa regia-ci
  run: |
    id=$(docker create ghcr.io/ivseb/regia-ci:latest) && mkdir -p "$RUNNER_TEMP/regia-ci"
    docker cp "$id:/usr/local/bin/." "$RUNNER_TEMP/regia-ci/" && docker rm "$id" >/dev/null
    echo "$RUNNER_TEMP/regia-ci" >> "$GITHUB_PATH"
- name: Regia, analisi
  env:
    REGIA_URL: ${url}
    REGIA_TOKEN: \${{ secrets.REGIA_TOKEN }}
${servizio ? `    REGIA_SERVICE: ${servizio}\n` : ""}  run: regia-ci scan --dir .`;
    case "gitlab": // i18n-ok: comandi
      return `include:
  - remote: https://raw.githubusercontent.com/ivseb/regia/main/ci/gitlab/regia.gitlab-ci.yml

regia-analisi:
  extends: .regia-scan
  variables:
    REGIA_URL: ${url}
${servizio ? `    REGIA_SERVICE: ${servizio}\n` : ""}    # il token sta nella variabile mascherata REGIA_TOKEN (Settings > CI/CD > Variables)`;
    case "jenkins": // i18n-ok: comandi
      return `@Library('regia') _

pipeline {
    agent any
    environment {
        REGIA_URL = '${url}'
${servizio ? `        REGIA_SERVICE = '${servizio}'\n` : ""}    }
    stages {
        stage('Regia, analisi') {
            steps {
                // credenziale «Secret text» con id regia-token
                regia('scan --dir .')
            }
        }
    }
}`;
    case "azure": // i18n-ok: comandi
      return `variables:
  REGIA_URL: ${url}
${servizio ? `  REGIA_SERVICE: ${servizio}\n` : ""}  # il token sta nella variabile segreta REGIA_TOKEN della pipeline

steps:
  - template: regia.yml   # ci/azure-devops/regia.yml di Regia, copiato nel repository
    parameters:
      nome: Regia, analisi
      comando: scan --dir .`;
    case "bitbucket": // i18n-ok: comandi
      return `# REGIA_URL${servizio ? ", REGIA_SERVICE" : ""} e REGIA_TOKEN (protetta): variabili del repository o dell'area di lavoro
- step:
    name: Regia, analisi
    image: ghcr.io/ivseb/regia-ci:latest
    script:
${servizio ? `      - export REGIA_SERVICE=${servizio}\n` : ""}      - export REGIA_URL=${url}
      - regia-ci scan --dir .`;
    case "circleci": // i18n-ok: comandi
      return `analisi:
  docker:
    - image: ghcr.io/ivseb/regia-ci:latest
  environment:
    REGIA_URL: ${url}
${servizio ? `    REGIA_SERVICE: ${servizio}\n` : ""}  # il token sta nella variabile d'ambiente REGIA_TOKEN del progetto
  steps:
    - checkout
    - run: regia-ci scan --dir .`;
    case "altro": // i18n-ok: comandi
      return `# il token sta nel segreto REGIA_TOKEN del tuo sistema di CI
export REGIA_URL=${url}
${servizio ? `export REGIA_SERVICE=${servizio}\n` : ""}ci/others/regia.sh scan --dir .   # lo script sta in ci/others/ nel repository di Regia`;
    case "curl":
      return ESEMPIO_CURL;
  }
}

/** La scelta del sistema, il pezzo e il pulsante «Copia». */
export function PipelineSnippet({ kind, servizio }: { kind: string; servizio: string }) {
  const [k, setK] = useState<Sistema>(() => iniziale(kind));
  const [copied, setCopied] = useState(false);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  const url = window.location.origin;
  const codice = piece(k, url, servizio);
  const nome = (s: { k: Sistema; nome: string | null }) =>
    s.nome ?? tr(s.k === "altro" ? "prepare.piece.sistema.altro" : "prepare.piece.sistema.curl");
  const chosen = SISTEMI.find((s) => s.k === k)!;
  const cambia = (v: Sistema) => {
    setK(v);
    try {
      window.localStorage.setItem(CHIAVE, v);
    } catch {
      /* si ricorda solo in questa pagina */
    }
  };
  const duplicate = () => {
    void navigator.clipboard?.writeText(codice).then(() => {
      setCopied(true);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 2000);
    });
  };
  return (
    <div className="flex flex-col gap-2" data-testid="pezzo-pipeline">
      <p className="m-0 font-semibold">{tr("prepare.piece.titolo")}</p>
      <p className="m-0 text-muted">{tr("prepare.piece.intro")}</p>
      <div className="flex flex-wrap items-end gap-x-3 gap-y-2">
        <label className="flex min-w-[220px] flex-col gap-1">
          <span className="label text-muted">{tr("prepare.piece.sistema")}</span>
          <Select
            className="field min-h-11 py-1.5"
            value={k}
            onChange={(e) => cambia(e.target.value as Sistema)}
            data-testid="pezzo-sistema"
          >
            {SISTEMI.map((s) => (
              <option key={s.k} value={s.k}>
                {nome(s)}
              </option>
            ))}
          </Select>
        </label>
        <button type="button" className="btn min-h-11" onClick={duplicate} data-testid="pezzo-copia">
          {tr("prepare.piece.copy")}
        </button>
        <span role="status" aria-live="polite" className="text-[12.5px] text-muted">
          {copied ? tr("prepare.piece.copiato") : ""}
        </span>
      </div>
      <pre
        className="m-0 max-w-full overflow-x-auto border border-hair px-2 py-1.5 font-mono text-[11.5px]"
        tabIndex={0}
        data-testid="pezzo-codice"
      >
        {codice}
      </pre>
      {!PROVATI.includes(k) && k !== "curl" && (
        <p className="m-0 text-muted">{tr("prepare.piece.not_tested", { sistema: nome(chosen) })}</p>
      )}
      <p className="m-0 text-muted">{tr("prepare.piece.token")}</p>
      <p className="m-0">
        <a href={DOCS_PIPELINE} target="_blank" rel="noreferrer noopener" className="text-accent underline">
          {tr("prepare.piece.guida")}
        </a>
      </p>
    </div>
  );
}
