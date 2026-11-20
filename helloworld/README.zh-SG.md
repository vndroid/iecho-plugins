# HelloWorld 插件

一个参考插件实现，在管理顶部导航栏中渲染可自定义的问候语。

问候内容由“说点什么”设置控制（默认为“Hello World”），留空时隐藏。直接对应 Typecho 内置的 HelloWorld 插件。

- **插件 ID**：`helloworld`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)

---

## 开发者参考

HelloWorld 是开发独立 iEcho 插件的规范起步模板：
- `plugin.toml`：声明插件元数据、设置模式和能力。
- `main.go`：导入 `plugins/sdk`，处理设置生命周期钩子（`Configure`），并响应 `admin_nav` 扩展点。
- `main_test.go`：实现校验钩子响应的自动化单元测试。

IPC 协议、SDK API 和打包约定见 `docs/PLUGINS.zh-SG.md`。

---

## 构建与安装

```bash
# 编译二进制包
plugins/build.sh helloworld

# 安装到正在运行的插件容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.2-linux-amd64.tar.gz
```
