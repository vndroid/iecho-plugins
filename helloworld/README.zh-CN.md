# HelloWorld 示例插件

在管理后台顶部导航栏展示问候语的参考插件实现。

问候语内容由“说点什么”配置项决定（默认为“Hello World”），留空时自动隐藏。对应 Typecho 原版内置的 HelloWorld 插件。

- **插件 ID**：`helloworld`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)

---

## 开发者参考指南

HelloWorld 同时作为开发独立 iEcho 插件的标准模板项目：
- `plugin.toml`：声明插件元数据、设置项模式（Schema）与扩展能力。
- `main.go`：引入 `plugins/sdk` 处理配置生命周期钩子（`Configure`）并响应 `admin_nav` 导航扩展点。
- `main_test.go`：包含验证钩子响应结果的自动化单元测试。

通信协议、SDK 接口与打包方式详见 `docs/PLUGINS.zh-CN.md`。

---

## 构建与安装

```bash
# 编译二进制插件包
plugins/build.sh helloworld

# 安装到运行中的插件容器中
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.2-linux-amd64.tar.gz
```
