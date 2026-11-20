# Comment2Telegram：Telegram 通知

把實時評論和回覆通知以簡潔的 MarkdownV2 推送到 Telegram 個人、群組或頻道：

```
新評論 · 文章標題（連結到評論）
用戶名稱：評論者暱稱
電郵地址：評論者電郵地址
評論：評論內容
```

- **插件 ID**：`comment2telegram`（版本 1.0.1）
- **作者**：[Pain](https://github.com/vndroid)
- **引擎**：官方 Telegram [Bot API](https://core.telegram.org/bots/api)（`sendMessage`）

---

## 1. Telegram 機械人設定

1. **建立機械人**：在 Telegram 上向 [@BotFather](https://t.me/BotFather) 發訊息並發送 `/newbot`，以生成 Bot Token。
2. **確定目標 Chat ID**：
   - **私聊**：向你的機械人發送 `/start`，然後查詢 `https://api.telegram.org/bot<Token>/getUpdates` 以找到你的數字用戶 ID。
   - **群組與超級群組**：把機械人加進群組（超級群組 ID 以 `-100` 開頭）。
   - **頻道**：把機械人加為具有發帖權限的管理員（公開頻道可以使用 `@channel_username`）。
3. **驗證設定**：在**控制台 → 插件**下啟用插件，輸入憑據，並點擊「測試配置」。

---

## 2. 通知流水線與功能

- **異步任務隊列**：評論提交後，後端把 `comment_submitted` 事件入隊，把投遞卸給插件守護進程，不給訪客提交增加延遲。
- **投遞範圍**：通過「已核准／待審／垃圾」狀態開關控制。未核准的評論在訊息標頭顯示待審狀態標籤。
- **話題支持**：通過可選的**話題 ID**設定，完全兼容 Telegram 超級群組中的論壇話題。
- **靜音投遞**：支持「靜音推送」開關，投遞通知時不發出聲音提醒。
- **代理支持**：當 `api.telegram.org` 受網絡防火牆限制時，配置出站 SOCKS5 或 HTTP／HTTPS 代理，或指定自定義 Bot API 接口。
- **去重**：投遞回執記錄在 `/plugins/.data/comment2telegram/sent.json`（保留 7 天），防止重試時重複發送。

---

## 3. 組建與安裝

```bash
# 編譯插件包
plugins/build.sh comment2telegram

# 安裝到正在運行的插件容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2telegram-1.0.1-linux-amd64.tar.gz
```
