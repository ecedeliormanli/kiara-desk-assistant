package mcpsrv

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/core"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

type fakeFace struct{ titles []string }

func (f *fakeFace) Show(userID int64, mode, title string, lines []string, secs int) {
	f.titles = append(f.titles, title)
}

// Uydurma değer: gerçek bir anahtara benzemesin.
var secret = strings.Repeat("x", 36)

func setup(t *testing.T) (*httptest.Server, *core.Service, *fakeFace) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.AddUser(context.Background(), "Efe", "#e91e63", "x")
	svc := core.New(st, nil)
	face := &fakeFace{}
	h, err := Handler(svc, Config{Secret: secret, User: "Efe", Face: face})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, svc, face
}

func TestShortSecretRefused(t *testing.T) {
	if _, err := Handler(nil, Config{Secret: "kisa"}); err == nil {
		t.Fatal("kısa gizli anahtar kabul edildi")
	}
}

// Boş kişi "herkes" demek değildir: kapı hiç açılmaz.
func TestEmptyUserRefused(t *testing.T) {
	for _, kisi := range []string{"", "  "} {
		if _, err := Handler(nil, Config{Secret: secret, User: kisi}); err == nil {
			t.Fatalf("%q kabul edildi", kisi)
		}
	}
}

func TestWrongPathIs404(t *testing.T) {
	srv, _, _ := setup(t)
	for _, p := range []string{"/", "/mcp", "/mcp/yanlis", "/mcp/" + secret[:len(secret)-1], "/api/board"} {
		resp, err := http.Post(srv.URL+p, "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", p, resp.StatusCode)
		}
	}
}

func TestToolsOverMCP(t *testing.T) {
	srv, svc, face := setup(t)
	ctx := context.Background()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp/" + secret, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	tl, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tl.Tools {
		names[tool.Name] = true
		if tool.Name == "kiara_gorev_sil" && (tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint) {
			t.Error("silme aracı yıkıcı olarak işaretlenmemiş")
		}
	}
	for _, n := range []string{"kiara_gorevler", "kiara_gorev_ekle", "kiara_gorev_bitir", "kiara_gorev_sil", "kiara_ekranda_goster", "kiara_harcama"} {
		if !names[n] {
			t.Errorf("%s yok", n)
		}
	}
	if names["kiara_github"] {
		t.Error("GitHub anahtarı yokken GitHub aracı var")
	}

	call := func(name string, args map[string]any) string {
		t.Helper()
		r, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if r.IsError {
			t.Fatalf("%s hata: %v", name, r.Content[0].(*mcp.TextContent).Text)
		}
		return r.Content[0].(*mcp.TextContent).Text
	}

	if out := call("kiara_gorev_ekle", map[string]any{"liste": "aile", "baslik": "Süt al"}); !strings.Contains(out, "Süt al") {
		t.Fatalf("ekle: %s", out)
	}
	if out := call("kiara_gorevler", nil); !strings.Contains(out, "\"Süt al\"") {
		t.Fatalf("liste: %s", out)
	}
	efe, _ := svc.Store().User(ctx, 1)
	b, _ := svc.Board(ctx, efe)
	if len(b.Family) != 1 || b.Family[0].Source != core.SourceClaude {
		t.Fatalf("pano: %+v", b.Family)
	}
	id := b.Family[0].ID
	call("kiara_gorev_bitir", map[string]any{"id": id})
	call("kiara_ekranda_goster", map[string]any{"baslik": "Merhaba", "satirlar": []string{"telefondan"}})
	if len(face.titles) != 1 || face.titles[0] != "Merhaba" {
		t.Fatalf("yüz: %v", face.titles)
	}
	call("kiara_gorev_sil", map[string]any{"id": id})
	if _, err := svc.Store().Task(ctx, id); err == nil {
		t.Fatal("silinmedi")
	}
	if out := call("kiara_harcama", nil); !strings.Contains(out, "$") {
		t.Fatalf("harcama: %s", out)
	}
}
