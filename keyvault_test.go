package main

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestVaultRoundTrip(t *testing.T) {
	k := bytes.Repeat([]byte{4}, 32)
	in := []byte("offline example only")
	sealed, e := sealRecord(k, in)
	if e != nil || bytes.Contains(sealed, in) {
		t.Fatal("seal")
	}
	out, e := unsealRecord(k, sealed)
	if e != nil || !bytes.Equal(out, in) {
		t.Fatal("read")
	}
	if _, e := readVault(t.TempDir()); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("should not contact keychain on fresh install")
	}
}
