# Comment2Telegram：Telegram 通知

把实时评论和回复通知以简洁的 MarkdownV2 推送到 Telegram 个人、群组或频道：

```
新评论 · 文章标题（链接到评论）
用户名：评论者昵称
电邮：评论者电邮
评论：评论内容
```

- **插件 ID**：`comment2telegram`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **引擎**：官方 Telegram [Bot API](https://core.telegram.org/bots/api)（`sendMessage`）

---

## 1. Telegram 机器人设置

1. **创建机器人**：在 Telegram 上给 [@BotFather](https://t.me/BotFather) 发消息，发送 `/newbot` 以生成 Bot Token。
2. **确定目标 Chat ID**：
   - **私聊**：向你的机器人发送 `/start`，然后查询 `https://api.telegram.org/bot<Token>/getUpdates`，找到你的数字用户 ID。
   - **群组与超级群组**：把机器人加入群组（超级群组 ID 以 `-100` 开头）。
   - **频道**：把机器人加为具有发帖权限的管理员（公开频道可以使用 `@channel_username`）。
3. **核验设置**：在**控制台 → 插件**下启用插件，输入凭证，并点击“测试配置”。

---

## 2. 通知流程与特性

- **异步任务队列**：评论提交后，后端把 `comment_submitted` 事件入队，把投递交给插件守护进程，不给访客提交增加延迟。
- **投递范围**：由“已通过 / 待审核 / 垃圾”状态开关控制。未通过的评论在消息头部显示待审核状态标签。
- **状态变化与修改推送**（默认关闭）：“推送：评论状态变化”在评论于已通过、待审核、垃圾之间切换时推送，标题写明原状态和新状态（`comment_status_changed`）；“推送：评论正文被修改”推送修改者及修改前后的正文（`comment_edited`）。两者不受上面的状态开关影响（状态开关只针对新评论），引用一律不推送。
- **话题支持**：通过可选的**话题 ID**设置，完全兼容 Telegram 超级群组中的论坛话题。
- **静默投递**：支持“静默推送”开关，投递通知时不发出声音提醒。
- **代理支持**：当 `api.telegram.org` 受网络防火墙限制时，配置出站 SOCKS5 或 HTTP/HTTPS 代理，或指定自定义 Bot API 端点。
- **去重**：投递回执记录在 `/plugins/.data/comment2telegram/sent.json`（保留 7 天），防止重试时重复发送。

---

## 3. 构建与安装

```bash
# 编译插件包
./build.sh comment2telegram

# 安装到正在运行的插件容器
docker compose exec -T plugins iecho-plugin install < dist/comment2telegram-1.2.0-linux-amd64.tar.gz
```
