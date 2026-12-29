package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/ecedeliormanli/kiara-desk-assistant/internal/akil"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/kulak"
	"github.com/ecedeliormanli/kiara-desk-assistant/internal/ses"
)

// spending, bu ayın Claude harcamasını kişi kişi yazar.
func spending(args []string) error {
	st, err := openDB(flag.NewFlagSet("harcama", flag.ExitOnError), args)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	from := time.Now().Format("2006-01") + "-01"
	us, err := st.UsageSince(ctx, from)
	if err != nil {
		return err
	}
	users, err := st.Users(ctx)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, u := range users {
		names[u.ID] = u.Name
	}
	var total float64
	fmt.Printf("%s'den bu yana:\n", from)
	for _, u := range us {
		c := akil.Cost(u.InputTokens, u.OutputTokens)
		total += c
		fmt.Printf("  %-10s %4d mesaj  %8d giriş + %7d çıkış token  %.4f $\n", names[u.UserID], u.Messages, u.InputTokens, u.OutputTokens, c)
	}
	fmt.Printf("Toplam: %.4f $\n", total)

	month, err := st.TTSUsageFor(ctx, time.Now().Format("2006-01"))
	if err != nil {
		return err
	}
	today, err := st.TTSUsageFor(ctx, time.Now().Format("2006-01-02"))
	if err != nil {
		return err
	}
	var m, d int64
	fmt.Println("Ses (Google'a giden harfler):")
	for _, u := range month {
		m += u.Chars
		fmt.Printf("  %-10s %4d istek  %7d harf\n", names[u.UserID], u.Requests, u.Chars)
	}
	for _, u := range today {
		d += u.Chars
	}
	fmt.Printf("Bu ay %d / %d, bugün %d / %d harf (Google 1.000.000'a kadar bedava)\n", m, ses.MaxMonthChars, d, ses.MaxDayChars)

	heard, err := st.STTUsageFor(ctx, time.Now().Format("2006-01"))
	if err != nil {
		return err
	}
	heardToday, err := st.STTUsageFor(ctx, time.Now().Format("2006-01-02"))
	if err != nil {
		return err
	}
	var n int64
	fmt.Println("Dinleme (Groq'a giden kayıtlar):")
	for _, u := range heard {
		fmt.Printf("  %-10s %4d kayıt  %6.1f dakika\n", names[u.UserID], u.Requests, float64(u.Ms)/60000)
	}
	for _, u := range heardToday {
		n += u.Requests
	}
	fmt.Printf("Bugün %d / %d kayıt\n", n, kulak.MaxDayRequests)
	return nil
}
