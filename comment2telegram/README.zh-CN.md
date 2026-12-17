# Comment2Telegram 即时通知

通过 Telegram Bot 将新评论与回复以 MarkdownV2 格式即时推送到个人私聊、群组或频道：

```
新评论 · 文章标题（直达评论链接）
作者：评论者昵称
邮箱：评论者邮箱
内容：评论正文
```

- **插件 ID**：`comment2telegram`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **底层接口**：Telegram 官方 [Bot API](https://core.telegram.org/bots/api)（`sendMessage`）

---

## 一、 Telegram 机器人配置

1. **创建机器人**：在 Telegram 中与 [@BotFather](https://t.me/BotFather) 对话，发送 `/newbot` 指令获取 Bot Token。
2. **获取目标 Chat ID**：
   - **推送给自己**：先向机器人发送一条任意消息，然后访问 `https://api.telegram.org/bot<Token>/getUpdates` 获取用户 ID。
   - **推送至群组**：将机器人拉入群组（超级群组 ID 通常以 `-100` 开头）。
   - **推送至频道**：将机器人设为频道管理员并授予发帖权限（公开频道可直接填写 `@channel_username`）。
3. **启用与测试**：在 **控制台 → 插件** 中启用，填入凭据并点击“测试配置”发送预览消息。

---

## 二、 运行机制与功能特性

- **异步任务队列**：评论提交后由后台任务队列异步驱动插件投递，访客无需等待外部网络响应。
- **状态筛选推送**：由“已通过 / 待审核 / 垃圾”三个开关精准控制；未通过审核的评论会在消息头部标明状态。
- **状态变化与修改推送**（默认关闭）：“推送：评论状态变化”在评论于已通过、待审核、垃圾之间切换时推送，标题写明原状态和新状态（`comment_status_changed`）；“推送：评论正文被修改”推送修改者及修改前后的正文（`comment_edited`）。两者不受上面三个状态开关影响（那三个只针对新评论），引用一律不推送。
- **论坛话题（Topics）支持**：支持填写超级群组内的 Topic ID，精准推送到指定话题分类下。
- **静默推送**：支持开启静默发送选项，收到通知时不发出提示音。
- **网络代理支持**：当服务器无法直连 `api.telegram.org` 时，可配置 SOCKS5 或 HTTP/HTTPS 代理，或替换为自建的反向代理 API 地址。
- **持久化去重**：投递记录写入 `/plugins/.data/comment2telegram/sent.json`（保留 7 天），重试时不重复发送。

---

## 三、 构建与安装

```bash
# 编译插件包
./build.sh comment2telegram

# 安装到插件容器中
docker compose exec -T plugins iecho-plugin install < dist/comment2telegram-1.2.0-linux-amd64.tar.gz
```
