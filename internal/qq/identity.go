package qq

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// StableKey derives a short, stable, non-reversible identifier from a platform
// openid. The model only ever sees this short key, never the raw openid, while
// the same person keeps the same key across display-name changes.
func StableKey(openID string) string {
	openID = strings.TrimSpace(openID)
	if openID == "" {
		return "legacy"
	}
	sum := sha256.Sum256([]byte(openID))
	return hex.EncodeToString(sum[:])[:8]
}

// IdentityOpenID picks the most stable openid available on a user object.
func (u User) IdentityOpenID() string {
	for _, id := range []string{u.MemberOpenID, u.UserOpenID, u.ID} {
		if strings.TrimSpace(id) != "" {
			return id
		}
	}
	return ""
}

// SpeakerTag renders the model-visible identity tag. Other bots get a [BOT]
// marker so the model never mistakes them for human group members.
func (u User) SpeakerTag() string {
	name := strings.TrimSpace(u.DisplayName())
	if name == "" {
		name = "群成员"
	}
	tag := name + "#" + StableKey(u.IdentityOpenID())
	if u.Bot {
		tag = "[BOT] " + tag
	}
	return tag
}
