# HelloWorld

示例插件，在后台顶栏显示一句话，内容由设置项“说点什么”决定，默认“Hello World”，清空后不显示。对应
Typecho 自带的 HelloWorld 插件。

它也是插件开发的模板：`plugin.toml` 描述插件，`main.go` 用 `plugins/sdk` 处理设置（`Configure`）并
回答 `admin_nav` 钩子，`main_test.go` 测试钩子的结果。协议和打包方法见 `docs/PLUGINS.md`。

```bash
plugins/build.sh helloworld
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.1-linux-amd64.tar.gz
```
