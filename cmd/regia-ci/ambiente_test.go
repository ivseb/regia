package main

import (
	"errors"
	"testing"
)

func envDa(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestRiconosci(t *testing.T) {
	casi := []struct {
		nome   string
		env    map[string]string
		git    gitFn
		atteso Ambiente
	}{
		{"github ramo", map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": "ivseb/regia", "GITHUB_SHA": "abcdef1234567890",
			"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "main", "GITHUB_SERVER_URL": "https://github.com", "GITHUB_RUN_ID": "42"}, nil,
			Ambiente{Sistema: "github-actions", Provider: "github", Repository: "ivseb/regia", RepoURL: "https://github.com/ivseb/regia", Commit: "abcdef1234567890",
				Ramo: "main", Esecuzione: "https://github.com/ivseb/regia/actions/runs/42", IDRun: "42"}},
		{"github tag", map[string]string{"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": "ivseb/regia", "GITHUB_SHA": "abc",
			"GITHUB_REF_TYPE": "tag", "GITHUB_REF_NAME": "v1.2.3", "GITHUB_SERVER_URL": "https://github.com", "GITHUB_RUN_ID": "7"}, nil,
			Ambiente{Sistema: "github-actions", Provider: "github", Repository: "ivseb/regia", RepoURL: "https://github.com/ivseb/regia", Commit: "abc",
				Tag: "v1.2.3", Esecuzione: "https://github.com/ivseb/regia/actions/runs/7", IDRun: "7"}},
		{"gitea prima di github", map[string]string{"GITEA_ACTIONS": "true", "GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": "casa/app", "GITHUB_SHA": "s1",
			"GITHUB_REF_TYPE": "branch", "GITHUB_REF_NAME": "dev", "GITHUB_SERVER_URL": "https://git.casa.it", "GITHUB_RUN_ID": "9"}, nil,
			Ambiente{Sistema: "gitea-actions", Provider: "gitea", Repository: "casa/app", RepoURL: "https://git.casa.it/casa/app", Commit: "s1",
				Ramo: "dev", Esecuzione: "https://git.casa.it/casa/app/actions/runs/9", IDRun: "9"}},
		{"gitlab ramo", map[string]string{"GITLAB_CI": "true", "CI_PROJECT_PATH": "gruppo/sotto/app", "CI_COMMIT_SHA": "c1",
			"CI_COMMIT_BRANCH": "main", "CI_PIPELINE_URL": "https://gitlab.it/gruppo/sotto/app/-/pipelines/5", "CI_PIPELINE_ID": "5"}, nil,
			Ambiente{Sistema: "gitlab-ci", Provider: "gitlab", Repository: "gruppo/sotto/app", Commit: "c1", Ramo: "main",
				Esecuzione: "https://gitlab.it/gruppo/sotto/app/-/pipelines/5", IDRun: "5"}},
		{"gitlab tag", map[string]string{"GITLAB_CI": "true", "CI_PROJECT_PATH": "g/app", "CI_COMMIT_SHA": "c1",
			"CI_COMMIT_TAG": "v2.0.0", "CI_COMMIT_REF_NAME": "v2.0.0", "CI_PIPELINE_URL": "u"}, nil,
			Ambiente{Sistema: "gitlab-ci", Provider: "gitlab", Repository: "g/app", Commit: "c1", Tag: "v2.0.0", Esecuzione: "u"}},
		{"gitlab ref name", map[string]string{"GITLAB_CI": "true", "CI_PROJECT_PATH": "g/app", "CI_COMMIT_SHA": "c1", "CI_COMMIT_REF_NAME": "feature/x"}, nil,
			Ambiente{Sistema: "gitlab-ci", Provider: "gitlab", Repository: "g/app", Commit: "c1", Ramo: "feature/x"}},
		{"jenkins https", map[string]string{"JENKINS_URL": "https://j.it/", "GIT_URL": "https://git.it/team/app.git", "GIT_COMMIT": "j1",
			"GIT_BRANCH": "origin/release/1.4", "BUILD_URL": "https://j.it/job/app/3/", "BUILD_NUMBER": "3"}, nil,
			Ambiente{Sistema: "jenkins", Provider: "other", Repository: "team/app", RepoURL: "https://git.it/team/app", Commit: "j1", Ramo: "release/1.4",
				Esecuzione: "https://j.it/job/app/3/", IDRun: "3"}},
		{"jenkins ssh e tag", map[string]string{"JENKINS_URL": "https://j.it/", "GIT_URL": "git@github.com:team/app.git", "GIT_COMMIT": "j1",
			"BRANCH_NAME": "v1.0.0", "TAG_NAME": "v1.0.0", "BUILD_URL": "b"}, nil,
			Ambiente{Sistema: "jenkins", Provider: "github", Repository: "team/app", RepoURL: "https://github.com/team/app", Commit: "j1", Tag: "v1.0.0", Esecuzione: "b"}},
		{"azure ramo", map[string]string{"TF_BUILD": "True", "BUILD_REPOSITORY_NAME": "app", "BUILD_SOURCEVERSION": "a1", "BUILD_SOURCEBRANCH": "refs/heads/main",
			"SYSTEM_TEAMFOUNDATIONCOLLECTIONURI": "https://dev.azure.com/org/", "SYSTEM_TEAMPROJECT": "Mio Progetto", "BUILD_BUILDID": "88"}, nil,
			Ambiente{Sistema: "azure-devops", Provider: "azure_devops", Repository: "app", Commit: "a1", Ramo: "main",
				Esecuzione: "https://dev.azure.com/org/Mio%20Progetto/_build/results?buildId=88", IDRun: "88"}},
		{"azure tag", map[string]string{"TF_BUILD": "True", "BUILD_REPOSITORY_NAME": "app", "BUILD_SOURCEVERSION": "a1", "BUILD_SOURCEBRANCH": "refs/tags/v3.1.0"}, nil,
			Ambiente{Sistema: "azure-devops", Provider: "azure_devops", Repository: "app", Commit: "a1", Tag: "v3.1.0"}},
		{"bitbucket", map[string]string{"BITBUCKET_BUILD_NUMBER": "12", "BITBUCKET_REPO_FULL_NAME": "ws/app", "BITBUCKET_COMMIT": "b1", "BITBUCKET_BRANCH": "main",
			"BITBUCKET_GIT_HTTP_ORIGIN": "https://bitbucket.org/ws/app"}, nil,
			Ambiente{Sistema: "bitbucket-pipelines", Provider: "bitbucket", Repository: "ws/app", RepoURL: "https://bitbucket.org/ws/app", Commit: "b1", Ramo: "main",
				Esecuzione: "https://bitbucket.org/ws/app/pipelines/results/12", IDRun: "12"}},
		{"circleci", map[string]string{"CIRCLECI": "true", "CIRCLE_PROJECT_USERNAME": "org", "CIRCLE_PROJECT_REPONAME": "app", "CIRCLE_SHA1": "k1",
			"CIRCLE_TAG": "v0.9.0", "CIRCLE_BUILD_URL": "https://circleci.com/gh/org/app/5", "CIRCLE_BUILD_NUM": "5"}, nil,
			Ambiente{Sistema: "circleci", Provider: "other", Repository: "org/app", Commit: "k1", Tag: "v0.9.0", Esecuzione: "https://circleci.com/gh/org/app/5", IDRun: "5"}},
		{"git locale", map[string]string{}, func(a ...string) (string, error) {
			switch a[0] {
			case "rev-parse":
				if a[1] == "HEAD" {
					return "deadbeefcafe", nil
				}
				return "feature", nil
			case "remote":
				return "https://github.com/ivseb/regia.git", nil
			}
			return "", errors.New("nessun tag")
		},
			Ambiente{Sistema: "locale", Provider: "github", Repository: "ivseb/regia", RepoURL: "https://github.com/ivseb/regia", Commit: "deadbeefcafe", Ramo: "feature"}},
		{"niente", map[string]string{}, func(a ...string) (string, error) { return "", errors.New("git assente") }, Ambiente{}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			got := riconosci(envDa(c.env), c.git)
			if got != c.atteso {
				t.Errorf("ambiente\n got  %+v\n want %+v", got, c.atteso)
			}
		})
	}
}

