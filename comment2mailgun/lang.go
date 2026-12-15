package main

import "encoding/base64"

// languages are the email languages, in the order of the "博主邮件语言" choices. A tag is
// also the folder of its templates: templates/<tag>/owner.html.
var languages = []string{"zh-CN", "zh-SG", "zh-HK", "zh-TW", "en"}

// words is what an email says outside its template, in one language.
type words struct {
	// actions is {action} in a subject, by the kind of email.
	actions map[string]string
	// statuses is {status} in the owner's email.
	statuses map[string]string
	// owner and guest are the subjects used while a subject setting keeps its default.
	owner, guest string
	// before and after label the two texts in the plain-text part of an edit notice.
	before, after string
	// quote adds a Hitokoto sentence, which is always Chinese.
	quote bool
}

var vocabulary = map[string]words{
	"zh-CN": {
		actions:  map[string]string{"owner": "新评论", "guest": "回复", "edited": "修改"},
		statuses: map[string]string{"approved": "通过", "waiting": "待审", "spam": "垃圾"},
		owner:    "[{site}]:《{title}》有新的评论", guest: "[{site}]:您在《{title}》的评论被{action}",
		before: "修改前：", after: "修改后：", quote: true,
	},
	"zh-SG": {
		actions:  map[string]string{"owner": "新评论", "guest": "回复", "edited": "修改"},
		statuses: map[string]string{"approved": "通过", "waiting": "待审", "spam": "垃圾"},
		owner:    "[{site}]:《{title}》有新的评论", guest: "[{site}]:您在《{title}》的评论被{action}",
		before: "修改前：", after: "修改后：", quote: true,
	},
	"zh-HK": {
		actions:  map[string]string{"owner": "新評論", "guest": "回覆", "edited": "修改"},
		statuses: map[string]string{"approved": "已核准", "waiting": "待審核", "spam": "垃圾"},
		owner:    "[{site}]:《{title}》有新的評論", guest: "[{site}]:您在《{title}》的評論被{action}",
		before: "修改前：", after: "修改後：", quote: true,
	},
	"zh-TW": {
		actions:  map[string]string{"owner": "新留言", "guest": "回覆", "edited": "修改"},
		statuses: map[string]string{"approved": "已核准", "waiting": "待審核", "spam": "垃圾"},
		owner:    "[{site}]:《{title}》有新的留言", guest: "[{site}]:您在《{title}》的留言被{action}",
		before: "修改前：", after: "修改後：", quote: true,
	},
	"en": {
		actions:  map[string]string{"owner": "new comment", "guest": "replied to", "edited": "edited"},
		statuses: map[string]string{"approved": "Approved", "waiting": "Pending", "spam": "Spam"},
		owner:    "[{site}] New comment on “{title}”", guest: "[{site}] Your comment on “{title}” was {action}",
		before: "Before: ", after: "After: ",
	},
}

// Subjects the settings have shipped with. A setting still at one of them, or empty, follows
// the email's language; any other text is the site's own and is used as it is.
var (
	shippedOwner = map[string]bool{"": true, "[{site}]:《{title}》有新的评论": true}
	shippedGuest = map[string]bool{"": true, "[{site}]:您在《{title}》的评论被{action}": true,
		"[{site}]:您在《{title}》的评论有了回复": true}
)

// banner is the header picture all templates share, as {banner}.
var banner = func() string {
	raw, err := templates.ReadFile("templates/banner.png")
	if err != nil {
		panic(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}()

// visitorFallback is the language of a visitor's email when theirs is not known: the backend
// sends "" both for a language it does not support and for one it never saw, and so does an
// iEcho before 2.3.0, which sends none.
const visitorFallback = "zh-SG"

// emailLanguage is the language of one email. A visitor's is the browser language they wrote
// their comment in, else visitorFallback; the owner wrote no comment here, so theirs is the
// "博主邮件语言" setting.
func emailLanguage(s *settings, e *event, d delivery) string {
	tag := ""
	switch d.Kind {
	case "owner":
		if s.Language >= 0 && s.Language < len(languages) {
			return languages[s.Language]
		}
		return languages[0]
	case "guest":
		if e.Parent != nil {
			tag = e.Parent.Language
		}
	case "edited":
		tag = e.Comment.Language
	}
	if _, ok := vocabulary[tag]; ok {
		return tag
	}
	return visitorFallback
}

// subject is the unfilled subject of one email in one language.
func subject(s *settings, kind, tag string) string {
	w := vocabulary[tag]
	if kind == "owner" {
		if shippedOwner[s.TitleOwner] {
			return w.owner
		}
		return s.TitleOwner
	}
	if shippedGuest[s.TitleGuest] {
		return w.guest
	}
	return s.TitleGuest
}
