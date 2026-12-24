// Le righe da incollare in una pipeline, per ogni sistema di CI: il minimo che lancia regia-ci, coerente con gli esempi
// di ci/ nel repository. La chiave non compare mai: solo il riferimento al segreto.

export type System = "github" | "gitea" | "gitlab" | "jenkins" | "azure" | "bitbucket" | "circleci" | "altro" | "curl";

const CHOICE = "regia.pipeline.sistema";
export const PIPELINE_DOCS = "https://ivseb.github.io/regia/documentazione/integrazione-pipeline/";

// Nomi di prodotto (gli ultimi due si traducono).
export const SYSTEMS: { k: System; name: string | null }[] = [
  { k: "github", name: "GitHub Actions" }, // i18n-ok: nomi di prodotto
  { k: "gitea", name: "Gitea Actions" }, // i18n-ok: nomi di prodotto
  { k: "gitlab", name: "GitLab CI" }, // i18n-ok: nomi di prodotto
  { k: "jenkins", name: "Jenkins" }, // i18n-ok: nomi di prodotto
  { k: "azure", name: "Azure DevOps" }, // i18n-ok: nomi di prodotto
  { k: "bitbucket", name: "Bitbucket Pipelines" }, // i18n-ok: nomi di prodotto
  { k: "circleci", name: "CircleCI" }, // i18n-ok: nomi di prodotto
  { k: "altro", name: null },
  { k: "curl", name: null },
];

export const TRIED: System[] = ["github", "gitea"];

/** Il sistema predefinito: quello scelto in passato, altrimenti quello del connettore, altrimenti GitHub. */
export function firstSystem(kind: string): System {
  try {
    const s = window.localStorage.getItem(CHOICE);
    if (SYSTEMS.some((x) => x.k === s)) return s as System;
  } catch {
    /* localStorage non disponibile: si usa il predefinito */
  }
  return kind === "gitea" || kind === "gitlab" ? kind : "github";
}

// Esempio per curl e jq (comandi, non testo dell'interfaccia).
const SCAN_CURL = `grype "$IMAGE" -o json > grype.json
jq -n --slurpfile r grype.json --arg s "$SERVICE" --arg v "$VERSION" \\
  '{format:"regia.devsecops/v1", service:{name:$s}, version:$v, scanner:"grype",
    scanned_at:(now|todate), report:$r[0]}' \\
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/vuln-reports" \\
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-`; // i18n-ok: comandi

/** Ricorda il sistema scelto per la volta dopo. */
export function rememberSystem(k: System) {
  try {
    window.localStorage.setItem(CHOICE, k);
  } catch {
    /* si ricorda solo in questa pagina */
  }
}

/** Le righe dell'analisi (componenti e vulnerabilità), con l'indirizzo di Regia e (se noto) il nome del servizio. */
export function piece(k: System, url: string, service: string): string {
  switch (k) {
    case "github": // i18n-ok: comandi
      return `- uses: actions/checkout@v4
- name: Regia, analisi
  uses: ivseb/regia/ci/github@main
  with:
    comando: scan --dir .
    regia-url: ${url}
    regia-token: \${{ secrets.REGIA_TOKEN }}${service ? `\n    service: ${service}` : ""}`;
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
${service ? `    REGIA_SERVICE: ${service}\n` : ""}  run: regia-ci scan --dir .`;
    case "gitlab": // i18n-ok: comandi
      return `include:
  - remote: https://raw.githubusercontent.com/ivseb/regia/main/ci/gitlab/regia.gitlab-ci.yml

regia-analisi:
  extends: .regia-scan
  variables:
    REGIA_URL: ${url}
${service ? `    REGIA_SERVICE: ${service}\n` : ""}    # il token sta nella variabile mascherata REGIA_TOKEN (Settings > CI/CD > Variables)`;
    case "jenkins": // i18n-ok: comandi
      return `@Library('regia') _

pipeline {
    agent any
    environment {
        REGIA_URL = '${url}'
${service ? `        REGIA_SERVICE = '${service}'\n` : ""}    }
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
${service ? `  REGIA_SERVICE: ${service}\n` : ""}  # il token sta nella variabile segreta REGIA_TOKEN della pipeline

steps:
  - template: regia.yml   # ci/azure-devops/regia.yml di Regia, copiato nel repository
    parameters:
      nome: Regia, analisi
      comando: scan --dir .`;
    case "bitbucket": // i18n-ok: comandi
      return `# REGIA_URL${service ? ", REGIA_SERVICE" : ""} e REGIA_TOKEN (protetta): variabili del repository o dell'area di lavoro
- step:
    name: Regia, analisi
    image: ghcr.io/ivseb/regia-ci:latest
    script:
${service ? `      - export REGIA_SERVICE=${service}\n` : ""}      - export REGIA_URL=${url}
      - regia-ci scan --dir .`;
    case "circleci": // i18n-ok: comandi
      return `analisi:
  docker:
    - image: ghcr.io/ivseb/regia-ci:latest
  environment:
    REGIA_URL: ${url}
${service ? `    REGIA_SERVICE: ${service}\n` : ""}  # il token sta nella variabile d'ambiente REGIA_TOKEN del progetto
  steps:
    - checkout
    - run: regia-ci scan --dir .`;
    case "altro": // i18n-ok: comandi
      return `# il token sta nel segreto REGIA_TOKEN del tuo sistema di CI
export REGIA_URL=${url}
${service ? `export REGIA_SERVICE=${service}\n` : ""}ci/others/regia.sh scan --dir .   # lo script sta in ci/others/ nel repository di Regia`;
    case "curl":
      return service
        ? `export REGIA_URL=${url}
export SERVICE=${service} VERSION=1.0.0   # la versione appena compilata
${SCAN_CURL}`
        : SCAN_CURL;
  }
}

