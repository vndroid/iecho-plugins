# HelloWorld 外掛

參考用的外掛實作，在管理頂部導覽列轉譯可自訂的問候。

問候內容由「說點什麼」設定控制（預設為「Hello World」），留空時隱藏。直接對應 Typecho 內建的 HelloWorld 外掛。

- **外掛 ID**：`helloworld`（版本 1.0.1）
- **作者**：[Pain](https://github.com/vndroid)

---

## 開發者參考

HelloWorld 是開發獨立 iEcho 外掛的正典入門範本：
- `plugin.toml`：宣告外掛中繼資料、設定綱要與能力。
- `main.go`：匯入 `plugins/sdk`，處理設定生命週期掛鉤（`Configure`），並回應 `admin_nav` 擴充點。
- `main_test.go`：實作驗證掛鉤回應的自動化單元測試。

IPC 協定、SDK API 與封裝慣例見 `docs/PLUGINS.md`。

---

## 組建與安裝

```bash
# 編譯二進位套件
plugins/build.sh helloworld

# 安裝到正在執行的外掛容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.1-linux-amd64.tar.gz
```
