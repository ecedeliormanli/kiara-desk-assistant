package kulak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const (
	// GroqURL, Groq'un (OpenAI uyumlu) sesten yazıya adresidir.
	GroqURL = "https://api.groq.com/openai/v1/audio/transcriptions"
	// GroqModel: Türkçede turbo sürümünden daha isabetli, ücretsiz hakkı aynı.
	GroqModel = "whisper-large-v3"
)

// errBusy: servis "şimdilik yeter" dedi (HTTP 429).
var errBusy = errors.New("dinleme servisi şu an sınırda")

// Groq, sesi yazıya çevirir. Her çağrı en fazla BİR istek yapar: yeniden
// deneme ve yönlendirme yoktur. Doğrudan çağırma; istekleri sayan Ear
// üzerinden kullan.
type Groq struct {
	key, url, model string
	client          *http.Client
}

// NewGroq, anahtarla bir istemci kurar (KIARA_GROQ_KEY).
func NewGroq(key, url, model string) *Groq {
	return &Groq{key: key, url: url, model: model, client: &http.Client{
		Timeout:       25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// heard, servisin duyduğudur.
type heard struct {
	text string
	lang string // "turkish", "english"...
	junk bool   // servis büyük olasılıkla konuşma yok diyor
}

// transcribe: lang boşsa dili servis kendisi bulur ("tr", "en").
func (g *Groq) transcribe(ctx context.Context, wav []byte, lang string) (heard, error) {
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	f, err := m.CreateFormFile("file", "ses.wav")
	if err != nil {
		return heard{}, err
	}
	f.Write(wav)
	m.WriteField("model", g.model)
	m.WriteField("response_format", "verbose_json")
	m.WriteField("temperature", "0")
	if lang != "" {
		m.WriteField("language", lang)
	}
	if err := m.Close(); err != nil {
		return heard{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url, &body)
	if err != nil {
		return heard{}, err
	}
	req.GetBody = nil // Go kendiliğinden ikinci kez göndermesin
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+g.key)
	resp, err := g.client.Do(req)
	if err != nil {
		return heard{}, fmt.Errorf("Groq'a ulaşılamadı: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return heard{}, err
	}
	var out struct {
		Text     string `json:"text"`
		Language string `json:"language"`
		Segments []struct {
			NoSpeech float64 `json:"no_speech_prob"`
			LogProb  float64 `json:"avg_logprob"`
		} `json:"segments"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	jerr := json.Unmarshal(raw, &out)
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return heard{}, fmt.Errorf("%w: %s", errBusy, out.Error.Message)
	case resp.StatusCode != http.StatusOK:
		return heard{}, fmt.Errorf("Groq %d dedi: %s", resp.StatusCode, out.Error.Message)
	case jerr != nil:
		return heard{}, fmt.Errorf("Groq'un cevabı anlaşılamadı: %w", jerr)
	}
	// Whisper'ın kendi "konuşma yok" kuralı: ikisi birden kötüyse.
	junk := len(out.Segments) > 0
	for _, s := range out.Segments {
		if s.NoSpeech < 0.6 || s.LogProb > -1 {
			junk = false
		}
	}
	return heard{text: strings.TrimSpace(out.Text), lang: strings.ToLower(out.Language), junk: junk}, nil
}
