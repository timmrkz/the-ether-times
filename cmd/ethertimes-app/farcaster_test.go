package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/keys"
	istore "ethertimes/internal/store"
)

// Farcaster is off until the user switches it on, and casts nothing
// without its key and signer saved. Set up, the brief's thread is cast
// with the key and the signer saved, into the channel Settings names.
func TestTheBriefIsCastOnFarcasterOnlyOnceSetUpAndSwitchedOn(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	var mu sync.Mutex
	var got []map[string]string
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		in := map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&in)
		got, key = append(got, in), r.Header.Get("x-api-key")
		_, _ = w.Write([]byte(`{"success":true,"cast":{"hash":"0x00000000000000000000000000000000000003e8","author":{"fid":42}}}`))
	}))
	t.Cleanup(srv.Close)
	s := &EtherTimes{store: memoryStore(), neynar: srv.Client(), neynarAt: srv.URL}
	set := func(k string, v string) {
		t.Helper()
		if err := s.store.data.Update(func(d *istore.Data) error {
			return d.SetSetting(k, json.RawMessage(v), time.Now()) //nolint:forbidigo // when the setting changed, which the test does not read
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.store.keys.Set(keys.Neynar, "neynar-key"); err != nil {
		t.Fatal(err)
	}
	if err := s.store.keys.Set(keys.FarcasterSigner, "signer-uuid"); err != nil {
		t.Fatal(err)
	}
	if n := s.networks(); len(n) != 0 {
		t.Fatalf("with Farcaster off, as it starts, the brief is cast on %v", n)
	}
	set(istore.PublishFarcaster, "true")
	if err := s.store.keys.Remove(keys.FarcasterSigner); err != nil {
		t.Fatal(err)
	}
	if n := s.networks(); len(n) != 0 {
		t.Fatalf("with no signer saved the brief is cast on %v", n)
	}
	if err := s.store.keys.Set(keys.FarcasterSigner, "signer-uuid"); err != nil {
		t.Fatal(err)
	}
	set(istore.FarcasterChannel, strconv.Quote("/Base"))
	n := s.networks()
	if len(n) != 1 || n[0].Name() != istore.NetworkFarcaster {
		t.Fatalf("set up, the brief is cast on %v", n)
	}
	if _, err := n[0].Post(context.Background(), "Friday's brief", ""); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0]["signer_uuid"] != "signer-uuid" || got[0]["channel_id"] != "base" || key != "neynar-key" {
		t.Errorf("Neynar was asked %v with key %q", got, key)
	}
}
