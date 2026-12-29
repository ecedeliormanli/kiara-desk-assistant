package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestUserByName(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	cem, err := st.AddUser(ctx, "Cem", "#00c234", "eski")
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.UserByName(ctx, "cem")
	if err != nil || u.ID != cem.ID {
		t.Fatalf("%+v %v", u, err)
	}
	if _, err := st.UserByName(ctx, "Deniz"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := st.SetPin(ctx, u.ID, "yeni"); err != nil {
		t.Fatal(err)
	}
	if u, _ = st.User(ctx, u.ID); u.PinHash != "yeni" {
		t.Fatal("PIN değişmedi")
	}
}
