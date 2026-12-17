# HelloWorld Plugin

A reference plugin implementation that renders a customizable greeting in the administration top navigation bar.

The greeting content is controlled by the "Say something" setting (defaults to "Hello World") and is hidden when left blank. Corresponds directly to Typecho's built-in HelloWorld plugin.

- **Plugin ID**: `helloworld` (Version 1.0.2)
- **Author**: [Pain](https://github.com/vndroid)

---

## Developer Reference

HelloWorld serves as the canonical starter template for developing standalone iEcho plugins:
- `plugin.toml`: Declares plugin metadata, settings schemas, and capabilities.
- `main.go`: Imports `sdk` to handle settings lifecycle hooks (`Configure`) and responds to the `admin_nav` extension point.
- `main_test.go`: Implements automated unit tests validating hook responses.

See `docs/PLUGINS.md` in the iEcho repository for IPC protocols, SDK APIs, and packaging conventions.

---

## Build & Installation

```bash
# Compile binary package
./build.sh helloworld

# Install into running plugins container
docker compose exec -T plugins iecho-plugin install < dist/helloworld-1.1.0-linux-amd64.tar.gz
```
