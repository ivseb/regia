package main

import (
	"net/url"
	"strconv"
	"strings"
)

// Ambiente è ciò che il comando ha riconosciuto del sistema di CI in cui gira.
type Ambiente struct {
	Sistema    string `json:"sistema"`    // github-actions, gitea-actions, gitlab-ci, jenkins, azure-devops, bitbucket-pipelines, circleci, locale
	Provider   string `json:"provider"`   // valori ammessi da Regia: github, gitlab, gitea, azure_devops, bitbucket, other (o vuoto)
	Repository string `json:"repository"` // proprietario/nome
	RepoURL    string `json:"repo_url,omitempty"`
	Commit     string `json:"commit"`
	Ramo       string `json:"ramo"`
	Tag        string `json:"tag"`
	Esecuzione string `json:"esecuzione"`    // indirizzo dell'esecuzione
	IDRun      string `json:"id_esecuzione"` // identificativo dell'esecuzione, se la CI lo dà
	// La pull request per cui gira l'esecuzione, se c'è: numero, titolo e ramo di destinazione.
	NumeroPR     int    `json:"pull_request,omitempty"`
	PRTitle      string `json:"titolo,omitempty"`
	Destinazione string `json:"destinazione,omitempty"`
}

// gitFn lancia git e ne restituisce l'uscita (senza il fine riga finale).
type gitFn func(args ...string) (string, error)

// riconosci ricava l'ambiente dalle variabili d'ambiente di ogni sistema di CI. Gitea Actions
// si controlla prima di GitHub: espone le stesse variabili GITHUB_*. Se nessun sistema è
// riconosciuto prova con git.
func riconosci(env func(string) string, git gitFn) Ambiente {
	var a Ambiente
	switch {
	case env("GITEA_ACTIONS") == "true":
		a = githubActions(env)
		a.Sistema, a.Provider = "gitea-actions", "gitea"
	case env("GITHUB_ACTIONS") == "true":
		a = githubActions(env)
		a.Sistema, a.Provider = "github-actions", "github"
	case env("GITLAB_CI") != "":
		a = gitlabCI(env)
	case env("JENKINS_URL") != "":
		a = jenkinsCI(env)
	case env("TF_BUILD") != "":
		a = azureDevOps(env)
	case env("BITBUCKET_BUILD_NUMBER") != "":
		a = bitbucketPipelines(env)
	case env("CIRCLECI") != "":
		a = circleCI(env)
	default:
		a = daGit(git)
	}
	return a
}

// gitlabCI legge le variabili di GitLab CI.
func gitlabCI(env func(string) string) Ambiente {
	a := Ambiente{Sistema: "gitlab-ci", Provider: "gitlab", Repository: env("CI_PROJECT_PATH"), RepoURL: env("CI_PROJECT_URL"),
		Commit: env("CI_COMMIT_SHA"), Tag: env("CI_COMMIT_TAG"), Esecuzione: env("CI_PIPELINE_URL"), IDRun: env("CI_PIPELINE_ID")}
	if a.Tag == "" {
		a.Ramo = primo(env("CI_COMMIT_BRANCH"), env("CI_MERGE_REQUEST_SOURCE_BRANCH_NAME"), env("CI_COMMIT_REF_NAME"))
	}
	a.pr(env("CI_MERGE_REQUEST_IID"), env("CI_MERGE_REQUEST_TITLE"), env("CI_MERGE_REQUEST_TARGET_BRANCH_NAME"))
	return a
}

// jenkinsCI legge le variabili di Jenkins.
func jenkinsCI(env func(string) string) Ambiente {
	a := Ambiente{Sistema: "jenkins", Provider: "other", Commit: env("GIT_COMMIT"), Tag: env("TAG_NAME"),
		Esecuzione: env("BUILD_URL"), IDRun: env("BUILD_NUMBER")}
	if _, p := dividiURLGit(env("GIT_URL")); p != "" {
		a.Repository = p
		a.RepoURL = urlRepoDa(env("GIT_URL"))
		if prov := providerDaHost(hostDi(env("GIT_URL"))); prov != "" {
			a.Provider = prov
		}
	}
	a.Ramo = strings.TrimPrefix(primo(env("CHANGE_BRANCH"), env("BRANCH_NAME"), env("GIT_BRANCH")), "origin/")
	a.pr(env("CHANGE_ID"), env("CHANGE_TITLE"), env("CHANGE_TARGET"))
	if a.Tag != "" && a.Ramo == a.Tag {
		a.Ramo = ""
	}
	return a
}

