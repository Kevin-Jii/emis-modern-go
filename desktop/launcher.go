package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"emis-desktop/internal/api"
)

// projectLaunchURL 集中隔离现有业务系统的 URL Token 兼容策略。
// TODO: 服务端提供一次性 web-launch code 后，在此处替换长期 Token query。
func projectLaunchURL(project api.Project, token string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(project.BaseURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("项目入口地址无效")
	}
	if strings.TrimSpace(token) == "" || project.ID <= 0 {
		return "", fmt.Errorf("项目登录状态无效")
	}
	query := parsed.Query()
	query.Set("access_token", token)
	query.Set("project_id", strconv.FormatInt(project.ID, 10))
	query.Set("systemid", project.SystemID)
	query.Set("source", "emis-auth")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func (a *app) launchPlatformPath(path, invalidMessage, openErrorPrefix string) {
	target, err := a.api.ResolveURL(path)
	if err == nil {
		parsed, parseErr := url.Parse(target)
		if parseErr != nil {
			err = parseErr
		} else {
			query := parsed.Query()
			query.Set("access_token", a.token)
			parsed.RawQuery = query.Encode()
			target = parsed.String()
		}
	}
	if err != nil {
		a.errorMessage = invalidMessage
		return
	}
	if err := a.opener.OpenExternal(target); err != nil {
		a.errorMessage = openErrorPrefix + err.Error()
		return
	}
	a.errorMessage = ""
}

func (a *app) launchProject(project api.Project) {
	target, err := projectLaunchURL(project, a.token)
	if err != nil {
		a.errorMessage = err.Error()
		return
	}
	if err := a.opener.OpenExternal(target); err != nil {
		a.errorMessage = "无法打开项目入口：" + err.Error()
		return
	}
	a.errorMessage = ""
}
