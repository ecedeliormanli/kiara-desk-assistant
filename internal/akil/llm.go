// Package akil, Kiara'nın "akıllı" kısmıdır: kişinin yazdığını bir dil modeline
// (Claude Haiku) verir, modelin istediği araçları (görev ekle, bitir,
// listele, ekranda göster, sil) core paketindeki aynı fonksiyonlarla çalıştırır.
//
// Model, LLM arayüzünün arkasındadır: ileride başka bir sağlayıcıya geçmek
// için sadece yeni bir LLM yazmak yeter.
package akil

import (
	"context"
	"encoding/json"
)

// Tool, modele tanıtılan bir araçtır. Properties, girdisinin JSON Schema alanlarıdır.
type Tool struct {
	Name        string
	Description string
	Properties  map[string]any
	Required    []string
}

// ToolCall, modelin bir aracı çağırma isteğidir.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult, aracın sonucudur; modele geri gönderilir.
type ToolResult struct {
	CallID  string
	Content string
	IsError bool
}

// Turn, konuşmadaki bir sıradır. Kullanıcı sırası Text ya da Results taşır;
// model sırası Text/Calls taşır ve Raw içinde sağlayıcının kendi mesajını
// saklar (düşünme blokları dahil hiç değiştirmeden geri göndermek için).
type Turn struct {
	Role    string // "user" ya da "assistant"
	Text    string
	Calls   []ToolCall
	Results []ToolResult
	Raw     any
}

// Reply, modelin bir cevabıdır.
type Reply struct {
	Turn         Turn // Role "assistant"
	WantsTools   bool // model araç çağırdı, sonuçları bekliyor
	InputTokens  int64
	OutputTokens int64
}

// LLM, dil modeli sağlayıcısıdır.
type LLM interface {
	Next(ctx context.Context, system string, tools []Tool, history []Turn) (Reply, error)
}

// GitHub, depoların durumunu özetleyen kaynaktır (internal/github karşılar).
type GitHub interface {
	Summary(ctx context.Context) (string, error)
}
