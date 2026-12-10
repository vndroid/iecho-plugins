# Changelog

## v1.0.3 - *2026-12-10*

* (Note) Now released from the iecho-plugins repository and built with Go 1.27; the build and install paths in the README follow the new layout;

## v1.0.2 - *2026-11-20*

* (Added) Plugin names and descriptions now also come in Hong Kong and Taiwan Traditional Chinese and Singapore Simplified Chinese; the admin list and the install preview show them when the admin uses one of those languages;
* (Improvement) Changed the description in the admin "Plugins" list to summarize first, followed by details, shortened to fit typical desktop viewport widths: Notification plugin pushing new comments via Telegram bot;

## v1.0.1 - *2026-10-29*

* (Note) Standardized author to Pain, with author link pointing to GitHub profile;
* (Improvement) Reused production comment notification template for test configuration messages, populated with test post, user, email, and comment content, supporting direct preview of message presentation;

## v1.0.0 - *2026-10-27*

* (New) First standalone release: pushes new comments to individuals, groups, or channels as MarkdownV2 messages via Telegram Bot API (`sendMessage`), supporting bot token and Chat ID validation in admin "Test Configuration";
