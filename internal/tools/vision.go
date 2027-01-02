package tools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/dynesshely/bot-harness/internal/ai"
)

// VisionConfig is read on every call so enabling vision (or switching the
// vision model) in the admin panel applies without a restart.
type VisionConfig struct {
	// Enabled is the global vision_enabled switch. When false the tool reports
	// "vision not enabled" as text instead of failing the turn.
	Enabled bool
	// Model is the dedicated vision model (human_status_vision_model).
	Model string
	// FallbackModel is used when Model is empty or when the primary vision
	// model fails (the main model).
	FallbackModel string
	// Log receives the real provider error when a vision call fails; the tool
	// still returns a short text to the model so one bad image cannot break a reply.
	Log *slog.Logger
}

// ImageLoader loads one cached attachment. *media.Bundle implements it.
type ImageLoader interface {
	Load(ctx context.Context, mediaID string) (contentType string, data []byte, err error)
}

// VisionProvider performs one multimodal completion. *ai.Client implements it.
type VisionProvider interface {
	Chat(ctx context.Context, req ai.ChatRequest) (*ai.ChatResult, error)
}

const (
	// viewImageResultChars caps what the model receives from one image: the
	// agent loop already truncates every tool result, but an image description
	// has no reason to be long and a tight cap keeps the context small.
	viewImageResultChars = 500
	// viewImageQuestionChars caps the optional question so a quoted user
	// message cannot turn into an unbounded vision prompt.
	viewImageQuestionChars = 200
	viewImageDefaultPrompt = "请客观、简洁地描述这张图片：先给出画面主体与结论，再列关键细节和可见文字，控制在 400 字以内。不要推断年龄、性别、健康等敏感属性。"
	// viewImageMaxTokens must cover reasoning + the final description. The vision
	// model is a reasoning model; 500 tokens can be spent entirely on reasoning,
	// leaving content empty (finish_reason=length).
	viewImageMaxTokens      = 4096
	viewImageRetryMaxTokens = 8192
)

// NewViewImage returns the view_image tool. It never returns a Go error for a
// missing/expired image, a disabled feature or a failed vision call: those are
// reported to the model as 「图片不可用：…」 text so one bad picture cannot make
// the whole reply fail.
func NewViewImage(loader ImageLoader, provider VisionProvider, cfg func() VisionConfig) Tool {
	return &viewImageTool{loader: loader, provider: provider, cfg: cfg}
}

type viewImageTool struct {
	loader   ImageLoader
	provider VisionProvider
	cfg      func() VisionConfig
}

func (t *viewImageTool) Name() string { return "view_image" }

func (t *viewImageTool) Description() string {
	return "查看消息里 [图片 #id] / [引用图片 #id] 对应的已缓存图片并返回描述。只能看本轮或历史消息的附件；没有图片 id 时不要调用，也不要逐张调用。"
}

func (t *viewImageTool) Parameters() json.RawMessage {
	return schema(`"media_id":{"type":"string","description":"消息里 [图片 #id] / [引用图片 #id] 给出的图片 id"},`+
		`"question":{"type":"string","description":"可选：想从图片里确认的具体问题"}`, "media_id")
}

func (t *viewImageTool) Risk() Risk { return ReadOnly }

func (t *viewImageTool) Group() string { return "vision" }

