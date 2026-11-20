# Comment2SMTP：SMTP 电邮通知

通过标准 SMTP 发送评论和回复电邮通知，不必依赖第三方云事务电邮提供方。

- **插件 ID**：`comment2smtp`（版本 0.1.1）
- **作者**：[Pain](https://github.com/vndroid)
- **兼容**：iEcho 1.2.17+

---

## 1. SMTP 传输与安全

- **加密**：支持 **STARTTLS**（通常为端口 587）和**隐式 TLS**（通常为端口 465）。两者都要求 TLS 1.2+，并强制严格的证书主机名核验，不允许降级。
- **认证**：在加密的 TLS 通道上支持 PLAIN 和 LOGIN 机制。受信任的中继服务器可以禁用认证，同时仍强制 TLS。
- **凭证安全**：SMTP 密码在管理控制台中使用掩码密钥输入，保存时予以保留。
- **连接诊断**：“测试配置”按钮校验 TLS 握手、认证质询和 NOOP 命令，不发送测试电邮，也不执行 `DATA`。

---

## 2. 通知规则与投递保障

- **作者提醒**：由“已通过 / 待审核 / 垃圾”开关控制（默认前两项）。发送到指定收件人，或文章作者账户的电邮。
- **访客回复提醒**：仅当回复和父评论都已通过时发送。未通过或垃圾地址绝不会收到消息。
- **去重**：回执持久保存在 `/plugins/.data/comment2smtp/sent.json`（保留 7 天），并按站点、投递 ID、类别和收件地址索引。
- **故障恢复**：瞬时网络异常和 SMTP 4xx 错误最多重试 4 次（间隔 1、5 和 30 分钟）。永久性 5xx 错误标为明确失败，不再重试。

---

## 3. 构建与安装

```bash
# 编译二进制包
plugins/build.sh comment2smtp

# 安装到正在运行的插件容器
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2smtp-0.1.1-linux-amd64.tar.gz
```
