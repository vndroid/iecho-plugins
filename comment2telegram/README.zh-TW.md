# Comment2Telegram：Telegram 通知

把即時留言與回覆通知以簡潔的 MarkdownV2 推送到 Telegram 個人、群組或頻道：

```
新留言 · 文章標題（連結到留言）
使用者名稱：留言者暱稱
電子郵件：留言者電子郵件
留言：留言內容
```

- **外掛 ID**：`comment2telegram`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **引擎**：官方 Telegram [Bot API](https://core.telegram.org/bots/api)（`sendMessage`）

---

## 1. Telegram 機器人設定

1. **建立機器人**：在 Telegram 向 [@BotFather](https://t.me/BotFather) 傳送訊息，並發送 `/newbot` 以產生 Bot Token。
2. **確定目標 Chat ID**：
   - **私人聊天**：向你的機器人發送 `/start`，然後查詢 `https://api.telegram.org/bot<Token>/getUpdates` 以找到你的數字使用者 ID。
   - **群組與超級群組**：把機器人加入群組（超級群組 ID 以 `-100` 開頭）。
   - **頻道**：把機器人加為具有發文權限的管理員（公開頻道可以使用 `@channel_username`）。
3. **驗證設定**：在**控制台 → 外掛**啟用外掛，輸入憑證，並點選「測試設定」。

---

## 2. 通知管線與功能

- **非同步工作佇列**：留言提交後，後端把 `comment_submitted` 事件排入佇列，把投遞交給外掛常駐程式，不增加訪客提交的延遲。
- **投遞範圍**：由「已核准／待審／垃圾」狀態開關控制。未核准的留言會在訊息標頭顯示待審狀態標籤。
- **狀態變化與修改推送**（預設關閉）：「推送：留言狀態變化」在留言於已核准、待審、垃圾之間切換時推送，標題寫明原狀態與新狀態（`comment_status_changed`）；「推送：留言正文被修改」推送修改者及修改前後的正文（`comment_edited`）。兩者不受上述狀態開關影響（狀態開關只針對新留言），引用一律不推送。
- **討論串與主題支援**：透過選用的**主題 ID**設定，完整相容 Telegram 超級群組中的論壇主題。
- **靜音投遞**：支援「靜音推送」開關，投遞通知時不發出聲音提醒。
- **代理支援**：當 `api.telegram.org` 受網路防火牆限制時，設定對外的 SOCKS5 或 HTTP／HTTPS 代理，或指定自訂 Bot API 端點。
- **去重**：投遞回執記錄在 `/plugins/.data/comment2telegram/sent.json`（保留 7 天），以免重試時重複發送。

---

## 3. 組建與安裝

```bash
# 編譯外掛套件
./build.sh comment2telegram

# 安裝到正在執行的外掛容器
docker compose exec -T plugins iecho-plugin install < dist/comment2telegram-1.1.0-linux-amd64.tar.gz
```
