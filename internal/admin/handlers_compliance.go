package admin

import (
	"net/http"
	"strings"

	"github.com/dynesshely/bot-harness/internal/store"
)

func complianceTargetFromValues(group, member, user, conversation string) store.ComplianceTarget {
	return store.ComplianceTarget{
		GroupOpenID: strings.TrimSpace(group), MemberOpenID: strings.TrimSpace(member),
		UserOpenID: strings.TrimSpace(user), ConversationID: strings.TrimSpace(conversation),
	}
}

// handleComplianceExport returns all rows related to one group/member/user or
// conversation. Media blobs stay downloadable through /api/media/{id}.
func (s *Server) handleComplianceExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target := complianceTargetFromValues(q.Get("group_openid"), q.Get("member_openid"), q.Get("user_openid"), q.Get("conversation_id"))
	data, err := s.deps.Store.ExportComplianceData(r.Context(), target)
	if err != nil {
		if err == store.ErrComplianceTargetRequired {
			writeError(w, http.StatusBadRequest, "invalid_request", "至少提供 group_openid、member_openid、user_openid 或 conversation_id 之一")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeOK(w, data)
}

// handleComplianceDelete removes every stored row for the target. It requires
// an explicit confirm=true and writes an audit row through require(); media
// blobs become unreferenced and are pruned immediately after the transaction.
func (s *Server) handleComplianceDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		GroupOpenID    string `json:"group_openid"`
		MemberOpenID   string `json:"member_openid"`
		UserOpenID     string `json:"user_openid"`
		ConversationID string `json:"conversation_id"`
		Confirm        bool   `json:"confirm"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if !body.Confirm {
		writeError(w, http.StatusBadRequest, "invalid_request", "删除主体数据必须显式传入 confirm=true")
		return
	}
	target := complianceTargetFromValues(body.GroupOpenID, body.MemberOpenID, body.UserOpenID, body.ConversationID)
	counts, err := s.deps.Store.DeleteComplianceData(r.Context(), target)
	if err != nil {
		if err == store.ErrComplianceTargetRequired {
			writeError(w, http.StatusBadRequest, "invalid_request", "至少提供 group_openid、member_openid、user_openid 或 conversation_id 之一")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	// Compliance deletion should not wait for the retention timer to drop blobs.
	if s.deps.Media != nil && s.deps.Media.Store != nil {
		_, _ = s.deps.Media.Store.Prune(r.Context(), 0)
	}
	writeOK(w, map[string]any{"deleted": counts, "target": target})
}
