/******************************************************************************
 *  File: api/system_docs_guide.go
 *  Description: HTTP API handlers for system, exposing GetGuideDocs
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-05-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// The guide's examples, one per SDK, keyed by the SDK ids of the download page. Each is a whole
// program against the SDK's real API; only the IDs and keys are placeholders.
var guideExamples = []struct{ id, language, title, code string }{
	{"go", "Go", "Go：恢复会话，没有就登录，再扣点", guideGoExample},
	{"cpp", "C++", "C 接口：易语言、Delphi 也按这几个函数调", guideCExample},
	{"csharp", "C#", "C#：结果对象，不抛异常", guideCSharpExample},
	{"python", "Python", "Python：同步调用，失败抛 HexlmError", guidePythonExample},
}

const guideGoExample = `package main

import (
	"context"
	"errors"
	"log"

	"github.com/HexTTX/HexLM/sdk/go/hexlm"
)

func main() {
	client, err := hexlm.New(hexlm.Config{
		ServerURL:  "https://lm.example.com",
		SoftwareID: "YOUR_SOFTWARE_ID",
		VersionID:  "YOUR_VERSION_ID",
		VersionKey: "hlmv1:YOUR_VERSION_KEY",
		AppVersion: "1.0.0",
		OnMessage:  func(m hexlm.Message) { log.Println(m.Content) },
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()
	err = client.Resume(ctx)
	if errors.Is(err, hexlm.ErrSignInRequired) {
		// 显示登录界面，拿到账号与密码后：
		err = client.SignInAccount(ctx, "alice", "password", hexlm.SignInOptions{})
	}
	if err != nil {
		log.Fatal(err)
	}

	balance, err := client.SpendCoins(ctx, 10)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("余额", balance)
}
`

const guideCExample = `#include <cstdio>

#include "hexlm/hexlm.h"

static void HEXLM_CALL OnEvent(void* /*user*/, const char* event_json) {
  std::printf("%s\n", event_json);  // {"type":"message",...} 或 {"type":"session_end",...}
}

int main() {
  hexlm_hooks hooks{};
  hooks.on_event = OnEvent;
  hexlm_client* client = nullptr;
  char* error = nullptr;
  const char* config =
      R"({"server_url":"https://lm.example.com","software_id":"YOUR_SOFTWARE_ID",)"
      R"("version_id":"YOUR_VERSION_ID","version_key":"hlmv1:YOUR_VERSION_KEY"})";
  if (hexlm_create(config, &hooks, &client, &error) != HEXLM_OK) {
    std::printf("%s\n", error);
    hexlm_free(error);
    return 1;
  }

  // 返回 0 成功；正数是服务端的状态码，负数是 SDK 的错误，详情都在 result 的 JSON 里。
  char* result = nullptr;
  int code = hexlm_call(client, "resume", "{}", &result);
  if (code == HEXLM_E_SIGN_IN_REQUIRED) {
    hexlm_free(result);
    // 显示登录界面，拿到账号与密码后：
    code = hexlm_call(client, "sign_in_account",
                      R"({"user_name":"alice","password":"password"})", &result);
  }
  hexlm_free(result);
  if (code == HEXLM_OK) {
    code = hexlm_call(client, "coin_spend", R"({"amount":10})", &result);
    std::printf("%d %s\n", code, result);
    hexlm_free(result);
  }
  hexlm_destroy(client);
  return code == HEXLM_OK ? 0 : 1;
}
`

const guideCSharpExample = `using System;
using HexLM;

var created = HexlmClient.Create(new HexlmConfig
{
    ServerUrl = "https://lm.example.com",
    SoftwareId = "YOUR_SOFTWARE_ID",
    VersionId = "YOUR_VERSION_ID",
    VersionKey = "hlmv1:YOUR_VERSION_KEY",
    AppVersion = "1.0.0",
});
if (!created.Ok)
{
    Console.WriteLine(created.Error);
    return;
}

using var client = created.Value;
client.MessageReceived += (_, m) => Console.WriteLine(m.Content);

var resumed = await client.ResumeAsync();
if (resumed.Error?.Code == "sign_in_required")
{
    // 显示登录界面，拿到账号与密码后：
    resumed = await client.SignInAccountAsync("alice", "password");
}
if (!resumed.Ok)
{
    Console.WriteLine(resumed.Error);
    return;
}

var spent = await client.SpendCoinsAsync(10);
Console.WriteLine(spent.Ok ? $"余额 {spent.Value}" : spent.Error!.ToString());
`

const guidePythonExample = `from hexlm import HexlmClient, HexlmConfig, HexlmError

