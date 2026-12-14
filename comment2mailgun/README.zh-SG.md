# Comment2MailGun：电邮通知

通过 Mailgun API 发送电邮通知：有新评论时通知作者，评论收到回复时提醒评论者。

- **插件 ID**：`comment2mailgun`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **上游**：<https://github.com/vndroid/Comment2MailGun>

---

## 1. 投递架构与通知

新评论（公开提交、XML-RPC 评论或管理员回复）提交后，后端在后台任务队列中登记 `comment_submitted` 事件，把投递异步委托给插件守护进程。访客不会感到提交延迟。

- **作者通知**：按评论状态开关触发（“已通过 / 待审核 / 垃圾”，默认前两项）。发送到配置的收件电邮，否则回退到文章作者账户的电邮。已认证作者自己的评论绝不触发自我通知。
- **访客回复通知**：回复已通过，且父评论也处于已通过状态时，通知原评论者。未通过或被隔离的电邮地址绝不会收到消息。待审回复之后在后台获准时，同样会发送通知（只发一次）。
- **去重**：投递回执记录在 `/plugins/.data/comment2mailgun/sent.json`（保留 7 天），防止工作进程瞬时重试时重复发送。

---

## 2. 服务器端限流

在滚动的 24 小时投递窗口上执行持久节流：
1. **每位收件人的间隔**：向同一电邮地址连续发送回复通知的最小延迟（默认 600 秒）。
2. **全站每小时上限**：全站发送上限（默认每小时 200 封电邮）。
3. **每个来源的每小时上限**：每个来源 IP 或已认证用户的发送上限（默认每小时 20 封电邮）。

---

## 3. 配置与校验

在**控制台 → 插件 → Comment2MailGun** 下配置：
- **测试配置**：以 Mailgun 测试模式（`o:testmode`）触发一条测试消息来核验 API 凭证，校验区域路由（`api.mailgun.net` 与 `api.eu.mailgun.net`），不发送计费电邮。
- **模板变量**：主题行支持 `{site}` 和 `{title}`。评论者昵称会安全转义。可选集成一言（Hitokoto）语录（超时 5 秒）。

---

## 4. 构建与安装

```bash
# 编译插件包
./build.sh comment2mailgun

# 安装到正在运行的插件容器
docker compose exec -T plugins iecho-plugin install < dist/comment2mailgun-1.0.3-linux-amd64.tar.gz
```