/** Le righe che cercano segreti, configurazioni sbagliate ed errori nel codice; per curl non ci sono: serve l'immagine. */
export function analyzePiece(k: System, url: string, service: string): string {
  if (k === "curl") return "";
  return piece(k, url, service)
    .replaceAll("scan --dir .", "analyze --dir .") // i18n-ok: comandi
    .replaceAll("regia-ci:latest", "regia-ci:analyze")
    .replaceAll("Regia, analisi", "Regia, codice")
    .replace(".regia-scan", ".regia-analyze")
    .replace(/^(regia-)?analisi:/m, "$1codice:");
}

/** Dove va la versione: ciò che il rilascio racconta oltre al numero. */
export type Where = { environment: string; platform: string; exposure: string; address: string };

/** Nomi che stanno in una riga di comando senza virgolette: gli spazi diventano trattini, il resto cade. */
export const plainName = (s: string): string =>
  s
    .trim()
    .replace(/\s+/g, "-")
    .replace(/[^\p{L}\p{N}._/-]/gu, "")
    .replace(/^-+/, "");

/** Il nome di un servizio come va scritto nelle righe: uno già registrato non si cambia, si mette fra virgolette. */
export const writtenService = (k: System, name: string): string =>
  /^[\p{L}\p{N}._/-]+$/u.test(name) || k === "jenkins" ? name.replace(/'/g, "") : `'${name.replace(/'/g, "")}'`;

/** Un indirizzo http semplice, o vuoto: query e caratteri della shell non servono a dire dove risponde. */
export const plainAddress = (s: string): string =>
  /^https?:\/\/[\w.-]+(:\d+)?(\/[\w./~-]*)?$/.test(s.trim()) ? s.trim() : "";

/** Il comando che manda componenti e vulnerabilità. */
export const SCAN_COMMAND = "scan --dir .";

/** Il comando che racconta un rilascio riuscito. */
export function deployCommand(w: Where): string {
  const more: [string, string][] = [
    ["platform", plainName(w.platform)],
    ["exposure", w.exposure],
    ["address", plainAddress(w.address)],
  ];
  return [
    `deploy --environment ${plainName(w.environment) || "prod"} --status succeeded`,
    ...more.filter(([, v]) => v).map(([k, v]) => `--${k} ${v}`),
  ].join(" ");
}

function deployCurl(w: Where): string {
  const address = plainAddress(w.address);
  const more = [
    plainName(w.platform) && `platform:"${plainName(w.platform)}"`,
    w.exposure && `exposure:"${w.exposure}"`,
    address && `url:"${address}"`,
  ].filter(Boolean);
  return `jq -n --arg s "$SERVICE" --arg v "$VERSION" \\
  '{format:"regia.devsecops/v1", service:{name:$s}, version:$v, environment:"${plainName(w.environment) || "prod"}",
    status:"succeeded", at:(now|todate)${more.length ? `,\n    ${more.join(", ")}` : ""}}' \\
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/deployments" \\
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-`; // i18n-ok: comandi
}

/** Le righe da mettere subito dopo un rilascio riuscito. */
export function deployPiece(k: System, url: string, service: string, w: Where): string {
  const command = deployCommand(w);
  switch (k) {
    case "github": // i18n-ok: comandi
      return `- name: Regia, rilascio
  uses: ivseb/regia/ci/github@main
  with:
    comando: ${command}
    regia-url: ${url}
    regia-token: \${{ secrets.REGIA_TOKEN }}
    service: ${service}`;
    case "gitea": // i18n-ok: comandi
      return `- name: Regia, rilascio
  env:
    REGIA_URL: ${url}
    REGIA_TOKEN: \${{ secrets.REGIA_TOKEN }}
    REGIA_SERVICE: ${service}
  run: regia-ci ${command}   # se è un altro job, ripeti prima «Installa regia-ci»`;
    case "gitlab": // i18n-ok: comandi
      return `regia-rilascio:
  extends: .regia-deploy
  needs: [deploy]   # il nome del tuo job di rilascio
  variables:
    REGIA_URL: ${url}
    REGIA_SERVICE: ${service}
  script:
    - regia-ci ${command}`;
    case "jenkins": // i18n-ok: comandi
      return `// nello stage del rilascio
post {
    success { regia('${command}') }
}`;
    case "azure": // i18n-ok: comandi
      return `- template: regia.yml
  parameters:
    nome: Regia, rilascio
    comando: ${command}`;
    case "bitbucket": // i18n-ok: comandi
      return `- step:
    name: Regia, rilascio
    image: ghcr.io/ivseb/regia-ci:latest
    script:
      - export REGIA_SERVICE=${service}
      - export REGIA_URL=${url}
      - regia-ci ${command}`;
    case "circleci": // i18n-ok: comandi
      return `rilascio-regia:   # dopo il job del rilascio
  docker:
    - image: ghcr.io/ivseb/regia-ci:latest
  environment:
    REGIA_URL: ${url}
    REGIA_SERVICE: ${service}
  steps:
    - checkout
    - run: regia-ci ${command}`;
    case "altro": // i18n-ok: comandi
      return `export REGIA_URL=${url}
export REGIA_SERVICE=${service}
ci/others/regia.sh ${command}`;
    case "curl":
      return deployCurl(w);
  }
}