// azureDevOps legge le variabili di Azure DevOps.
func azureDevOps(env func(string) string) Ambiente {
	a := Ambiente{Sistema: "azure-devops", Provider: "azure_devops", Repository: env("BUILD_REPOSITORY_NAME"), RepoURL: env("BUILD_REPOSITORY_URI"),
		Commit: env("BUILD_SOURCEVERSION"), IDRun: env("BUILD_BUILDID")}
	ref := env("BUILD_SOURCEBRANCH")
	switch {
	case strings.HasPrefix(ref, "refs/tags/"):
		a.Tag = strings.TrimPrefix(ref, "refs/tags/")
	case strings.HasPrefix(ref, "refs/heads/"):
		a.Ramo = strings.TrimPrefix(ref, "refs/heads/")
	case env("SYSTEM_PULLREQUEST_SOURCEBRANCH") != "":
		a.Ramo = strings.TrimPrefix(env("SYSTEM_PULLREQUEST_SOURCEBRANCH"), "refs/heads/")
	}
	a.pr(primo(env("SYSTEM_PULLREQUEST_PULLREQUESTNUMBER"), env("SYSTEM_PULLREQUEST_PULLREQUESTID")), "", env("SYSTEM_PULLREQUEST_TARGETBRANCH"))
	if col := strings.TrimRight(env("SYSTEM_TEAMFOUNDATIONCOLLECTIONURI"), "/"); col != "" && a.IDRun != "" {
		a.Esecuzione = col + "/" + url.PathEscape(env("SYSTEM_TEAMPROJECT")) + "/_build/results?buildId=" + a.IDRun
	}
	return a
}

// bitbucketPipelines legge le variabili di Bitbucket Pipelines.
func bitbucketPipelines(env func(string) string) Ambiente {
	a := Ambiente{Sistema: "bitbucket-pipelines", Provider: "bitbucket", Repository: env("BITBUCKET_REPO_FULL_NAME"), RepoURL: env("BITBUCKET_GIT_HTTP_ORIGIN"),
		Commit: env("BITBUCKET_COMMIT"), Ramo: env("BITBUCKET_BRANCH"), Tag: env("BITBUCKET_TAG"), IDRun: env("BITBUCKET_BUILD_NUMBER")}
	if o := strings.TrimRight(env("BITBUCKET_GIT_HTTP_ORIGIN"), "/"); o != "" {
		a.Esecuzione = o + "/pipelines/results/" + a.IDRun
	}
	a.pr(env("BITBUCKET_PR_ID"), "", env("BITBUCKET_PR_DESTINATION_BRANCH"))
	return a
}

// circleCI legge le variabili di CircleCI.
func circleCI(env func(string) string) Ambiente {
	a := Ambiente{Sistema: "circleci", Provider: "other", Commit: env("CIRCLE_SHA1"), Ramo: env("CIRCLE_BRANCH"), Tag: env("CIRCLE_TAG"),
		Esecuzione: env("CIRCLE_BUILD_URL"), IDRun: primo(env("CIRCLE_WORKFLOW_ID"), env("CIRCLE_BUILD_NUM"))}
	if u, n := env("CIRCLE_PROJECT_USERNAME"), env("CIRCLE_PROJECT_REPONAME"); u != "" && n != "" {
		a.Repository = u + "/" + n
	}
	if r := env("CIRCLE_REPOSITORY_URL"); r != "" {
		a.RepoURL = urlRepoDa(r)
		if prov := providerDaHost(hostDi(r)); prov != "" {
			a.Provider = prov
		}
	}
	return a
}

