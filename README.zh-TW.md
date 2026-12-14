# iEcho 外掛

[English](README.md) · [简体中文](README.zh-CN.md) · [新加坡简体](README.zh-SG.md) · 台灣繁體 · [香港繁體](README.zh-HK.md)

本儲存庫存放 iEcho 的官方外掛和 Go 外掛 SDK。外掛與 iEcho 本體分開發布：每個外掛有自己的版本號和
更新日誌，推送標籤後單獨發布到本儲存庫的 GitHub Release。外掛服務（`iecho-plugins` 映像）、外掛協定和
後台安裝功能屬於 iEcho 本體，說明見 iEcho 儲存庫的 `docs/PLUGINS.zh-TW.md`。

| 外掛 | 說明 |
| --- | --- |
| [HelloWorld](helloworld/README.zh-TW.md) | 範例外掛，在後台頂端列顯示一句話，可作為開發範本 |
| [Comment2MailGun](comment2mailgun/README.zh-TW.md) | 郵件通知外掛，透過 MailGun 寄送留言與回覆通知 |
| [Comment2Telegram](comment2telegram/README.zh-TW.md) | 訊息通知外掛，透過 Telegram 機器人推送新留言 |
| [Comment2SMTP](comment2smtp/README.zh-TW.md) | 郵件通知外掛，透過 SMTP 寄送留言與回覆通知 |

## 相容性

每個外掛在 `plugin.toml` 中宣告 `requires`（需要的最低 iEcho 版本）和 `api`（外掛協定版本，目前為 1）。
安裝時外掛服務會核對這兩項，不符合的套件會列在「無法載入的外掛」中。Release 說明末尾也寫有這兩項，下載前請先
確認與部署的 iEcho 相符。

本儲存庫建立之前發布的版本（HelloWorld、Comment2MailGun、Comment2Telegram 1.0.2 及以前，Comment2SMTP
0.1.1 及以前）仍在 iEcho 儲存庫的 Release 中，標籤同樣是 `plugin/<id>/vX.Y.Z`，下載網址不變；iEcho 儲存庫
是私人的，下載需要能讀取它的 GitHub 權杖。

## 下載與安裝

後台「控制台 → 外掛 → 線上安裝」可以直接填入 Release 附件網址安裝，例如：

```text
https://github.com/vndroid/iecho-plugins/releases/download/plugin/helloworld/v1.0.3/helloworld-1.0.3-linux-amd64.tar.gz
```

也可以先下載再安裝。`download.sh` 只相依 wget（GNU）、jq 和 sha256sum，可以單獨複製到伺服器使用。
它依標籤 `plugin/<id>/v<版本>` 把本機架構的套件和總和檢查碼清單下載到目前目錄並驗證；引數依序為外掛 id 和
版本，`ARCH=amd64|arm64` 可指定架構。本儲存庫是公開的，不需要權杖；從私人儲存庫下載時設定
`GITHUB_TOKEN`，`REPO` 可改儲存庫。缺少命令、標籤不存在、附件缺失、驗證失敗時都會報錯結束（結束碼 1），
不會留下不完整的檔案：

```sh
sh download.sh                                   # helloworld 1.0.3
sh download.sh comment2mailgun 1.0.3
ARCH=arm64 sh download.sh comment2telegram v1.0.3
```

裝有 GitHub CLI 時也可以用 `gh` 下載：

```sh
gh release download plugin/helloworld/v1.0.3 --repo vndroid/iecho-plugins \
  --pattern '*-linux-amd64.tar.gz' --pattern '*-SHA256SUMS'
grep -- '-linux-amd64.tar.gz$' helloworld-1.0.3-SHA256SUMS | sha256sum -c -
```

驗證成功後，在 iEcho 的 Compose 部署目錄安裝：

```sh
docker compose exec -T plugins iecho-plugin install < helloworld-1.0.3-linux-amd64.tar.gz
```

## 組建

需要 Go 1.26 以上（發布時用 `.go-version` 寫明的 Go 版本的最新修補版，與 iEcho 外掛服務映像相同）。

```sh
./build.sh helloworld            # 產生 amd64 和 arm64 兩個套件
./build.sh helloworld arm64      # 只產生一個
```

指令碼先執行外掛的 `go vet` 和測試，再靜態編譯，產生 `dist/<id>-<version>-linux-<arch>.tar.gz`，套件內有
`plugin.toml`、程式、選用的 `locales/` 和 `README.md`。

## 開發外掛

Go 外掛可以使用 `sdk/`，只需要提供設定的處理和掛鉤：

```go
sdk.Main(sdk.Plugin{
	Configure: func(settings json.RawMessage) error { … },
	Hooks:     map[string]sdk.Hook{"admin_nav": adminNav},
	Events:    map[string]sdk.Event{"comment_submitted": notify},
})
```

各外掛以 `replace iecho.local/plugins/sdk => ../sdk` 引用本儲存庫的 SDK。`helloworld/` 是完整的範例，
也是新外掛的範本。外掛套件格式、掛鉤、事件和協定細節見 iEcho 儲存庫的 `docs/PLUGINS.zh-TW.md`。
其他語言只要依協定在外掛服務提供的 Unix socket 上提供 HTTP 即可。

`sdk/` 的變更會影響所有外掛，需要各自提高版本、加上標籤後才會納入發布的套件。

## 發布外掛版本

修改外掛時不改版本號：`<id>/plugin.toml` 的 `version`、`requires`，以及說明中的版本、相容性和安裝套件檔名，
都維持已發布版本的內容。變更記在 `<id>/CHANGELOG*.md`（五種語言）頂端的未發布小節（英文 `## Unreleased`，
zh-CN、zh-SG `## 未发布`，zh-TW `## 未發布`，zh-HK `## 未發佈`），項目格式為 `* （分類）……；`。版本號只在發布時修改：

1. 提高 `<id>/plugin.toml` 的 `version`，協定或外掛服務要求變更時同步修改 `api`、`requires`，說明隨之更新；
2. 將 `<id>/CHANGELOG*.md` 的未發布小節改為 `## vX.Y.Z - *YYYY-MM-DD*`；英文版缺少該小節時工作流程會失敗；
3. 每個外掛單獨提交一次，標題為 `chore(<id>): 发布 X.Y.Z`，內文彙整列出自上一版以來本次發布的全部變更；
4. 為該提交加上標籤並推送：`git tag -s plugin/<id>/vX.Y.Z -m plugin/<id>/vX.Y.Z && git push origin plugin/<id>/vX.Y.Z`。

推送標籤後，`release-plugins` 工作流程會核對標籤中的 id、版本與 `plugin.toml` 一致，測試 SDK 與該外掛，
編譯 Linux amd64、arm64 兩種架構的套件，上傳到同名 GitHub Release，並附上 `<id>-<版本>-SHA256SUMS`
總和檢查碼清單。說明擷取自 `<id>/CHANGELOG.md` 中對應版本的小節，末尾附上 `requires` 與 `api`。外掛
Release 都不標為 Latest。既有標籤可在 Actions → release-plugins → Run workflow 中填入 `tag` 重新發布；
手動執行使用預設分支上的工作流程，但一律取出標籤處的原始碼。既有的 Release 保留原有說明，重新執行只覆寫
同名附件。
