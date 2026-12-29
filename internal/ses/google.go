package ses

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// GoogleURL, Google Cloud Text-to-Speech adresidir.
const GoogleURL = "https://texttospeech.googleapis.com/v1/text:synthesize"

// Google, metni sese çevirir. Her çağrı en fazla BİR ücretli istek yapar:
// yeniden deneme ve yönlendirme yoktur. Doğrudan çağırma; harfleri sayan
// Speaker üzerinden kullan.
type Google struct {
	key, url string
	client   *http.Client
}

// NewGoogle, anahtarla bir istemci kurar (KIARA_GOOGLE_TTS_KEY).
func NewGoogle(key, url string) *Google {
	return &Google{key: key, url: url, client: &http.Client{
		Timeout:       25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (g *Google) synthesize(ctx context.Context, text, lang, voice string) (Sound, error) {
	type m = map[string]any
	body, err := json.Marshal(m{
		"input":       m{"text": text},
		"voice":       m{"languageCode": lang, "name": lang + "-Chirp3-HD-" + voice},
		"audioConfig": m{"audioEncoding": "LINEAR16", "sampleRateHertz": 24000},
	})
	if err != nil {
		return Sound{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url, bytes.NewReader(body))
	if err != nil {
		return Sound{}, err
	}
	req.GetBody = nil // Go kendiliğinden ikinci kez göndermesin
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", g.key)
	resp, err := g.client.Do(req)
	if err != nil {
		return Sound{}, fmt.Errorf("Google'a ulaşılamadı: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Sound{}, err
	}
	var out struct {
		Audio []byte `json:"audioContent"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	jerr := json.Unmarshal(raw, &out)
	if resp.StatusCode != http.StatusOK {
		return Sound{}, fmt.Errorf("Google %d dedi: %s", resp.StatusCode, out.Error.Message)
	}
	if jerr != nil || len(out.Audio) == 0 {
		return Sound{}, errors.New("Google'dan ses gelmedi")
	}
	return ParseWAV(out.Audio)
}
