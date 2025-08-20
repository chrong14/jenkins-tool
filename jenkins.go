package main

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net/http"
	"net/url"
	"strings"

	"gopkg.in/yaml.v3"
)

// CrumbIssuer 返回结构
type CrumbResponse struct {
	CrumbRequestField string `json:"crumbRequestField"`
	Crumb             string `json:"crumb"`
}

type JenkinsConfig struct {
	URL      string            `yaml:"url"`
	JobName  string            `yaml:"job_name"`
	Token    string            `yaml:"token"`
	User     string            `yaml:"user"`
	APIToken string            `yaml:"api_token"`
	Params   map[string]string `yaml:"params"`
}

type JConfig struct {
	Jenkins JenkinsConfig `yaml:"jenkins"`
}

// 获取 Jenkins crumb
func getJenkinsCrumb(jenkinsURL, user, apiToken string) (*CrumbResponse, error) {
	req, _ := http.NewRequest("GET", fmt.Sprintf("%s/crumbIssuer/api/json", jenkinsURL), nil)
	req.SetBasicAuth(user, apiToken)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := ioutil.ReadAll(resp.Body)
	var crumb CrumbResponse
	if err := json.Unmarshal(body, &crumb); err != nil {
		return nil, err
	}
	return &crumb, nil
}

// 触发 Jenkins 参数化构建
func triggerJenkinsBuild(jenkinsURL, jobName, token, user, apiToken string, params map[string]string) error {
	crumb, err := getJenkinsCrumb(jenkinsURL, user, apiToken)
	if err != nil {
		return fmt.Errorf("获取 crumb 失败: %v", err)
	}
	fmt.Printf("获取crumb成功,%v:%v\n", crumb.CrumbRequestField, crumb.Crumb)
	// 构建参数
	data := url.Values{}
	for k, v := range params {
		data.Set(k, v)
	}

	buildURL := fmt.Sprintf("%s/job/%s/buildWithParameters?token=%s", jenkinsURL, jobName, token)
	req, _ := http.NewRequest("POST", buildURL, strings.NewReader(data.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set(crumb.CrumbRequestField, crumb.Crumb)
	req.SetBasicAuth(user, apiToken)

	fmt.Printf("地址:%v\n", req.URL.String())

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		ioutil.ReadAll(resp.Body)
		return fmt.Errorf("jenkins 构建失败, status=%d", resp.StatusCode)
	}

	fmt.Println("Jenkins 构建触发成功 ✅")
	return nil
}

func triggerJenkins(host string, branchName string, version string, userID string) error {
	u, err := url.Parse(host)
	if err != nil {
		return fmt.Errorf("非法host")
	}

	// URL 至少要有 scheme（http/https 等）和 host
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("非法host")
	}

	data, err := ioutil.ReadFile("jenkins.yaml")
	if err != nil {
		return fmt.Errorf("配置错误")
	}
	var cfg JConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("配置错误")
	}

	cfg.Jenkins.Params["custom_host"] = host
	cfg.Jenkins.Params["user_id"] = userID
	cfg.Jenkins.Params["branch_input"] = branchName
	cfg.Jenkins.Params["server_version"] = version

	fmt.Printf("读取 Jenkins 配置成功: %+v\n", cfg.Jenkins)

	// 调用触发 Jenkins 函数
	if err := triggerJenkinsBuild(
		cfg.Jenkins.URL,
		cfg.Jenkins.JobName,
		cfg.Jenkins.Token,
		cfg.Jenkins.User,
		cfg.Jenkins.APIToken,
		cfg.Jenkins.Params,
	); err != nil {
		fmt.Printf("%v\n", err.Error())
		return fmt.Errorf("构建失败")
	}
	return nil
}
