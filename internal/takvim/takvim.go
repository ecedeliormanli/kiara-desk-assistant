// Package takvim, ay ve gün adlarının Türkçesini (Go'nun kendisi sadece İngilizcesini bilir),
// resmi tatilleri, bayramları ve dini geceleri bilir (tatil.go). İnternete çıkmaz.
package takvim

import "time"

var (
	aylar  = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
	gunler = [...]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
)

func Ay(m time.Month) string    { return aylar[m-1] }
func Gun(g time.Weekday) string { return gunler[g] }
