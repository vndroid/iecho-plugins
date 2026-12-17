# Changelog

## v1.2.0 - *2026-12-17*

* (Added) The settings page follows the admin console's language: Singapore Simplified Chinese, or Hong Kong or Taiwan Traditional Chinese, with the translations in `locales/`. Needs iEcho 2.4.0 or later;

## v1.1.0 - *2026-12-15*

* (Added) Two new settings, both off by default: "推送：评论状态变化" (push: comment status changes) pushes a comment moved between approved, pending and spam, with its old and new status; "推送：评论正文被修改" (push: comment text edited) pushes who edited a comment's text, with the text before and after. They do not depend on the status switches for new comments. Needs iEcho 2.3.0 or later;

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
