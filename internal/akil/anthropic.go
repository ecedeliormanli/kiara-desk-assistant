package akil

import (
	"context"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// HaikuModel, Kiara'nın kullandığı model. Ucuz ve hızlı.
const HaikuModel = "claude-haiku-5-5"

// Claude, Anthropic Messages API ile konuşan LLM'dir.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude, API anahtarıyla bir istemci kurar. Anahtar koda yazılmaz:
// netbook'ta /etc/kiara/kiara.env dosyasından ortam değişkeni olarak gelir.
func NewClaude(apiKey, model string) *Claude {
	if model == "" {
		model = HaikuModel
	}
	return &Claude{
		client: anthropic.NewClient(option.WithAPIKey(apiKey)),
		model:  model,
	}
}

func (c *Claude) Next(ctx context.Context, system string, tools []Tool, history []Turn) (Reply, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: 2048,
		System:    []anthropic.TextBlockParam{{Text: system}},
		// Ev işleri için derin düşünmeye gerek yok: az düşün, az harca.
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
	}
	for _, t := range tools {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: anthropic.ToolInputSchemaParam{Properties: t.Properties, Required: t.Required},
		}
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	for _, turn := range history {
		m, err := toParam(turn)
		if err != nil {
			return Reply{}, err
		}
		params.Messages = append(params.Messages, m)
	}

	resp, err := c.client.Messages.New(ctx, params)
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			switch apiErr.StatusCode {
			case 401:
				return Reply{}, fmt.Errorf("%w: API anahtarı geçersiz", ErrModel)
			case 402, 403:
				return Reply{}, fmt.Errorf("%w: kredi ya da harcama limiti doldu", ErrModel)
			case 429:
				return Reply{}, fmt.Errorf("%w: çok sık soruldu, biraz bekle", ErrModel)
			}
		}
		return Reply{}, fmt.Errorf("%w: %v", ErrModel, err)
	}
	r := Reply{
		Turn:         Turn{Role: "assistant", Raw: resp.ToParam()},
		InputTokens:  resp.Usage.InputTokens,
		OutputTokens: resp.Usage.OutputTokens,
	}
	if resp.StopReason == anthropic.StopReasonRefusal {
		return r, fmt.Errorf("%w: model bu isteği yanıtlamadı", ErrModel) // parası yine de sayılsın
	}
	for _, block := range resp.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			if r.Turn.Text != "" {
				r.Turn.Text += "\n"
			}
			r.Turn.Text += b.Text
		case anthropic.ToolUseBlock:
			r.Turn.Calls = append(r.Turn.Calls, ToolCall{ID: b.ID, Name: b.Name, Input: []byte(b.JSON.Input.Raw())})
		}
	}
	r.WantsTools = resp.StopReason == anthropic.StopReasonToolUse && len(r.Turn.Calls) > 0
	return r, nil
}

func toParam(t Turn) (anthropic.MessageParam, error) {
	if t.Role == "assistant" {
		if m, ok := t.Raw.(anthropic.MessageParam); ok {
			return m, nil // modelin kendi mesajı, olduğu gibi
		}
		return anthropic.NewAssistantMessage(anthropic.NewTextBlock(t.Text)), nil
	}
	var blocks []anthropic.ContentBlockParamUnion
	for _, res := range t.Results {
		blocks = append(blocks, anthropic.NewToolResultBlock(res.CallID, res.Content, res.IsError))
	}
	if t.Text != "" {
		blocks = append(blocks, anthropic.NewTextBlock(t.Text))
	}
	if len(blocks) == 0 {
		return anthropic.MessageParam{}, errors.New("boş kullanıcı sırası")
	}
	return anthropic.NewUserMessage(blocks...), nil
}