func TestVersioneEServizioPredefiniti(t *testing.T) {
	casi := []struct {
		a                  Ambiente
		versione, servizio string
	}{
		{Ambiente{Tag: "v1.2.3", Repository: "ivseb/regia"}, "1.2.3", "regia"},
		{Ambiente{Tag: "release-5", Commit: "abc"}, "release-5", ""},
		{Ambiente{Commit: "0123456789abcdef", Repository: "g/s/app"}, "git-0123456", "app"},
		{Ambiente{}, "", ""},
	}
	for _, c := range casi {
		if v := c.a.versionePredefinita(); v != c.versione {
			t.Errorf("versione di %+v = %q, atteso %q", c.a, v, c.versione)
		}
		if s := c.a.servizioPredefinito(); s != c.servizio {
			t.Errorf("servizio di %+v = %q, atteso %q", c.a, s, c.servizio)
		}
	}
}

func TestDividiURLGit(t *testing.T) {
	casi := map[string]string{
		"https://github.com/ivseb/regia.git":       "ivseb/regia",
		"https://git.it/team/app":                  "team/app",
		"git@github.com:ivseb/regia.git":           "ivseb/regia",
		"ssh://git@git.it:2222/team/app.git":       "team/app",
		"https://u:p@git.it/gruppo/sotto/app.git/": "sotto/app",
		"niente": "",
	}
	for in, want := range casi {
		if _, got := dividiURLGit(in); got != want {
			t.Errorf("dividiURLGit(%q) = %q, atteso %q", in, got, want)
		}
	}
}
