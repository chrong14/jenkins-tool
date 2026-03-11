package main

import (
	"context"
	"fmt"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/open-dingtalk/dingtalk-stream-sdk-go/card"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/chatbot"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/client"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/event"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/logger"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/payload"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/plugin"
	"gopkg.in/yaml.v3"
)

type ChatMessage struct {
	Text struct {
		Content string `json:"content"`
	} `json:"text"`
	SenderStaffId string `json:"senderStaffId"`
}

type BranchConfig struct {
	ClientID     string            `yaml:"client_id"`
	ClientSecret string            `yaml:"client_sec"`
	SupportList  map[string]string `yaml:"support_list"`
}

type BConfig struct {
	Branchs BranchConfig `yaml:"branchs"`
}

func usage() string {
	return "📖 **Usage**\n\n" +
		"- **打包 <host:地址> <server:版本号>**\n\n" +
		"  说明:触发客户端打包，结果通知到群里\n\n" +
		"- **管控版本**\n\n" +
		"  说明:查看当前版本信息"
}

func supportList() string {
	yamlData, err := ioutil.ReadFile("branch.yaml")
	if err != nil {
		return "内部配置错误"
	}
	var cfg BConfig
	if err := yaml.Unmarshal(yamlData, &cfg); err != nil {
		return "内部配置错误"
	}
	var s = "**支持的管控版本**:\n\n"
	// 获取所有 key
	for k := range cfg.Branchs.SupportList {
		s = s + k + "\n\n"
	}
	return s
}

func parseConfig() (*BConfig, error) {
	yamlData, err := os.ReadFile("branch.yaml")
	if err != nil {
		return nil, err
	}
	var cfg BConfig
	if err = yaml.Unmarshal(yamlData, &cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

/**
 * @Author linya.jj
 * @Date 2023/3/22 18:30
 */

// 简单的应答机器人实现
// usage 信息

func OnChatBotMessageReceived(ctx context.Context, data *chatbot.BotCallbackDataModel) ([]byte, error) {

	content := strings.TrimSpace(data.Text.Content)
	logger.GetLogger().Infof("msg received: [%s]\n", content)
	chatbotReplier := chatbot.NewChatbotReplier()
	var replyText string

	// 拆分指令
	tokens := strings.Fields(content)
	if len(tokens) == 0 {
		replyText = usage()
	} else {
		switch tokens[0] {
		case "管控版本":
			replyText = supportList()
		case "打包":
			// 需要至少 host 和 server 两个参数
			if len(tokens) < 3 {
				replyText = "❌ 参数不足\n\n" + usage()
				break
			}

			var host, version string
			for _, t := range tokens[1:] {
				v := strings.TrimSpace(t)
				if strings.HasPrefix(v, "host:") {
					host = strings.TrimPrefix(v, "host:")
				} else if strings.HasPrefix(v, "server:") {
					version = strings.TrimPrefix(v, "server:")
				}
			}

			// 参数校验
			if host == "" || version == "" {
				replyText = "❌ 参数格式错误\n\n" + usage()
			} else {
				var cfg *BConfig
				var err error
				if cfg, err = parseConfig(); err != nil {
					replyText = "❌ 内部配置错误\n\n"
					break
				}

				branchName := ""
				if branch, ok := cfg.Branchs.SupportList[version]; ok {
					branchName = branch
				} else {
					replyText = "❌ 不支持的管控版本\n\n" + supportList()
					break
				}

				logger.GetLogger().Infof("trigger Jenkins for host=%s, version=%s user=%s\n,", host, branchName, data.SenderNick)
				if err := triggerJenkins(host, branchName, version, data.SenderNick); err != nil {
					replyText = fmt.Sprintf("🚨 构建失败: %v", err)
				} else {
					replyText = fmt.Sprintf("✅ 触发构建成功\n- host=%s\n- version=%s", host, version)
				}
			}
		default:
			replyText = fmt.Sprintf("❌ 不支持的命令: %s\n\n%s", tokens[0], usage())
		}
	}

	if err := chatbotReplier.SimpleReplyMarkdown(ctx, data.SessionWebhook, []byte("命令执行结果"), []byte(replyText)); err != nil {
		return nil, err
	}
	return []byte(""), nil
}

// 简单的插件处理实现
func OnPluginMessageReceived(ctx context.Context, request *plugin.GraphRequest) (*plugin.GraphResponse, error) {
	response := &plugin.GraphResponse{
		Body: `{"text": "hello world", "content": [{"title": "1", "description": "2", "url":"https://www.zhihu.com/question/626551401"},{"title": "2", "description": "2", "url":"https://www.zhihu.com/question/626551401"}]}`,
	}
	return response, nil
}

// 事件处理
func OnEventReceived(ctx context.Context, df *payload.DataFrame) (frameResp *payload.DataFrameResponse, err error) {
	eventHeader := event.NewEventHeaderFromDataFrame(df)

	logger.GetLogger().Infof("received event, eventId=[%s] eventBornTime=[%d] eventCorpId=[%s] eventType=[%s] eventUnifiedAppId=[%s] data=[%s]",
		eventHeader.EventId,
		eventHeader.EventBornTime,
		eventHeader.EventCorpId,
		eventHeader.EventType,
		eventHeader.EventUnifiedAppId,
		df.Data)

	frameResp = payload.NewSuccessDataFrameResponse()
	if err := frameResp.SetJson(event.NewEventProcessResultSuccess()); err != nil {
		return nil, err
	}

	return
}

func OnCardCallbackReceived(ctx context.Context, request *card.CardRequest) (*card.CardResponse, error) {
	logger.GetLogger().Infof("receive card data: %v", request)
	response := &card.CardResponse{
		CardData: &card.CardDataDto{},
	}
	return response, nil
}

// StartFileServer 启动一个 HTTP 服务器共享指定目录
func StartFileServer(dir string, port int) error {
	mux := http.NewServeMux()

	fs := http.FileServer(http.Dir(dir))
	mux.Handle("/", http.StripPrefix("/", fs))

	addr := fmt.Sprintf("0.0.0.0:%d", port)

	log.Printf("📁 Serving directory: %s", dir)
	log.Printf("🚀 Listening on: http://localhost:%d", port)

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	return server.ListenAndServe()
}

func main() {
	logger.SetLogger(logger.NewStdTestLoggerWithDebug())
	var clientID = ""
	var clientSecret = ""
	if cfg, err := parseConfig(); err != nil {
		logger.GetLogger().Infof("配置错误: branch.yaml")
		os.Exit(1)
	} else {
		clientID = cfg.Branchs.ClientID
		clientSecret = cfg.Branchs.ClientSecret
		logger.GetLogger().Infof("clientID:%s", clientID)
	}

	cli := client.NewStreamClient(client.WithAppCredential(client.NewAppCredentialConfig(clientID, clientSecret)))

	//注册事件类型的处理函数
	cli.RegisterAllEventRouter(OnEventReceived)

	//注册callback类型的处理函数
	cli.RegisterChatBotCallbackRouter(OnChatBotMessageReceived)

	//注册插件的处理函数
	cli.RegisterPluginCallbackRouter(OnPluginMessageReceived)

	//注册互动卡片类型的处理函数
	cli.RegisterCardCallbackRouter(OnCardCallbackReceived)

	err := cli.Start(context.Background())
	if err != nil {
		panic(err)
	}

	defer cli.Close()

	go StartFileServer("/Users/eagleyun/.jenkins/jobs/yunshu-mac-custom/builds", 8088)
	go StartFileServer("/Users/eagleyun/.jenkins/jobs/YUNSHU_MAC/builds", 9009)
	select {}
}
