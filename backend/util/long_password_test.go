package util

import (
	"strings"
	"testing"
)

func TestLongPasswordsAndSSHOnly(t *testing.T) {
	for _, p := range []string{strings.Repeat("x", 72), strings.Repeat("密", 5000)} {
		h, e := HashPassword(p)
		if e != nil || !IsHashedPassword(h) || !CheckPassword(p, h) || CheckPassword(p+"!", h) {
			t.Fatal("password verifier lost its suffix")
		}
	}
	if CheckPassword("", SSHOnlyPassword) || CheckPassword(SSHOnlyPassword, SSHOnlyPassword) || !IsHashedPassword(SSHOnlyPassword) {
		t.Fatal("disabled password accepted")
	}
}
