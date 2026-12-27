package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/dynesshely/bot-harness/internal/qq"
	"github.com/dynesshely/bot-harness/internal/store"
)

// speakerName normalises a display name for one-line model transcripts.
func speakerName(name string) string {
	name = strings.Join(strings.Fields(strings.TrimSpace(name)), " ")
	if name == "" {
		return "群成员"
	}
	runes := []rune(name)
	if len(runes) > 24 {
		name = string(runes[:24])
	}
	return name
}

// stableSpeakerTag renders name#shortid. The short id is a hash of the stable
// openid, so renames keep the same suffix and different people never collide.
func stableSpeakerTag(name, openID string) string {
	return speakerName(name) + "#" + qq.StableKey(openID)
}

func inboundSpeakerTag(in *Inbound) string {
	if in == nil {
		return "群成员#legacy"
	}
	id := in.MemberOpenID
	if in.Scene == "c2c" {
		id = firstNonEmpty(in.UserOpenID, in.MemberOpenID)
	}
	return stableSpeakerTag(in.MemberName, id)
}

func messageSpeakerTag(m store.Message) string {
	if m.Role == "assistant" {
		id := firstNonEmpty(m.SpeakerOpenID, "self")
		return "bot#" + qq.StableKey(id)
	}
	tag := stableSpeakerTag(m.Speaker, m.SpeakerOpenID)
	if m.Kind == store.KindObservedBot {
		return "[BOT] " + tag
	}
	return tag
}

// stripLegacySpeakerPrefix removes the old C2 "name：" prefix that was baked
// into stored dialogue content before identity tags existed.
func stripLegacySpeakerPrefix(content, speaker string) string {
	speaker = strings.TrimSpace(speaker)
	if speaker == "" {
		return content
	}
	for _, sep := range []string{"：", ":"} {
		prefix := speaker + sep
		if strings.HasPrefix(content, prefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(content, prefix))
			if rest != "" {
				return rest
			}
		}
	}
	return content
}

// shortMessageTime renders the stored RFC3339 timestamp as [MM-DD HH:MM].
// Unparseable legacy timestamps are omitted rather than guessed.
func shortMessageTime(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return t.Local().Format("01-02 15:04")
}

// renderHistoryMessage converts one stored row into a model-visible message.
// Every human/other-bot row gets a stable speaker tag, legacy C2 prefixes are
// stripped, and the assistant's own rows keep the assistant role.
func renderHistoryMessage(m store.Message) (string, string) {
	if m.Role == "assistant" {
		return "assistant", m.Content
	}
	content := m.Content
	if m.Kind == store.KindDialogue {
		content = stripLegacySpeakerPrefix(content, m.Speaker)
	}
	if strings.TrimSpace(content) == "" {
		content = "[附件或空消息]"
	}
	if q := strings.TrimSpace(m.QuotedText); q != "" {
		content += "\n   ↳ 引用：" + strings.ReplaceAll(q, "\n", "\n     ")
	}
	if mentions := strings.TrimSpace(m.Mentions); mentions != "" {
		content += "\n   " + mentions
	}
	prefix := messageSpeakerTag(m)
	if ts := shortMessageTime(m.CreatedAt); ts != "" {
		prefix = "[" + ts + "] " + prefix
	}
	return "user", prefix + ": " + content
}

// mentionBlock lists the identities a message @-mentioned. The platform
// markup is stripped from the text, so this block is the only way the model
// knows who was addressed.
func mentionBlock(mentions []qq.User) string {
	if len(mentions) == 0 {
		return ""
	}
	labels := make([]string, 0, len(mentions))
	seen := map[string]bool{}
	for _, m := range mentions {
		label := "@" + m.SpeakerTag()
		if !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return "[提及：" + strings.Join(labels, "、") + "]"
}

// identityRulesBlock tells the model how to read the stable tags.
func identityRulesBlock() string {
	return "【身份与归属规则】\n" +
		"- 每条历史发言和当前发言都带稳定说话人标签「显示名#短id」。同一个短id始终是同一个人，即使显示名变化；不同短id是不同的人，即使显示名相同。\n" +
		"- 每条消息开头的方括号里是时间。\n" +
		"- 回复时只针对【当前发言人】；历史中其他人的话只作背景，不要把 A 的发言、偏好或承诺安到 B 头上。\n" +
		"- assistant 角色的消息是你自己之前的发言；标有 [BOT] 的是其他机器人，不是人类群成员。\n" +
		"- 引用消息块标明原作者；不要把被引用的原话当成当前发言人说的话。"
}

// currentSpeakerBlock names the person whose message triggered this turn.
func currentSpeakerBlock(in *Inbound) string {
	if in == nil {
		return ""
	}
	name := in.MemberName
	if in.Scene == "c2c" {
		name = firstNonEmpty(in.MemberName, "私聊用户")
	}
	if name == "" {
		name = "群成员"
	}
	return fmt.Sprintf("【当前发言人】%s（显示名：%s）", inboundSpeakerTag(in), speakerName(name))
}

// currentTimeBlock gives the model a wall-clock anchor so it can resolve
// "今天/明天/刚才" against the message timestamps.
func currentTimeBlock(now time.Time) string {
	return "【当前时间】" + now.In(cstZone()).Format("2006-01-02 15:04 Monday") + "（Asia/Shanghai）"
}
