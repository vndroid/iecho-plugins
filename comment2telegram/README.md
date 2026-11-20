# Comment2Telegram: Telegram Notifications

Pushes real-time comment and reply notifications to Telegram individuals, groups, or channels formatted in clean MarkdownV2:

```
New Comment · Post Title (links to comment)
Username: Commenter Nickname
E-mail: Commenter Email
Comment: Comment Content
```

- **Plugin ID**: `comment2telegram` (Version 1.0.2)
- **Author**: [Pain](https://github.com/vndroid)
- **Engine**: Official Telegram [Bot API](https://core.telegram.org/bots/api) (`sendMessage`)

---

## 1. Telegram Bot Setup

1. **Create Bot**: Message [@BotFather](https://t.me/BotFather) on Telegram and send `/newbot` to generate your Bot Token.
2. **Determine Target Chat ID**:
   - **Private Chat**: Send `/start` to your bot, then query `https://api.telegram.org/bot<Token>/getUpdates` to locate your numeric user ID.
   - **Groups & Supergroups**: Add the bot to your group (supergroup IDs begin with `-100`).
   - **Channels**: Add the bot as an administrator with posting permissions (public channels can use `@channel_username`).
3. **Verify Setup**: Enable the plugin under **Console → Plugins**, input your credentials, and click "Test Configuration".

---

## 2. Notification Pipeline & Features

- **Asynchronous Task Queue**: When a comment is committed, the backend enqueues a `comment_submitted` event, offloading delivery to the plugin daemon without adding latency to visitor submissions.
- **Delivery Scopes**: Controlled via "Approved / Pending / Spam" status switches. Unapproved comments display a pending status tag in the message header.
- **Thread & Topic Support**: Fully compatible with forum topics in Telegram supergroups via the optional **Topic ID** setting.
- **Silent Delivery**: Supports a "Silent Push" toggle to deliver notifications without sound alerts.
- **Proxy Support**: When `api.telegram.org` is restricted by network firewalls, configure an outbound SOCKS5 or HTTP/HTTPS proxy, or specify a custom Bot API endpoint.
- **Deduplication**: Delivery receipts are recorded under `/plugins/.data/comment2telegram/sent.json` (retained for 7 days), preventing duplicate dispatches on retry.

---

## 3. Build & Installation

```bash
# Compile plugin package
plugins/build.sh comment2telegram

# Install into running plugins container
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2telegram-1.0.2-linux-amd64.tar.gz
```
