package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWindowsIsolatedSecrets(t *testing.T) {
	home := t.TempDir()
	id := "f12ab320910a00000000000000000000"
	var seed [32]byte
	if _, err := rand.Read(seed[:]); err != nil {
		t.Fatal("rand")
	}
	item := "https://monitor.example.org/sui/\n" + hex.EncodeToString(seed[:])
	if e := storeKey(home, id, item); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(home, id+".dpapi")
	b, err := os.ReadFile(path)
	var ciphertext []byte
	if err != nil || json.Unmarshal(b, &ciphertext) != nil || len(ciphertext) < 30 || bytes.Contains(ciphertext, []byte(item)) || bytes.Contains(b, seed[:]) {
		t.Fatal("credential storage")
	}
	v, err := readKey(home, id)
	if err != nil || v != item {
		t.Fatal("credential readback")
	}
	if err = deleteKey(home, id); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("credential removal")
	}
}
func TestWindowsSystemSnapshotReadOnly(t *testing.T) {
	a, err := readSystem("")
	if err != nil {
		t.Fatal(err)
	}
	if a.Service != "WinINet" {
		t.Fatal("unexpected network API")
	}
	d := desiredSystem(a, 46321)
	if d.Service != a.Service || d.Values["server"] != "127.0.0.1:46321" {
		t.Fatal("proxy address mismatch")
	}
	b, e := readSystem(a.Service)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("unstable system configuration")
	}
}
