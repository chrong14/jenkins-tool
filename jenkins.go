package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// CrumbIssuer 返回结构
type CrumbResponse struct {
	CrumbRequestField string `json:"crumbRequestField"`
	Crumb             string `json:"crumb"`
}

// 获取 Jenkins crumb
func getJenkinsCrumb(jenkinsURL, user, apiToken string) (*CrumbResponse, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/crumbIssuer/api/json", jenkinsURL), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(user, apiToken)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("获取 crumb 失败, status=%d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var crumb CrumbResponse
	if err := json.Unmarshal(body, &crumb); err != nil {
		return nil, err
	}
	if crumb.CrumbRequestField == "" || crumb.Crumb == "" {
		return nil, fmt.Errorf("获取 crumb 失败, empty crumb")
	}
	return &crumb, nil
}

// 触发 Jenkins 参数化构建
func triggerJenkinsBuild(jenkinsURL, jobName, token, user, apiToken string, params map[string]string) error {
	crumb, err := getJenkinsCrumb(jenkinsURL, user, apiToken)
	if err != nil {
		return fmt.Errorf("获取 crumb 失败: %v", err)
	}

	data := url.Values{}
	for key, value := range params {
		data.Set(key, value)
	}

	buildURL := fmt.Sprintf("%s/job/%s/buildWithParameters?token=%s", jenkinsURL, jobName, token)
	req, err := http.NewRequest("POST", buildURL, strings.NewReader(data.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set(crumb.CrumbRequestField, crumb.Crumb)
	req.SetBasicAuth(user, apiToken)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		if len(body) > 0 {
			return fmt.Errorf("jenkins 构建失败, status=%d, body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return fmt.Errorf("jenkins 构建失败, status=%d", resp.StatusCode)
	}

	fmt.Println("Jenkins 构建触发成功")
	return nil
}

func triggerJenkins(host string, version string, userID string, cfg *BConfig, versionConfig VersionConfig) error {
	u, err := url.Parse(host)
	if err != nil {
		return fmt.Errorf("非法host")
	}

	// URL 至少要有 scheme（http/https 等）和 host
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("非法host")
	}

	targetConfig, ok := cfg.Branchs.Targets[versionConfig.Target]
	if !ok {
		return fmt.Errorf("构建目标不存在")
	}

	params := cloneParams(cfg.Branchs.Jenkins.Params)
	params["custom_host"] = host
	params["user_id"] = userID
	params["branch_input"] = versionConfig.Branch
	params["server_version"] = version

	if err := triggerJenkinsBuild(
		cfg.Branchs.Jenkins.URL,
		targetConfig.JobName,
		targetConfig.Token,
		cfg.Branchs.Jenkins.User,
		cfg.Branchs.Jenkins.APIToken,
		params,
	); err != nil {
		fmt.Printf("%v\n", err.Error())
		return fmt.Errorf("构建失败")
	}
	return nil
}

func cloneParams(params map[string]string) map[string]string {
	cloned := make(map[string]string, len(params)+4)
	for key, value := range params {
		cloned[key] = value
	}
	return cloned
}
