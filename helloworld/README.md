# HelloWorld

Example plugin that displays a message in the admin header bar. The content is determined by the "Say something" setting, defaults to "Hello World", and is hidden when left empty. Corresponds to Typecho's built-in HelloWorld plugin.

It also serves as a template for plugin development: `plugin.toml` describes the plugin, `main.go` uses `plugins/sdk` to handle configuration (`Configure`) and respond to the `admin_nav` hook, and `main_test.go` tests hook results. See `docs/PLUGINS.md` for protocols and packaging methods.

```bash
plugins/build.sh helloworld
docker compose exec -T plugins iecho-plugin install < plugins/dist/helloworld-1.0.1-linux-amd64.tar.gz
```
