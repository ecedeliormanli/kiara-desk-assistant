package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchSummaryAndDiff(t *testing.T) {
	now := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	checks := "success"
	var gotAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode([]map[string]any{
			{"full_name": "efe/kiara", "pushed_at": now.Add(-time.Hour)},
			{"full_name": "efe/eski", "pushed_at": now.Add(-60 * 24 * time.Hour)}, // bakılmaz
		})
	})
	mux.HandleFunc("/repos/efe/kiara/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") == "open" {
			json.NewEncoder(w).Encode([]map[string]any{
				{"number": 5, "title": "Aşama 3", "html_url": "u", "head": map[string]any{"sha": "abc"}},
			})
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"number": 4, "title": "Yüz", "merged_at": now.Add(-2 * time.Hour)},
			{"number": 3, "title": "Eski", "merged_at": now.Add(-72 * time.Hour)},
			{"number": 2, "title": "Kapandı"},
			{"number": 1, "title": "Çok eski", "merged_at": now.Add(-10 * 24 * time.Hour)},
		})
	})
	mux.HandleFunc("/repos/efe/kiara/commits/abc/check-runs", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"check_runs": []map[string]any{
			{"status": "completed", "conclusion": checks},
		}})
	})
	mux.HandleFunc("/repos/efe/eski/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("eski depoya bakıldı: %s", r.URL.Path)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New("tok")
	c.SetBase(srv.URL)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	first, err := c.Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("yetki başlığı: %q", gotAuth)
	}
	if len(first.Open) != 1 || first.Open[0].Checks != ChecksPassed || len(first.Merged) != 1 || first.Merged[0].Number != 4 {
		t.Fatalf("durum: %+v", first)
	}
	if len(first.Recent) != 2 || first.Recent[0].Number != 4 || first.Recent[1].Number != 3 {
		t.Fatalf("son 7 gün: %+v", first.Recent)
	}
	s, err := c.Summary(ctx)
	if err != nil || !strings.Contains(s, "efe/kiara #5 \"Aşama 3\" [kontroller: geçti]") || !strings.Contains(s, "#4 \"Yüz\"") {
		t.Fatalf("özet: %s %v", s, err)
	}
	if Diff(nil, first) != nil {
		t.Fatal("ilk bakışta kart gösterilmemeli")
	}

	checks = "failure"
	second, _ := c.Fetch(ctx)
	ch := Diff(first, second)
	if len(ch) != 1 || ch[0].Title != "Test kırıldı" || ch[0].Lines[0] != "kiara" {
		t.Fatalf("değişiklik: %+v", ch)
	}
	if len(Diff(second, second)) != 0 {
		t.Fatal("aynı durumda kart")
	}
}

func TestChecksState(t *testing.T) {
	cases := []struct {
		runs []apiRun
		want string
	}{
		{nil, ChecksNone},
		{[]apiRun{{"completed", "success"}, {"completed", "skipped"}}, ChecksPassed},
		{[]apiRun{{"completed", "success"}, {"in_progress", ""}}, ChecksRunning},
		{[]apiRun{{"in_progress", ""}, {"completed", "failure"}}, ChecksFailed},
	}
	for _, c := range cases {
		if got := checksState(c.runs); got != c.want {
			t.Errorf("%+v: %s, beklenen %s", c.runs, got, c.want)
		}
	}
}

// Fine-grained anahtarda "Checks" izni yoksa Actions'tan, o da yoksa commit
// durumlarından bakar; izni olmayan depoyu atlar.
func TestChecksFallbackWithoutChecksPermission(t *testing.T) {
	now := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	checkRunCalls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{
			{"full_name": "efe/a", "pushed_at": now},
			{"full_name": "sirket/gizli", "pushed_at": now},
		})
	})
	mux.HandleFunc("/repos/efe/a/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") == "open" {
			json.NewEncoder(w).Encode([]map[string]any{
				{"number": 1, "title": "bir", "head": map[string]any{"sha": "s1"}},
				{"number": 2, "title": "iki", "head": map[string]any{"sha": "s2"}},
			})
			return
		}
		io.WriteString(w, "[]")
	})
	mux.HandleFunc("/repos/sirket/gizli/pulls", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Resource not accessible by personal access token"}`, http.StatusForbidden)
	})
	mux.HandleFunc("/repos/efe/a/commits/", func(w http.ResponseWriter, r *http.Request) {
		checkRunCalls++
		http.Error(w, `{"message":"Resource not accessible by personal access token"}`, http.StatusForbidden)
	})
	mux.HandleFunc("/repos/efe/a/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		conc := "success"
		if r.URL.Query().Get("head_sha") == "s2" {
			conc = "failure"
		}
		json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []map[string]any{{"status": "completed", "conclusion": conc}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := New("tok")
	c.SetBase(srv.URL)
	c.now = func() time.Time { return now }
	snap, err := c.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Open) != 2 || snap.Open[0].Checks != ChecksPassed || snap.Open[1].Checks != ChecksFailed {
		t.Fatalf("durum: %+v", snap.Open)
	}
	if checkRunCalls != 1 {
		t.Fatalf("izinsiz check-runs %d kez denendi", checkRunCalls)
	}
}
