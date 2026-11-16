package main

import (
	"errors"
	"net/url"
	"testing"

	"emis-desktop/internal/api"
)

type fakeOpener struct {
	target string
	err    error
}

func (o *fakeOpener) OpenExternal(target string) error { o.target = target; return o.err }

func TestProjectLaunchURLPreservesExistingQuery(t *testing.T) {
	project := api.Project{ID: 42, BaseURL: "https://business.example/app?locale=zh-CN", SystemID: "ER"}
	target, err := projectLaunchURL(project, "opaque-token")
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(target)
	query := parsed.Query()
	for key, want := range map[string]string{
		"locale": "zh-CN", "access_token": "opaque-token", "project_id": "42", "systemid": "ER", "source": "emis-auth",
	} {
		if query.Get(key) != want {
			t.Errorf("%s=%q，期望 %q", key, query.Get(key), want)
		}
	}
}

func TestProjectLaunchURLRejectsUnsafeOrIncompleteInput(t *testing.T) {
	for _, project := range []api.Project{
		{ID: 1, BaseURL: "file:///tmp/app"},
		{ID: 1, BaseURL: "javascript:alert(1)"},
		{ID: 0, BaseURL: "https://business.example"},
	} {
		if _, err := projectLaunchURL(project, "token"); err == nil {
			t.Fatalf("应拒绝 %#v", project)
		}
	}
}

func TestLaunchProjectReportsShellError(t *testing.T) {
	opener := &fakeOpener{err: errors.New("blocked")}
	a := &app{token: "token", opener: opener}
	a.launchProject(api.Project{ID: 1, Name: "急诊", BaseURL: "https://business.example"})
	if opener.target == "" || a.errorMessage != "无法打开项目入口：blocked" {
		t.Fatalf("启动错误状态不正确: target=%q error=%q", opener.target, a.errorMessage)
	}
}
