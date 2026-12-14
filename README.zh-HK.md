# iEcho 插件

[English](README.md) · [简体中文](README.zh-CN.md) · [新加坡简体](README.zh-SG.md) · [台灣繁體](README.zh-TW.md) · 香港繁體

本儲存庫存放 iEcho 的官方插件和 Go 插件 SDK。插件與 iEcho 本體分開發佈：每個插件有自己的版本號和
更新日誌，推送標籤後單獨發佈到本儲存庫的 GitHub Release。插件服務（`iecho-plugins` 映像）、插件協議和
後台安裝功能屬於 iEcho 本體，説明見 iEcho 儲存庫的 `docs/PLUGINS.zh-HK.md`。

| 插件 | 説明 |
| --- | --- |
| [HelloWorld](helloworld/README.zh-HK.md) | 示範插件，在後台頂欄顯示一句話，可用作開發範本 |
| [Comment2MailGun](comment2mailgun/README.zh-HK.md) | 電郵通知插件，透過 MailGun 發送評論及回覆提示 |
| [Comment2Telegram](comment2telegram/README.zh-HK.md) | 訊息通知插件，透過 Telegram 機械人推送新評論 |
| [Comment2SMTP](comment2smtp/README.zh-HK.md) | 電郵通知插件，透過 SMTP 發送評論及回覆提示 |

## 相容性

每個插件在 `plugin.toml` 中聲明 `requires`（需要的最低 iEcho 版本）和 `api`（插件協議版本，目前為 1）。
安裝時插件服務會核對這兩項，不符合的套件會列在「無法載入的插件」中。Release 説明末尾亦寫有這兩項，下載前請先
確認與部署的 iEcho 相符。

本儲存庫建立之前發佈的版本（HelloWorld、Comment2MailGun、Comment2Telegram 1.0.2 及以前，Comment2SMTP
0.1.1 及以前）仍在 iEcho 儲存庫的 Release 中，標籤同樣是 `plugin/<id>/vX.Y.Z`，下載地址不變；iEcho 儲存庫
是私人的，下載需要能讀取它的 GitHub 權杖。

## 下載與安裝

後台「控制台 → 插件 → 在線安裝」可以直接填入 Release 附件地址安裝，例如：

```text
https://github.com/vndroid/iecho-plugins/releases/download/plugin/helloworld/v1.0.3/helloworld-1.0.3-linux-amd64.tar.gz
```

亦可以先下載再安裝。`download.sh` 只依賴 wget（GNU）、jq 和 sha256sum，可以單獨複製到伺服器使用。
它按標籤 `plugin/<id>/v<版本>` 把本機架構的套件和校驗清單下載到目前目錄並校驗；參數依次為插件 id 和版本，
`ARCH=amd64|arm64` 可指定架構。本儲存庫是公開的，不需要權杖；從私人儲存庫下載時設定 `GITHUB_TOKEN`，
`REPO` 可改儲存庫。缺少指令、標籤不存在、附件缺失、校驗失敗時都會報錯結束（結束碼 1），不會留下不完整的檔案：

```sh
sh download.sh                                   # helloworld 1.0.3
sh download.sh comment2mailgun 1.0.3
ARCH=arm64 sh download.sh comment2telegram v1.0.3
```

裝有 GitHub CLI 時亦可以用 `gh` 下載：

```sh
gh release download plugin/helloworld/v1.0.3 --repo vndroid/iecho-plugins \
  --pattern '*-linux-amd64.tar.gz' --pattern '*-SHA256SUMS'
grep -- '-linux-amd64.tar.gz$' helloworld-1.0.3-SHA256SUMS | sha256sum -c -
```

校驗成功後，在 iEcho 的 Compose 部署目錄安裝：

```sh
docker compose exec -T plugins iecho-plugin install < helloworld-1.0.3-linux-amd64.tar.gz
```

## 組建

需要 Go 1.26 或以上（發佈時用 `.go-version` 寫明的 Go 版本的最新修補版，與 iEcho 插件服務映像相同）。

```sh
./build.sh helloworld            # 產生 amd64 和 arm64 兩個套件
./build.sh helloworld arm64      # 只產生一個
```

腳本先執行插件的 `go vet` 和測試，再靜態編譯，產生 `dist/<id>-<version>-linux-<arch>.tar.gz`，套件內有
`plugin.toml`、程式、可選的 `locales/` 和 `README.md`。

## 開發插件

Go 插件可以使用 `sdk/`，只需要提供設定的處理和掛鉤：

```go
sdk.Main(sdk.Plugin{
	Configure: func(settings json.RawMessage) error { … },
	Hooks:     map[string]sdk.Hook{"admin_nav": adminNav},
	Events:    map[string]sdk.Event{"comment_submitted": notify},
})
```

各插件以 `replace iecho.local/plugins/sdk => ../sdk` 引用本儲存庫的 SDK。`helloworld/` 是完整的例子，
亦是新插件的範本。插件套件格式、掛鉤、事件和協議細節見 iEcho 儲存庫的 `docs/PLUGINS.zh-HK.md`。
其他語言只要按協議在插件服務提供的 Unix socket 上提供 HTTP 即可。

`sdk/` 的改動會影響所有插件，需要各自提高版本、加上標籤後才會納入發佈的套件。

## 發佈插件版本

修改插件時不改版本號：`<id>/plugin.toml` 的 `version`、`requires`，以及說明中的版本、相容性和安裝套件檔名，
都維持已發佈版本的內容。改動記在 `<id>/CHANGELOG*.md`（五種語言）頂部的未發佈小節（英文 `## Unreleased`，
zh-CN、zh-SG `## 未发布`，zh-TW `## 未發布`，zh-HK `## 未發佈`），項目格式為 `* （分類）……；`。版本號只在發佈時修改：

1. 提高 `<id>/plugin.toml` 的 `version`，協議或插件服務要求改變時同步修改 `api`、`requires`，說明隨之更新；
2. 將 `<id>/CHANGELOG*.md` 的未發佈小節改為 `## vX.Y.Z - *YYYY-MM-DD*`；英文版缺少該小節時工作流程會失敗；
3. 每個插件單獨提交一次，標題為 `chore(<id>): 发布 X.Y.Z`，內文彙整列出自上一版以來本次發佈的全部改動；
4. 為該提交加上標籤並推送：`git tag -s plugin/<id>/vX.Y.Z -m plugin/<id>/vX.Y.Z && git push origin plugin/<id>/vX.Y.Z`。

推送標籤後，`release-plugins` 工作流程會核對標籤中的 id、版本與 `plugin.toml` 一致，測試 SDK 與該插件，
編譯 Linux amd64、arm64 兩種架構的套件，上傳到同名 GitHub Release，並附上 `<id>-<版本>-SHA256SUMS`
校驗清單。説明取自 `<id>/CHANGELOG.md` 中對應版本的小節，末尾附上 `requires` 與 `api`。插件 Release
都不標為 Latest。現有標籤可在 Actions → release-plugins → Run workflow 中填入 `tag` 重新發佈；手動執行
使用預設分支上的工作流程，但一律取出標籤處的原始碼。現有的 Release 保留原有説明，重新執行只覆寫同名附件。
