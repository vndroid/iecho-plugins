package main

import "encoding/json"

// adminText is what the hooks say in the admin console, in one of its languages.
type adminText struct {
	fromAddress, ownerMail string // the two address settings, as named in "enter a valid …"
	valid                  string // "enter a valid " before one of them
	domain, keyNeeds       string
	needSettings           string
	testFailed             string // before the reason a test could not reach MailGun
	unreachable            string // before the network error
	passed                 string
	refused, unavailable   string // fmt patterns: the HTTP status, then MailGun's message
	banner, bannerAction   string
}

// adminTexts follow the admin console's language, which the backend sends as "locale" (iEcho
// after 2.3.0). zh-CN is the base; zh-SG differs only in the word for email.
var adminTexts = map[string]adminText{
	"zh-CN": {
		fromAddress: "发件人邮箱", ownerMail: "收件人邮箱", valid: "请填写正确的",
		domain:       "请填写正确的邮件域名，例如 mg.example.com",
		keyNeeds:     "填写密钥后，还需要填写 MailGun 域名和发件人邮箱",
		needSettings: "请先填写 MailGun 密钥、域名和发件人邮箱",
		testFailed:   "测试失败，", unreachable: "无法连接 MailGun：",
		passed:      "MailGun 测试通过：密钥、域名和账户区域可用（测试模式，未投递）",
		refused:     "MailGun 拒绝了测试邮件（HTTP %d）：%s，请检查密钥、域名和账户区域",
		unavailable: "MailGun 暂时不可用（HTTP %d）：%s",
		banner:      "Comment2MailGun 尚未配置 MailGun 密钥、域名和发件人，评论提醒不会发送", bannerAction: "前往设置",
	},
	"zh-SG": {
		fromAddress: "发件人电邮", ownerMail: "收件人电邮", valid: "请填写正确的",
		domain:       "请填写正确的电邮域名，例如 mg.example.com",
		keyNeeds:     "填写密钥后，还需要填写 MailGun 域名和发件人电邮",
		needSettings: "请先填写 MailGun 密钥、域名和发件人电邮",
		testFailed:   "测试失败，", unreachable: "无法连接 MailGun：",
		passed:      "MailGun 测试通过：密钥、域名和账户区域可用（测试模式，未投递）",
		refused:     "MailGun 拒绝了测试电邮（HTTP %d）：%s，请检查密钥、域名和账户区域",
		unavailable: "MailGun 暂时不可用（HTTP %d）：%s",
		banner:      "Comment2MailGun 尚未配置 MailGun 密钥、域名和发件人，评论提醒不会发送", bannerAction: "前往设置",
	},
	"zh-HK": {
		fromAddress: "寄件人電郵地址", ownerMail: "收件人電郵地址", valid: "請填寫正確的",
		domain:       "請填寫正確的電郵網域，例如 mg.example.com",
		keyNeeds:     "填寫密鑰後，還需要填寫 MailGun 網域和寄件人電郵地址",
		needSettings: "請先填寫 MailGun 密鑰、網域和寄件人電郵地址",
		testFailed:   "測試失敗，", unreachable: "無法連接 MailGun：",
		passed:      "MailGun 測試通過：密鑰、網域和帳户區域可用（測試模式，未投遞）",
		refused:     "MailGun 拒絕了測試電郵（HTTP %d）：%s，請檢查密鑰、網域和帳户區域",
		unavailable: "MailGun 暫時無法使用（HTTP %d）：%s",
		banner:      "Comment2MailGun 尚未配置 MailGun 密鑰、網域和寄件人，評論提醒不會發送", bannerAction: "前往設定",
	},
	"zh-TW": {
		fromAddress: "寄件者電子郵件", ownerMail: "收件者電子郵件", valid: "請填寫正確的",
		domain:       "請填寫正確的郵件網域，例如 mg.example.com",
		keyNeeds:     "填寫金鑰後，還需要填寫 MailGun 網域和寄件者電子郵件",
		needSettings: "請先填寫 MailGun 金鑰、網域和寄件者電子郵件",
		testFailed:   "測試失敗，", unreachable: "無法連線至 MailGun：",
		passed:      "MailGun 測試通過：金鑰、網域和帳號區域可用（測試模式，未投遞）",
		refused:     "MailGun 拒絕了測試郵件（HTTP %d）：%s，請檢查金鑰、網域和帳號區域",
		unavailable: "MailGun 暫時無法使用（HTTP %d）：%s",
		banner:      "Comment2MailGun 尚未設定 MailGun 金鑰、網域和寄件者，留言通知不會寄送", bannerAction: "前往設定",
	},
}

// hookText is the text for a hook's payload: its "locale", or zh-CN when there is none (iEcho
// 2.3.0 and before) or it is not one of ours.
func hookText(payload json.RawMessage) adminText {
	var request struct {
		Locale string `json:"locale"`
	}
	_ = json.Unmarshal(payload, &request)
	if text, ok := adminTexts[request.Locale]; ok {
		return text
	}
	return adminTexts["zh-CN"]
}