config = HexlmConfig(
    server_url="https://lm.example.com",
    software_id="YOUR_SOFTWARE_ID",
    version_id="YOUR_VERSION_ID",
    version_key="hlmv1:YOUR_VERSION_KEY",
    app_version="1.0.0",
)

with HexlmClient(config) as client:
    client.on_message = lambda m: print(m.content)
    try:
        client.resume()
    except HexlmError as e:
        if e.code != "sign_in_required":
            raise
        # 显示登录界面，拿到账号与密码后：
        client.sign_in_account("alice", "password")
    print("余额", client.spend_coins(10))
`

// GetGuideDocs answers the integration guide: the steps from an empty console to a working
// terminal, one example per SDK, and the questions owners ask first.
func GetGuideDocs(c *gin.Context) {
	steps := []gin.H{
		{"id": 1, "title": "建软件线与版本", "desc": "在「应用配置」页建好软件线，记下软件线 ID；在「版本管理」里发布版本，复制版本 ID 与版本公钥（hlmv1: 开头）。要推升级，再登记代码签名公钥。", "icon": "Package"},
		{"id": 2, "title": "下载 SDK", "desc": "在「SDK 下载」页按语言下载，Go 也可以 go get。32 位宿主用 x86 的 DLL 或 wheel。", "icon": "Download"},
		{"id": 3, "title": "填配置建客户端", "desc": "把服务地址、软件线 ID、版本 ID 与版本公钥写进配置，每个运行实例建一个客户端；同一台电脑多开时，各实例自动共用一个会话。", "icon": "Settings"},
		{"id": 4, "title": "恢复或登录", "desc": "启动先恢复会话；提示需要登录时再显示登录界面，用账号、卡密、扫码或硬件狗登录。续签、心跳与断线重建都由 SDK 完成。", "icon": "LogIn"},
		{"id": 5, "title": "调用功能", "desc": "兑换卡密、扣点、云变量、云函数凭证、托管文件、店内购买都各是一个方法；写操作自带幂等编号，重试不会重复执行。", "icon": "Puzzle"},
		{"id": 6, "title": "发版与升级", "desc": "后台发布新版本后，用检查升级拿到升级信息，先核验清单签名再显示给用户，下载安装包时 SDK 会校验大小与摘要。", "icon": "Rocket"},
	}

	codeExamples := make([]gin.H, 0, len(guideExamples))
	for _, example := range guideExamples {
		codeExamples = append(codeExamples, gin.H{
			"id": example.id, "language": example.language, "title": example.title, "code": example.code,
		})
	}

	faqs := []gin.H{
		{
			"question": "版本公钥和代码签名公钥有什么区别？",
			"answer":   "版本公钥（hlmv1: 开头）认的是这一版程序，SDK 用它跟服务端建会话，构建时整串写进配置；代码签名公钥用来核验升级清单的签名，只有要推升级时才需要。",
		},
		{
			"question": "要推升级，清单怎么签？",
			"answer":   "用随服务端发布包提供的签名工具 hexlm-codesign：keygen 生成密钥，把打出的公钥登记到「版本管理」的代码签名卡；每发一版，在版本行点「交清单」复制签名命令，补上下载直链与安装包运行 sign，再把生成的 manifest.json 与 manifest.sig 交上来。私钥只留在自己电脑上，丢了就要换钥发新版本。",
		},
		{
			"question": "同一台电脑开多个实例算几台设备？",
			"answer":   "同一软件线的多个实例共用一个会话，只算一台设备；最后一个实例退出时会话结束，下次启动用本机保存的凭据恢复，不用重新登录。",
		},
		{
			"question": "设备名额满了怎么办？",
			"answer":   "登录会返回状态码 30。问过用户后带上「同意换机」重新登录，会顶掉最早的那台设备；也可以用换机卡登录。",
		},
		{
			"question": "没网的时候还能用吗？",
			"answer":   "只有硬件狗登录的身份有离线宽限：在服务端给的时间窗内、本机时钟没被调回去时可以继续用。账号与卡密登录要能连上服务端。",
		},
		{
			"question": "易语言、Delphi 能接吗？",
			"answer":   "能。直接调 hexlm.dll 的 C 接口：建客户端、调用、销毁、释放字符串几个导出函数，x86 用 stdcall，入参与结果都是 JSON，声明见 C++ 包里的 hexlm.h。",
		},
		{
			"question": "心跳和续签要自己写吗？",
			"answer":   "不用。心跳间隔与会话寿命由服务端随会话下发，SDK 自己续签、心跳和断线重建；宿主只处理会话结束的回调，比如被踢下线或版本被停用时提示用户。",
		},
	}

	c.JSON(http.StatusOK, gin.H{
		"steps":         steps,
		"code_examples": codeExamples,
		"faqs":          faqs,
	})
}