func githubActions(env func(string) string) Ambiente {
	repo := env("GITHUB_REPOSITORY")
	server := strings.TrimRight(env("GITHUB_SERVER_URL"), "/")
	a := Ambiente{Repository: repo, Commit: env("GITHUB_SHA"), IDRun: env("GITHUB_RUN_ID")}
	if server != "" && repo != "" {
		a.RepoURL = server + "/" + repo
		if a.IDRun != "" {
			a.Esecuzione = a.RepoURL + "/actions/runs/" + a.IDRun
		}
	}
	if env("GITHUB_REF_TYPE") == "tag" {
		a.Tag = env("GITHUB_REF_NAME")
	} else {
		a.Ramo = primo(env("GITHUB_HEAD_REF"), env("GITHUB_REF_NAME"))
	}
	// Su una pull request il riferimento è «refs/pull/214/merge».
	if n, ok := strings.CutPrefix(env("GITHUB_REF"), "refs/pull/"); ok {
		n, _, _ = strings.Cut(n, "/")
		a.pr(n, "", env("GITHUB_BASE_REF"))
	}
	return a
}

// pr segna la pull request, se la CI ne dà una (Azure DevOps scrive la destinazione con refs/heads/).
func (a *Ambiente) pr(numero, titolo, destinazione string) {
	n, err := strconv.Atoi(strings.TrimSpace(numero))
	if err != nil || n <= 0 {
		return
	}
	a.NumeroPR, a.PRTitle, a.Destinazione = n, titolo, strings.TrimPrefix(destinazione, "refs/heads/")
}

// daGit è il ripiego fuori da ogni CI: legge ciò che git sa del repository locale.
func daGit(git gitFn) Ambiente {
	a := Ambiente{Sistema: "locale"}
	if git == nil {
		return a
	}
	if s, err := git("rev-parse", "HEAD"); err == nil {
		a.Commit = s
	}
	if s, err := git("remote", "get-url", "origin"); err == nil {
		_, a.Repository = dividiURLGit(s)
		a.RepoURL = urlRepoDa(s)
		a.Provider = providerDaHost(hostDi(s))
	}
	if s, err := git("describe", "--tags", "--exact-match"); err == nil {
		a.Tag = s
	}
	if s, err := git("rev-parse", "--abbrev-ref", "HEAD"); err == nil && s != "HEAD" {
		a.Ramo = s
	}
	if a.Commit == "" && a.Repository == "" {
		a.Sistema = ""
	}
	return a
}

// defaultVersion: il tag senza la v iniziale, altrimenti git-<primi 7 dello sha>.
func (a Ambiente) defaultVersion() string {
	if a.Tag != "" {
		t := a.Tag
		if len(t) > 1 && (t[0] == 'v' || t[0] == 'V') && t[1] >= '0' && t[1] <= '9' {
			t = t[1:]
		}
		return t
	}
	if a.Commit != "" {
		c := a.Commit
		if len(c) > 7 {
			c = c[:7]
		}
		return "git-" + c
	}
	return ""
}

// defaultService: il nome del repository senza il proprietario.
func (a Ambiente) defaultService() string {
	if a.Repository == "" {
		return ""
	}
	return a.Repository[strings.LastIndex(a.Repository, "/")+1:]
}

func primo(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// dividiURLGit ricava host e «proprietario/nome» da un indirizzo git in forma https, ssh://
// o scp (git@host:proprietario/nome.git), senza il suffisso .git.
func dividiURLGit(raw string) (host, repo string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	var path string
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return "", ""
		}
		host, path = u.Hostname(), u.Path
	} else if i := strings.Index(raw, ":"); i > 0 {
		host = raw[:i]
		if j := strings.LastIndex(host, "@"); j >= 0 {
			host = host[j+1:]
		}
		path = raw[i+1:]
	} else {
		return "", ""
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return host, ""
	}
	return host, strings.Join(parts[len(parts)-2:], "/")
}

func hostDi(raw string) string { h, _ := dividiURLGit(raw); return h }

// urlRepoDa dà la pagina https del repository a partire dall'indirizzo di clone.
func urlRepoDa(raw string) string {
	h, r := dividiURLGit(raw)
	if h == "" || r == "" {
		return ""
	}
	return "https://" + h + "/" + r
}

func providerDaHost(host string) string {
	h := strings.ToLower(host)
	switch {
	case h == "github.com":
		return "github"
	case h == "gitlab.com" || strings.HasPrefix(h, "gitlab."):
		return "gitlab"
	case h == "bitbucket.org":
		return "bitbucket"
	case h == "dev.azure.com" || strings.HasSuffix(h, ".visualstudio.com"):
		return "azure_devops"
	case strings.HasPrefix(h, "gitea."):
		return "gitea"
	}
	return ""
}
