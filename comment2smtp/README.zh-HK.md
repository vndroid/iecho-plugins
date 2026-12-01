# Comment2SMTP：SMTP 電郵通知

通過標準 SMTP 發送評論和回覆電郵通知，不再依賴第三方雲端交易電郵提供方。

- **插件 ID**：`comment2smtp`（版本 0.1.1）
- **作者**：[Pain](https://github.com/vndroid)
- **相容性**：iEcho 1.2.17+

---

## 1. SMTP 傳輸與安全

- **加密**：支援 **STARTTLS**（通常為連接埠 587）和**隱式 TLS**（通常為連接埠 465）。兩者都要求 TLS 1.2+，並強制嚴格的證書主機名驗證，不允許降級。
- **認證**：在加密的 TLS 通道上支援 PLAIN 和 LOGIN 機制。受信任的中繼伺服器可以停用認證，同時仍強制 TLS。
- **憑據安全**：SMTP 密碼在後台控制台使用遮罩的密鑰輸入，跨儲存保留。
- **連接診斷**：「測試配置」按鈕驗證 TLS 握手、認證質詢和 NOOP 指令，不發送測試電郵，也不執行 `DATA`。

---

## 2. 通知規則與投遞保障

- **作者提醒**：由「已核准／待審／垃圾」開關控制（預設為前兩項）。投遞到指定收件人或文章作者帳户的電郵地址。
- **訪客回覆提醒**：只在回覆和父評論都已核准時發送。未核准或垃圾地址絕不會收到訊息。
- **去重**：回執持久化在 `/plugins/.data/comment2smtp/sent.json`（保留 7 天），並按站點、投遞 ID、類別和收件地址索引。
- **故障恢復**：瞬態網絡異常和 SMTP 4xx 錯誤最多重試 4 次（間隔 1、5 和 30 分鐘）。永久性 5xx 錯誤標記為明確失敗，不再重試。

---

## 3. 組建與安裝

```bash
# 編譯二進制包
plugins/build.sh comment2smtp

# 安裝到正在運行的插件容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2smtp-0.1.1-linux-amd64.tar.gz
```
