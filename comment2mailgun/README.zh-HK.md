# Comment2MailGun：電郵通知

通過 Mailgun API 發送電郵通知：通知作者有新評論，並在評論者的發言收到回覆時提醒他們。

- **插件 ID**：`comment2mailgun`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **上游**：<https://github.com/vndroid/Comment2MailGun>

---

## 1. 投遞架構與通知

新評論（公開提交、XML-RPC 評論或管理員回覆）提交後，後端在後台任務隊列中登記 `comment_submitted` 事件，把投遞異步委託給插件守護進程。訪客不會感到提交延遲。

- **作者通知**：按評論狀態開關觸發（「已核准／待審／垃圾」，預設為前兩項）。投遞到所配置的收件電郵地址，否則回退到文章作者帳户的電郵地址。已認證作者的評論絕不會觸發自我通知。
- **訪客回覆通知**：當回覆已核准且父評論也處於已核准狀態時，通知原評論者。未核准或被隔離的電郵地址絕不會收到訊息。待審回覆之後在後台獲准時，同樣會發送通知（只發一次）。
- **去重**：投遞回執記錄在 `/plugins/.data/comment2mailgun/sent.json`（保留 7 天），防止瞬態 worker 重試時重複發送。

---

## 2. 伺服器端速率限制

在滾動 24 小時投遞視窗上執行持久節流：
1. **每位收件人間隔**：向同一電郵地址連續發送回覆通知的最短延遲（預設：600 秒）。
2. **全局每小時上限**：全站發送上限（預設：每小時 200 封）。
3. **每個來源每小時上限**：每個來源 IP 或已認證用户的發送上限（預設：每小時 20 封）。

---

## 3. 配置與驗證

在**控制台 → 插件 → Comment2MailGun** 下配置：
- **測試配置**：通過在 Mailgun 測試模式（`o:testmode`）觸發測試訊息來驗證 API 憑據，驗證區域路由（`api.mailgun.net` 與 `api.eu.mailgun.net`），而不發送計費電郵。
- **模板變量**：主旨行支援 `{site}` 和 `{title}`。評論者暱稱會被安全轉義。包含可選的一言（Hitokoto）集成（5 秒超時）。

---

## 4. 組建與安裝

```bash
# 編譯插件包
./build.sh comment2mailgun

# 安裝到正在運行的插件容器
docker compose exec -T plugins iecho-plugin install < dist/comment2mailgun-1.0.3-linux-amd64.tar.gz
```