func (t *viewImageTool) Run(ctx context.Context, raw json.RawMessage, _ *Env) (Result, error) {
	cfg := VisionConfig{}
	if t.cfg != nil {
		cfg = t.cfg()
	}
	if !cfg.Enabled {
		return Result{Text: "图片不可用：视觉能力未启用。"}, nil
	}
	var args struct {
		MediaID  string `json:"media_id"`
		Question string `json:"question"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return Result{Text: "图片不可用：工具参数无法解析。"}, nil
		}
	}
	mediaID := strings.TrimSpace(args.MediaID)
	if mediaID == "" {
		return Result{Text: "图片不可用：缺少 media_id。"}, nil
	}
	if t.loader == nil || t.provider == nil {
		return Result{Text: "图片不可用：媒体存储或视觉模型不可用。"}, nil
	}
	contentType, data, err := t.loader.Load(ctx, mediaID)
	if err != nil || len(data) == 0 {
		return Result{Text: "图片不可用：图片不存在或已过期。"}, nil
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "image/") {
		return Result{Text: "图片不可用：该附件不是图片。"}, nil
	}
	model := strings.TrimSpace(cfg.Model)
	fallback := strings.TrimSpace(cfg.FallbackModel)
	if model == "" {
		model = fallback
	}
	if model == "" {
		return Result{Text: "图片不可用：未配置视觉模型。"}, nil
	}
	question := truncateRunes(strings.TrimSpace(args.Question), viewImageQuestionChars)
	if question == "" {
		question = viewImageDefaultPrompt
	}
	res, err := t.ask(ctx, cfg, model, question, contentType, data)
	if err != nil && fallback != "" && fallback != model {
		if cfg.Log != nil {
			cfg.Log.Warn("vision model failed, falling back to main model",
				"component", "vision", "model", model, "fallback", fallback, "error", err.Error())
		}
		res, err = t.ask(ctx, cfg, fallback, question, contentType, data)
	}
	if err != nil {
		if cfg.Log != nil {
			cfg.Log.Warn("vision model call failed", "component", "vision", "model", model,
				"error", err.Error(), "media_id", mediaID)
		}
		return Result{Text: "图片不可用：视觉模型调用失败（" + visionErrorSummary(err) + "）。"}, nil
	}
	description := strings.TrimSpace(res.Text)
	if description == "" {
		return Result{Text: "图片不可用：视觉模型没有返回描述。"}, nil
	}
	return Result{Text: truncateRunes(description, viewImageResultChars)}, nil
}

// ask calls the vision provider with a generous reasoning budget and retries
// once with a larger budget if the model only produced chain-of-thought/empty
// content. The actual provider error is logged by the caller.
func (t *viewImageTool) ask(ctx context.Context, cfg VisionConfig, model, question, contentType string, data []byte) (*ai.ChatResult, error) {
	image := ai.DataURI(contentType, data)
	call := func(maxTokens int) (*ai.ChatResult, error) {
		return t.provider.Chat(ctx, ai.ChatRequest{
			Purpose: "vision",
			Model:   model,
			Messages: []ai.Message{{
				Role: ai.RoleUser,
				Parts: []ai.ContentPart{
					ai.TextPart(question),
					ai.ImagePart(image),
				},
			}},
			Temperature: 0.2,
			MaxTokens:   maxTokens,
			Timeout:     45 * time.Second,
			Stream:      false,
		})
	}
	res, err := call(viewImageMaxTokens)
	if err != nil && (errors.Is(err, ai.ErrReasoningOnlyCompletion) || errors.Is(err, ai.ErrEmptyCompletion)) {
		if cfg.Log != nil {
			cfg.Log.Warn("vision model produced no final text, retrying with larger budget",
				"component", "vision", "model", model, "error", err.Error(), "max_tokens", viewImageRetryMaxTokens)
		}
		return call(viewImageRetryMaxTokens)
	}
	return res, err
}

// visionErrorSummary keeps the model-facing failure short and never leaks
// upstream URLs/credentials; the full error is logged by the caller.
func visionErrorSummary(err error) string {
	switch {
	case errors.Is(err, ai.ErrReasoningOnlyCompletion):
		return "模型只输出推理，未给出描述"
	case errors.Is(err, ai.ErrEmptyCompletion):
		return "模型没有返回内容"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "视觉模型超时"
	default:
		return "上游接口错误"
	}
}

// truncateRunes bounds s to n runes without adding a marker: the caller decides
// how to phrase a truncated description.
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
