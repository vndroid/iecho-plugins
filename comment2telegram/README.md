# Comment2Telegram

Notification plugin that pushes new comments via Telegram bot in MarkdownV2 format:

```
New Comment · Post Title (links to this comment)
Username: Commenter Nickname
E-mail: Commenter Email
Comment: Comment Content
```

- Plugin id: `comment2telegram`, version 1.0.1
- Uses Telegram's [Bot API](https://core.telegram.org/bots/api) (`sendMessage`), not the MTProto API for logged-in user accounts

## Setup

1. Find [@BotFather](https://t.me/BotFather) in Telegram, send `/newbot` to create a bot, and obtain the Token;
2. Decide where messages should be sent, and fill in the Chat ID:
   - To yourself: Send a message to the bot first, then query your own ID using `https://api.telegram.org/bot<Token>/getUpdates`;
   - To a group: Add the bot to the group; group IDs are negative numbers, and supergroups start with `-100`;
   - To a channel: Set the bot as a channel administrator; public channels can directly use `@channel_username`;
3. Enable in "Console → Plugins", configure settings, and click "Test Configuration".

## Notes

When a new comment (public comment, XML-RPC new comment, or admin reply) is submitted, the backend stores the `comment_submitted` event along with the comment into the background task queue, and then delegates it to the plugin for delivery. Visitors do not have to wait, and retries occur automatically when Telegram or the plugin service is temporarily unavailable. The plugin records sent deliveries (`/plugins/.data/comment2telegram/sent.json`, retained for at least 7 days) and skips already recorded deliveries during retries.
If a failure occurs after successful dispatch but before deduplication records are written to disk, messages might still be resent; exactly-once delivery is not guaranteed.

- **Which comments are pushed**: Controlled by three switches: "Approved / Pending / Spam", defaulting to the first two; trackbacks and pingbacks are not pushed; comments posted by logged-in post authors are not pushed by default, but can be enabled. Replies include an additional `Reply to:` line, and pending/unapproved comments indicate status in the title. Comment content exceeding 3000 characters is truncated.
- **Test Configuration**: Uses unsaved values from the form. First checks the Token using `getMe`, then quietly sends a test message to the Chat ID.
  The test message reuses the production comment notification template, populated with "Test Article", test user, `test@example.com`, and sample comment content; the link is `https://example.com/archives/test.html#comment-1`, making it easy to preview the message appearance. Does not create real comments or modify saved settings.
  When a topic ID is specified, the preview is also sent to that topic. Saving settings only validates formatting and does not connect to Telegram.
- **Topics**: For groups with topics enabled, fill in the topic ID to send messages to that topic.
- **Silent push**: Messages are delivered normally without sound alerts upon receipt.
- **Network**: When the server cannot access `api.telegram.org`, configure a proxy (`socks5://`, `http://`, `https://`), or change the "API URL" to a self-hosted Bot API server or reverse proxy.
- **Error handling**: Incorrect token, chat not found, bot removed, or missing post permissions (Telegram returns 400, 401, 403, 404) are immediately marked as failures and will not retry; reasons are displayed in the admin banner. When a group is upgraded to a supergroup, a prompt suggests switching to the new Chat ID. Rate limits (429) and temporary Telegram downtime retry according to background task rules.

Commenter nicknames, emails, and content are sent to Telegram; please only route to chats you control.

## Installation

```bash
plugins/build.sh comment2telegram
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2telegram-1.0.1-linux-amd64.tar.gz
```

See `docs/PLUGINS.md` for protocols and deployment instructions.
