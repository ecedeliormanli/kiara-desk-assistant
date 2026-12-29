package araclar

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/store"
)

func TestZamanliKart(t *testing.T) {
	k := kur(t)
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"current":{"temperature_2m":18,"apparent_temperature":17,"weather_code":0},"daily":{"weather_code":[0,0],
			"temperature_2m_max":[27,28],"temperature_2m_min":[12,13],"precipitation_probability_max":[5,0],"uv_index_max":[7.2,7]}}`))
	}))
	defer srv.Close()
	h := NewHava("Paris", 48.85, 2.35)
	h.base, h.now = srv.URL, func() time.Time { return k.now }
	k.t.SetHava(h)

	var haber []string
	k.t.SetKartHaber(func(id int64, cal bool, soz string) {
		s := "tazele"
		if cal {
			s = "cal"
		}
		if id != k.cem.ID {
			s += " YANLIŞ KİŞİ"
		}
		haber = append(haber, s)
	})
	saat := func(gun, s, d int, bekleKart int, bekleHaber string) {
		t.Helper()
		k.now, haber = time.Date(2026, 12, gun, s, d, 30, 0, trt), nil
		if err := k.t.KartTick(ctx); err != nil {
			t.Fatal(err)
		}
		ks, err := k.t.SimdikiKartlar(ctx, k.cem)
		if err != nil || len(ks) != bekleKart || strings.Join(haber, ",") != bekleHaber {
			t.Errorf("%d Aralık %02d:%02d: %d kart, haber %v, %v", gun, s, d, len(ks), haber, err)
		}
	}

	haftaIci := 1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday
	c, err := k.t.KartKaydet(ctx, store.Card{UserID: k.cem.ID, Weather: true, UV: true, Text: "Şapkanı da al", Start: 7*60 + 15, End: 8 * 60,
		Days: haftaIci, Alarm: true, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	saat(25, 7, 14, 0, "") // cuma
	saat(25, 7, 15, 1, "cal")
	saat(25, 7, 16, 1, "") // bir kez çalar
	ks, _ := k.t.SimdikiKartlar(ctx, k.cem)
	icerir(t, "kart", ks[0].Baslik+"|"+strings.Join(ks[0].Satirlar, "|"), "Hava ve UV", "UV en fazla 7 (yüksek)", "Güneş kremi sür", "Paris şu an 18°", "en az 12°, en çok 27°", "Şapkanı da al")
	if ks[0].Kalan != 43*60+30 {
		t.Errorf("kalan %d", ks[0].Kalan)
	}
	if ks, _ := k.t.SimdikiKartlar(ctx, k.efe); len(ks) != 0 {
		t.Error("Cem'in kartı Efe'de görünmemeli")
	}
	saat(25, 8, 0, 0, "tazele")
	saat(26, 7, 15, 0, "")       // cumartesi
	saat(28, 7, 40, 1, "tazele") // netbook geç açıldı: kart çıkar, alarm çalmaz

	c.Enabled = false
	if _, err := k.t.KartKaydet(ctx, c); err != nil {
		t.Fatal(err)
	}
	saat(28, 7, 41, 0, "tazele")
	c.UserID = k.efe.ID
	if _, err := k.t.KartKaydet(ctx, c); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Efe Cem'in kartını değiştirememeli: %v", err)
	}
	if err := k.t.st.DeleteCard(ctx, k.efe.ID, c.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("Efe Cem'in kartını silememeli: %v", err)
	}
	if err := k.t.st.DeleteCard(ctx, k.cem.ID, c.ID); err != nil {
		t.Fatal(err)
	}

	// bir kerelik
	if _, err := k.t.KartKaydet(ctx, store.Card{UserID: k.cem.ID, Text: "Sınav!", Start: 600, End: 1440, Date: "2026-12-29", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	saat(29, 23, 59, 1, "tazele")
	saat(30, 0, 0, 0, "tazele")
}

func TestZamanliKartHatalari(t *testing.T) {
	k := kur(t) // 25 Aralık 2026, 10:00
	for _, c := range []struct {
		k    store.Card
		want error
	}{
		{store.Card{Start: 1, End: 2, Days: 1}, errKartBos},
		{store.Card{UV: true, Start: 480, End: 480, Days: 1}, errKartSaat},
		{store.Card{UV: true, Start: 480, End: 500}, errKartGun},
		{store.Card{UV: true, Start: 480, End: 500, Date: "2026-12-25", Enabled: true}, errKartGecti},
	} {
		c.k.UserID = k.cem.ID
		if _, err := k.t.KartKaydet(t.Context(), c.k); err != c.want {
			t.Errorf("%+v: %v", c.k, err)
		}
	}
}

// Özetli kart: içi günün özeti, çıkarken bir kez okunur, o sabah ilk dokunuşta özet yine çıkmaz.
func TestOzetliKart(t *testing.T) {
	k := kur(t)
	ctx := t.Context()
	var sozler []string
	k.t.SetKartHaber(func(id int64, cal bool, soz string) { sozler = append(sozler, soz) })
	c, err := k.t.KartKaydet(ctx, store.Card{UserID: k.cem.ID, Brief: true, Start: 7 * 60, End: 8 * 60, Days: 127, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if c.Title = "Sabah"; c.Brief {
		if _, err := k.t.KartKaydet(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	for _, dk := range []int{0, 1, 30} {
		k.now = time.Date(2026, 12, 28, 7, dk, 0, 0, trt)
		if err := k.t.KartTick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(sozler) != 1 || sozler[0] != "Günaydın Cem. Bugün görevin yok." {
		t.Errorf("okunan: %q", sozler)
	}
	ks, err := k.t.SimdikiKartlar(ctx, k.cem)
	if err != nil || len(ks) != 1 || ks[0].Baslik != "Sabah" || strings.Join(ks[0].Satirlar, "/") != "Bugün görevin yok" {
		t.Errorf("kart: %+v %v", ks, err)
	}
	if _, ok, _ := k.t.SabahOzeti(ctx, k.cem); ok {
		t.Error("kart okunduktan sonra özet bir daha kendiliğinden çıkmamalı")
	}

	// saati geçtikten sonra açılan netbook kartı gösterir ama okumaz
	k.t.kartAcik, sozler = nil, nil
	if k.t.KartTick(ctx); len(sozler) != 1 || sozler[0] != "" {
		t.Errorf("geç açılışta okudu: %q", sozler)
	}
}

func TestButunGunHatirlatma(t *testing.T) {
	k := kur(t)
	ctx := t.Context()
	haber := 0
	k.t.SetKartHaber(func(id int64, cal bool, soz string) {
		if id != k.cem.ID || cal || soz != "" {
			t.Errorf("sessizce sahibine çıkmalı: %d %v %q", id, cal, soz)
		}
		haber++
	})
	gun := time.Date(2026, 12, 28, 0, 0, 0, 0, trt)
	for _, yazi := range []string{"Dedemin doğum günü", "Kargo gelecek"} {
		if _, err := k.t.st.AddReminder(ctx, store.Reminder{UserID: k.cem.ID, Kind: store.KindReminder, Text: yazi, DueAt: gun.Unix(), AllDay: true}); err != nil {
			t.Fatal(err)
		}
	}
	bak := func(now time.Time, kart, bekleHaber, bekleyen int) {
		t.Helper()
		k.now, haber = now, 0
		k.t.Tick(ctx, t.Logf)
		if err := k.t.KartTick(ctx); err != nil {
			t.Fatal(err)
		}
		ks, err := k.t.SimdikiKartlar(ctx, k.cem)
		rs, _ := k.t.st.Reminders(ctx, k.cem.ID, store.KindReminder)
		if err != nil || len(ks) != kart || haber != bekleHaber || len(rs) != bekleyen {
			t.Errorf("%s: %d kart, %d haber, %d bekleyen, %v", now, len(ks), haber, len(rs), err)
		}
		if kart > 0 && (strings.Join(ks[0].Satirlar, "|") != "Dedemin doğum günü|Kargo gelecek" || !ks[0].Donsun) {
			t.Errorf("%+v", ks[0])
		}
	}
	bak(gun.Add(-time.Hour), 0, 0, 2)
	bak(gun.Add(6*time.Hour+59*time.Minute), 0, 0, 2)
	bak(gun.Add(7*time.Hour), 1, 1, 2)
	icerir(t, "liste", k.sor(t, k.cem, "hatırlatmalarım"), "bugün bütün gün: Dedemin")
	bak(gun.Add(23*time.Hour+59*time.Minute), 1, 0, 2)
	if ks, _ := k.t.SimdikiKartlar(ctx, k.efe); len(ks) != 0 {
		t.Errorf("Efe görmemeli: %+v", ks)
	}
	bak(gun.Add(24*time.Hour), 0, 1, 0) // günü bitti: kart ve liste boşalır
}
