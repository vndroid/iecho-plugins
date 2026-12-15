# Changelog

## Unreleased

* (Improvement) Clearing "博主接收邮件标题" or "访客接收邮件标题", or leaving only spaces in it, now uses the default subject in the email's language; before, spaces alone sent an email with an empty subject. The settings' help says so;
* (Improvement) The two subject settings show their default subject as a grey hint while empty. Needs the iEcho version after 2.3.0, which accepts the `placeholder` key in settings; older versions refuse the plugin;
* (Added) The settings page, the checks on saving, the test result and the setup banner follow the admin console's language: Simplified Chinese, Singapore Simplified Chinese, or Hong Kong or Taiwan Traditional Chinese, with the translations in `locales/`. Needs the iEcho version after 2.3.0, which reads translated settings and tells hooks the console's language; older versions show Simplified Chinese;
* (Improvement) Email wording follows each region's usage, as the iEcho admin console does: Hong Kong emails call an approved comment "已通過", Taiwan buttons read "檢視", and Singapore says "资讯";

## v1.1.0 - *2026-12-15*

* (Added) A new setting, "评论被修改时，发邮件通知评论者" (off by default), emails a commenter the text before and after when an approved comment's text is edited in the admin console or over XML-RPC; edits to only the name, email, URL or date, and edits by the commenter themselves, send nothing, and the email does not name who edited it. It uses the visitor subject, "访客接收邮件标题". Needs iEcho 2.3.0 or later;
* (Added) Email subjects take a new variable, `{action}`: "回复" in a reply notice, "修改" in an edit notice and "新评论" in the owner's notice;
* (Note) The default of "访客接收邮件标题" is now "[{site}]:您在《{title}》的评论被{action}", so the default reply subject reads "…的评论被回复" instead of "…的评论有了回复". A visitor subject the site has changed stays as it is, and edit notices use it too: add `{action}` to it, or edit emails keep a subject that speaks of a reply;
* (Improvement) The reply email labels its time "回复时间" instead of "时间";
* (Improvement) The buttons in the reply and owner emails are shortened to "查看回复" and "查看评论", which also drops the traditional character in the old "完整內容";
* (Improvement) Times in the emails carry the site's UTC offset, such as "2026-12-15 21:32:53 (UTC+08:00)";
* (Added) Emails come in four kinds of Chinese: Simplified, Singapore Simplified, Hong Kong Traditional and Taiwan Traditional, with templates under `templates/<language>/`. Reply and edit notices follow the browser language the recipient wrote their comment in (iEcho 2.3.0 and later send it); when that language is unsupported (English included, for now) or unknown, as with any comment from before iEcho 2.3.0, they use Singapore Simplified Chinese. A new setting, "博主邮件语言" (Simplified Chinese by default), sets the language of the owner's notice. Subjects left at their defaults, the pre-`{action}` reply default included, are translated; a subject the site has changed is used in every language, with `{action}` translated;

## v1.0.4 - *2026-12-13*

* (Fixed) A reply held for moderation now notifies the person replied to once it is approved in the admin console; before, nobody was told. Needs iEcho 2.2.3 or later;

## v1.0.3 - *2026-12-10*

* (Note) Now released from the iecho-plugins repository and built with Go 1.27; the build and install paths in the README follow the new layout;

## v1.0.2 - *2026-11-20*

* (Added) Plugin names and descriptions now also come in Hong Kong and Taiwan Traditional Chinese and Singapore Simplified Chinese; the admin list and the install preview show them when the admin uses one of those languages;
* (Improvement) Changed the description in the admin "Plugins" list to summarize first, followed by details, shortened to fit typical desktop viewport widths: Email notification plugin sending comment and reply alerts via MailGun;

## v1.0.1 - *2026-10-29*

* (Note) Standardized author to Pain, with author link pointing to GitHub profile;

## v1.0.0 - *2026-10-27*

* (New) First standalone release: sends comment notifications via MailGun, alerting the author of new comments and commenters of replies; retains original author and visitor HTML templates, controls alert scope via comment status toggles, automatically retries on delivery failures without duplicate dispatches, and throttles reply notification intervals for the same email address as well as hourly sending volumes site-wide and per source;
* (Note) Converted from a built-in feature to a standalone plugin starting in iEcho 1.2.14; configuration and active state migrate automatically upon upgrade, operating normally once the plugin package is installed;
