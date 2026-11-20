# HelloWorld 插件

一個參考插件實現，在後台頂部導航欄渲染可自定義的問候。

問候內容由「說點什麼」設定控制（預設為 "Hello World"），留空時隱藏。直接對應 Typecho 的內置 HelloWorld 插件。

- **插件 ID**：`helloworld`（版本 1.0.1）
- **作者**：[Pain](https://github.com/vndroid)

---

## 開發者參考

HelloWorld 是開發獨立 iEcho 插件的規範起步模板：
- `plugin.toml`：聲明插件元數據、設定模式和能力。
- `main.go`：導入 `plugins/sdk`，處理設定生命週期掛鉤（`Configure`），並響應 `admin_nav` 擴展點。
- `main_test.go`：實現驗證掛鉤響應的自動化單元測試。

通信協議、SDK 接口和打包慣例見 `docs/PLUGINS.zh-HK.md`。

---

## 組建與安裝

```bash
# 編譯二進制包
plugins/build.sh helloworld

# 安裝到正在運行的插件容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.1-linux-amd64.tar.gz
```
