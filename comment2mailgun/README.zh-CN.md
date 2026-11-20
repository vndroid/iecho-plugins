# Comment2MailGun 邮件通知

通过 Mailgun API 发送评论邮件通知：有新评论时通知博主，评论收到回复时通知原评论者。

- **插件 ID**：`comment2mailgun`（版本 1.0.2）
- **作者**：[Pain](https://github.com/vndroid)
- **原版项目**：<https://github.com/vndroid/Comment2MailGun>

---

## 一、 发送架构与通知规则

当有新评论（公开前台评论、XML-RPC 提交或后台回复）成功提交后，后端将 `comment_submitted` 事件写入后台任务队列，并异步移交给插件处理。前台访客无需等待邮件投递。

- **博主通知**：由“已通过 / 待审核 / 垃圾”三个开关控制（默认勾选前两项）。通知接收邮箱未填写时自动回退至文章作者的账户邮箱。博主自身发表的评论不会触发自通知。
- **访客回复通知**：当回复已被审核通过且被回复的原评论同样处于已通过状态时，系统向原评论者发送回复邮件。待审核或垃圾评论中的未经验证邮箱绝不会收到邮件。
- **持久化去重**：投递记录保存在 `/plugins/.data/comment2mailgun/sent.json` 中（保留至少 7 天），确保网络重试时不重复投递给同一收件人。

---

## 二、 服务端频次限流

基于过去 24 小时内的投递记录进行严格限流：
1. **同一邮箱回复间隔**：同一邮箱两次接收回复通知的最小时间间隔（默认 600 秒）。
2. **全站每小时上限**：全站每小时最大邮件发送数（默认 200 封）。
3. **同来源每小时上限**：同一来源 IP 或已登录用户每小时最大通知数（默认 20 封）。

---

## 三、 配置与连通性测试

在 **控制台 → 插件 → Comment2MailGun** 中配置：
- **测试配置**：使用 Mailgun 的测试模式（`o:testmode`）向收信邮箱发送测试邮件，验证 API Key、发送域名与区域服务器（美区 `api.mailgun.net` 或欧区 `api.eu.mailgun.net`），不产生实际计费投递。
- **模板变量**：标题支持 `{site}` 与 `{title}`。评论者昵称与正文经过转义处理，支持可选的“一言”语句获取（超时 5 秒）。

---

## 四、 构建与安装

```bash
# 编译插件包
plugins/build.sh comment2mailgun

# 安装到插件容器中
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2mailgun-1.0.2-linux-amd64.tar.gz
```
