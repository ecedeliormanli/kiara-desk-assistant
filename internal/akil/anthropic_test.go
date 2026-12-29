package akil

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Sahte bir Messages API sunucusuyla Claude adaptörünü dener (gerçek API yok, para yok).
func TestClaudeAdapterRoundTrip(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		json.Unmarshal(b, &m)
		bodies = append(bodies, m)
		w.Header().Set("Content-Type", "application/json")
		if len(bodies) == 1 {
			io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5",
				"content":[{"type":"thinking","thinking":"","signature":"sig"},
				           {"type":"tool_use","id":"tu_1","name":"gorev_ekle","input":{"liste":"aile","baslik":"Süt al"}}],
				"stop_reason":"tool_use","usage":{"input_tokens":500,"output_tokens":40}}`)
			return
		}
		io.WriteString(w, `{"id":"msg_2","type":"message","role":"assistant","model":"claude-haiku-5-5",
			"content":[{"type":"text","text":"Ekledim!"}],
			"stop_reason":"end_turn","usage":{"input_tokens":600,"output_tokens":10}}`)
	}))
	defer srv.Close()

	c := &Claude{client: anthropic.NewClient(option.WithAPIKey("test-key"), option.WithBaseURL(srv.URL), option.WithMaxRetries(0)), model: HaikuModel}
	ctx := context.Background()
	hist := []Turn{{Role: "user", Text: "süt ekle"}}
	r, err := c.Next(ctx, "sistem", Tools(), hist)
	if err != nil {
		t.Fatal(err)
	}
	if !r.WantsTools || len(r.Turn.Calls) != 1 || r.Turn.Calls[0].Name != ToolAdd || r.InputTokens != 500 {
		t.Fatalf("cevap: %+v", r)
	}
	if !strings.Contains(string(r.Turn.Calls[0].Input), "Süt al") {
		t.Fatalf("girdi: %s", r.Turn.Calls[0].Input)
	}
	first := bodies[0]
	if first["model"] != "claude-haiku-5-5" || first["output_config"].(map[string]any)["effort"] != "low" {
		t.Fatalf("istek: %v", first)
	}
	if n := len(first["tools"].([]any)); n != len(Tools()) {
		t.Fatalf("araç sayısı %d", n)
	}

	hist = append(hist, r.Turn, Turn{Role: "user", Results: []ToolResult{{CallID: "tu_1", Content: "Eklendi"}}})
	r2, err := c.Next(ctx, "sistem", Tools(), hist)
	if err != nil || r2.WantsTools || r2.Turn.Text != "Ekledim!" {
		t.Fatalf("%+v %v", r2, err)
	}
	// ikinci istekte modelin mesajı (düşünme bloğu dahil) aynen geri gitmeli, sonra tool_result
	msgs := bodies[1]["messages"].([]any)
	asst := msgs[1].(map[string]any)["content"].([]any)
	if asst[0].(map[string]any)["type"] != "thinking" || asst[1].(map[string]any)["type"] != "tool_use" {
		t.Fatalf("asistan mesajı değişmiş: %v", asst)
	}
	res := msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if res["type"] != "tool_result" || res["tool_use_id"] != "tu_1" {
		t.Fatalf("tool_result: %v", res)
	}
}

// Model yanıtlamayı reddetse de token'ları bütçeye yazılabilsin.
func TestRefusalStillReportsTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5",
			"content":[],"stop_reason":"refusal","usage":{"input_tokens":500,"output_tokens":3}}`)
	}))
	defer srv.Close()
	c := &Claude{client: anthropic.NewClient(option.WithAPIKey("test-key"), option.WithBaseURL(srv.URL), option.WithMaxRetries(0)), model: HaikuModel}
	r, err := c.Next(context.Background(), "sistem", nil, []Turn{{Role: "user", Text: "?"}})
	if !errors.Is(err, ErrModel) || r.InputTokens != 500 || r.OutputTokens != 3 {
		t.Fatalf("%+v %v", r, err)
	}
}
