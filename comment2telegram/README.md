# Comment2Telegram

消息通知插件，通过 Telegram 机器人推送新评论，消息为 MarkdownV2 格式：

```
新评论 · 文章标题（链接到这条评论）
Username: 评论者昵称
E-mail: 评论者邮箱
Comment: 评论内容
```

- 插件 id：`comment2telegram`，版本 1.0.1
- 使用 Telegram 的 [Bot API](https://core.telegram.org/bots/api)（`sendMessage`），不是登录用户账号的 MTProto 接口

## 准备

1. 在 Telegram 中找 [@BotFather](https://t.me/BotFather)，发送 `/newbot` 创建机器人，得到 Token；
2. 决定消息发到哪里，填入 Chat ID：
   - 发给自己：先给机器人发一条消息，再用 `https://api.telegram.org/bot<Token>/getUpdates` 查到自己的 id；
   - 发到群组：把机器人拉进群，群 id 是负数，超级群组以 `-100` 开头；
   - 发到频道：把机器人设为频道管理员，公开频道可以直接填 `@频道用户名`；
3. 在“控制台 → 插件”中启用，填好设置后点“测试配置”。

## 说明

新评论（公开评论、XML-RPC 新评论及后台回复）提交后，后端把 `comment_submitted` 事件随评论一起存入后台
任务队列，再交给插件推送：访客不必等待，Telegram 或插件服务暂时不可用时自动重试；插件记下已经推送的
投递（`/plugins/.data/comment2telegram/sent.json`，保留至少 7 天），重试时跳过已记录的投递。
发送成功后、去重记录落盘前发生故障仍可能重发，不保证恰好一次。

- **推送哪些评论**：按“已通过 / 待审核 / 垃圾”三个开关决定，默认前两项；引用（Trackback、Pingback）
  不推送；以文章作者账户登录发表的评论默认不推送，可以打开。回复会多一行 `Reply to:`，未通过的评论在
  标题中注明状态。评论内容超过 3000 个字符时截断。
- **测试配置**：用表单中尚未保存的设置，先用 `getMe` 检查 Token，再向 Chat ID 静默发送一条测试消息。
  测试消息复用正式评论提醒模板，包含“测试文章”、测试用户、`test@example.com` 和测试评论内容；链接为
  `https://example.com/archives/test.html#comment-1`，便于直接预览消息效果。不会创建真实评论或修改已保存设置。
  填写了话题 ID 时，预览也发到该话题。保存设置时只检查格式，不连接 Telegram。
- **话题**：开启了话题的群组可以填写话题 ID，消息发到这个话题。
- **静默推送**：消息照常送达，但收到时不响铃。
- **网络**：服务器访问不了 `api.telegram.org` 时，可以填写代理（`socks5://`、`http://`、`https://`），或者把
  “API 地址”改为自建的 Bot API 服务器或反向代理。
- **出错时**：Token 错误、找不到聊天、机器人被移出或没有发言权限（Telegram 返回 400、401、403、404）
  立即记为失败，不再重试，原因显示在后台横幅中；群组升级为超级群组时，提示改用新的 Chat ID。限流
  （429）和 Telegram 暂时不可用时按后台任务规则重试。

评论者的昵称、邮箱和内容会发到 Telegram，请只发到自己能控制的聊天。

## 安装

```bash
plugins/build.sh comment2telegram
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2telegram-1.0.1-linux-amd64.tar.gz
```

协议、部署方法见 `docs/PLUGINS.md`。
