# Comment2MailGun：電子郵件通知

透過 Mailgun API 發送電子郵件通知：有新留言時通知作者，留言收到回覆時提醒留言者。

- **外掛 ID**：`comment2mailgun`（版本 1.0.4）
- **作者**：[Pain](https://github.com/vndroid)
- **上游**：<https://github.com/vndroid/Comment2MailGun>

---

## 1. 投遞架構與通知

新留言（公開提交、XML-RPC 留言或管理員回覆）提交後，後端在背景工作佇列登記 `comment_submitted` 事件，非同步把投遞交給外掛常駐程式。訪客不會感受到提交延遲。

- **作者通知**：依留言狀態開關觸發（「已核准／待審／垃圾」，預設為前兩項）。投遞到設定的收件電子郵件，否則退回文章作者的帳號電子郵件。已驗證作者的留言絕不會觸發自我通知。
- **訪客回覆通知**：回覆已核准且父留言也是已核准狀態時，通知原留言者。未核准或被隔離的電子郵件地址絕不會收到訊息。待審回覆之後在後台獲准時，同樣會發送通知（只發一次）。
- **去重**：投遞回執記錄在 `/plugins/.data/comment2mailgun/sent.json`（保留 7 天），以免工作行程暫時重試時重複發送。

---

## 2. 伺服器端速率限制

在滾動的 24 小時投遞視窗上強制持久節流：
1. **每位收件者間隔**：對同一電子郵件地址連續回覆通知之間的最短延遲（預設：600 秒）。
2. **全站每小時上限**：全站發送上限（預設：每小時 200 封電子郵件）。
3. **每個來源每小時上限**：每個來源 IP 或已驗證使用者的發送上限（預設：每小時 20 封電子郵件）。

---

## 3. 設定與驗證

在**控制台 → 外掛 → Comment2MailGun** 下設定：
- **測試設定**：以 Mailgun 測試模式（`o:testmode`）觸發測試訊息來驗證 API 憑證，驗證區域路由（`api.mailgun.net` 與 `api.eu.mailgun.net`），不發送計費電子郵件。
- **範本變數**：主旨列支援 `{site}` 與 `{title}`。留言者暱稱會安全跳脫。包含選用的 Hitokoto 引言整合（逾時 5 秒）。

---

## 4. 組建與安裝

```bash
# 編譯外掛套件
./build.sh comment2mailgun

# 安裝到正在執行的外掛容器
docker compose exec -T plugins iecho-plugin install < dist/comment2mailgun-1.0.4-linux-amd64.tar.gz
```
