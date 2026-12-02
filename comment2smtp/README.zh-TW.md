# Comment2SMTP：SMTP 電子郵件通知

透過標準 SMTP 發送留言與回覆電子郵件通知，不必依賴第三方雲端交易型電子郵件提供者。

- **外掛 ID**：`comment2smtp`（版本 0.1.1）
- **作者**：[Pain](https://github.com/vndroid)
- **相容性**：iEcho 1.2.17+

---

## 1. SMTP 傳輸與安全

- **加密**：支援 **STARTTLS**（通常為連接埠 587）與**隱含 TLS**（通常為連接埠 465）。兩者都需要 TLS 1.2+，並強制嚴格的憑證主機名稱驗證，不降級。
- **驗證**：在加密的 TLS 通道上支援 PLAIN 與 LOGIN 機制。受信任的轉送伺服器可以停用驗證，同時仍強制 TLS。
- **憑證安全**：SMTP 密碼在管理控制台使用遮罩的秘密金鑰輸入，儲存時保留。
- **連線診斷**：「測試設定」按鈕驗證 TLS 交握、驗證挑戰與 NOOP 命令，不發送測試電子郵件，也不執行 `DATA`。

---

## 2. 通知規則與投遞防護

- **作者提醒**：由「已核准／待審／垃圾」開關控制（預設為前兩項）。投遞到指定收件者或文章作者的帳號電子郵件。
- **訪客回覆提醒**：只有回覆與父留言都已核准時才發送。未核准或垃圾地址絕不會收到訊息。
- **去重**：回執持久化在 `/plugins/.data/comment2smtp/sent.json`（保留 7 天），並依網站、投遞 ID、類別與收件地址索引。
- **故障復原**：暫時的網路異常與 SMTP 4xx 錯誤最多重試 4 次（間隔 1、5 與 30 分鐘）。永久的 5xx 錯誤標為明確失敗，不再重試。

---

## 3. 組建與安裝

```bash
# 編譯二進位套件
plugins/build.sh comment2smtp

# 安裝到正在執行的外掛容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2smtp-0.1.1-linux-amd64.tar.gz
```
