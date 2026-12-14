# iEcho 插件

[English](README.md) · [简体中文](README.zh-CN.md) · 新加坡简体 · [台湾繁体](README.zh-TW.md) · [香港繁体](README.zh-HK.md)

本仓库存放 iEcho 的官方插件和 Go 插件 SDK。插件与 iEcho 本体分开发布：每个插件有自己的版本号和
更新日志，推送标签后单独发布到本仓库的 GitHub Release。插件服务（`iecho-plugins` 镜像）、插件协议和
后台安装功能属于 iEcho 本体，说明见 iEcho 仓库的 `docs/PLUGINS.zh-SG.md`。

| 插件 | 说明 |
| --- | --- |
| [HelloWorld](helloworld/README.zh-SG.md) | 示例插件，在管理顶栏显示一句话，可用作开发模板 |
| [Comment2MailGun](comment2mailgun/README.zh-SG.md) | 电邮通知插件，用 MailGun 发送评论和回复提醒 |
| [Comment2Telegram](comment2telegram/README.zh-SG.md) | 消息通知插件，用 Telegram 机器人推送新评论 |
| [Comment2SMTP](comment2smtp/README.zh-SG.md) | 电邮通知插件，用 SMTP 发送评论和回复提醒 |

## 兼容性

每个插件在 `plugin.toml` 中声明 `requires`（需要的最低 iEcho 版本）和 `api`（插件协议版本，目前为 1）。
安装时插件服务会核对这两项，不符合的包列在“无法加载的插件”中。Release 说明末尾也写有这两项，下载前请先确认
与部署的 iEcho 匹配。

本仓库建立之前发布的版本（HelloWorld、Comment2MailGun、Comment2Telegram 1.0.2 及以前，Comment2SMTP
0.1.1 及以前）仍在 iEcho 仓库的 Release 中，标签同样是 `plugin/<id>/vX.Y.Z`，下载地址不变；iEcho 仓库是
私有的，下载需要能读取它的 GitHub Token。

## 下载与安装

后台“控制台 → 插件 → 在线安装”可以直接填写 Release 附件地址安装，例如：

```text
https://github.com/vndroid/iecho-plugins/releases/download/plugin/helloworld/v1.0.3/helloworld-1.0.3-linux-amd64.tar.gz
```

也可以先下载再安装。`download.sh` 只依赖 wget（GNU）、jq 和 sha256sum，可以单独复制到服务器使用。
它按标签 `plugin/<id>/v<版本>` 下载本机架构的包和校验清单到当前目录并校验；参数依次为插件 id 和版本，
`ARCH=amd64|arm64` 可指定架构。本仓库是公开的，不需要令牌；从私有仓库下载时设置 `GITHUB_TOKEN`，
`REPO` 可改仓库。缺少命令、标签不存在、附件缺失、校验失败时都会报错退出（退出码 1），不会留下不完整的文件：

```sh
sh download.sh                                   # helloworld 1.0.3
sh download.sh comment2mailgun 1.0.3
ARCH=arm64 sh download.sh comment2telegram v1.0.3
```

装有 GitHub CLI 时也可以用 `gh` 下载：

```sh
gh release download plugin/helloworld/v1.0.3 --repo vndroid/iecho-plugins \
  --pattern '*-linux-amd64.tar.gz' --pattern '*-SHA256SUMS'
grep -- '-linux-amd64.tar.gz$' helloworld-1.0.3-SHA256SUMS | sha256sum -c -
```

校验成功后，在 iEcho 的 Compose 部署目录安装：

```sh
docker compose exec -T plugins iecho-plugin install < helloworld-1.0.3-linux-amd64.tar.gz
```

## 构建

需要 Go 1.26 或以上（发布时用 `.go-version` 写明的 Go 版本的最新补丁版，与 iEcho 插件服务镜像相同）。

```sh
./build.sh helloworld            # 生成 amd64 和 arm64 两个包
./build.sh helloworld arm64      # 只生成一个
```

脚本先运行插件的 `go vet` 和测试，再静态编译，生成 `dist/<id>-<version>-linux-<arch>.tar.gz`，包内有
`plugin.toml`、程序、可选的 `locales/` 和 `README.md`。

## 开发插件

Go 插件可以使用 `sdk/`，只需要提供设置的处理和钩子：

```go
sdk.Main(sdk.Plugin{
	Configure: func(settings json.RawMessage) error { … },
	Hooks:     map[string]sdk.Hook{"admin_nav": adminNav},
	Events:    map[string]sdk.Event{"comment_submitted": notify},
})
```

各插件用 `replace iecho.local/plugins/sdk => ../sdk` 引用本仓库的 SDK。`helloworld/` 是完整的例子，
也是新插件的模板。插件包格式、钩子、事件和协议细节见 iEcho 仓库的 `docs/PLUGINS.zh-SG.md`。
其他语言只要按协议在插件服务提供的 Unix socket 上提供 HTTP 即可。

`sdk/` 的改动会影响所有插件，需要各自升版本、打标签后才会进入发布的包。

## 发布插件版本

修改插件时不改版本号：`<id>/plugin.toml` 的 `version`、`requires`，以及说明里的版本、兼容版本和安装包文件名，
都保持为已发布版本的内容。改动记在 `<id>/CHANGELOG*.md`（五种语言）顶部的未发布小节（英文 `## Unreleased`，
zh-CN、zh-SG `## 未发布`，zh-TW `## 未發布`，zh-HK `## 未發佈`），条目格式为 `* （分类）……；`。版本号只在发布时改：

1. 提高 `<id>/plugin.toml` 的 `version`，协议或插件服务要求变化时同步改 `api`、`requires`，说明随之更新；
2. 把 `<id>/CHANGELOG*.md` 的未发布小节改为 `## vX.Y.Z - *YYYY-MM-DD*`；英文版缺少该小节时 workflow 失败；
3. 每个插件单独提交一次，标题为 `chore(<id>): 发布 X.Y.Z`，正文汇总列出自上一版以来本次发布的全部变化；
4. 给该提交打标签并推送：`git tag -s plugin/<id>/vX.Y.Z -m plugin/<id>/vX.Y.Z && git push origin plugin/<id>/vX.Y.Z`。

推送标签后，`release-plugins` workflow 核对标签中的 id、版本与 `plugin.toml` 一致，测试 SDK 与该插件，
编译 Linux amd64、arm64 两种架构的包，上传到同名 GitHub Release，另附 `<id>-<版本>-SHA256SUMS` 校验清单。
说明取自 `<id>/CHANGELOG.md` 中对应版本的小节，末尾附上 `requires` 与 `api`。插件 Release 都不标为 Latest。
已有标签可在 Actions → release-plugins → Run workflow 中填写 `tag` 补发；手动运行使用默认分支上的
workflow，但始终检出标签处的源代码。已存在的 Release 保留原有说明，重跑只覆盖同名附件。
