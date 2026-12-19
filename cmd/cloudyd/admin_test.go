package main

import (
	"github.com/Markio520/Cloudy-Music/internal/privatecloud"
	"strings"
	"testing"
)

func TestAdminPasswordStdin(t *testing.T) {
	for _, s := range []string{"", "  ", strings.Repeat("a", 257)} {
		if _, err := readAdminHash(strings.NewReader(s)); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
	for _, s := range []string{" 测试 \n", strings.Repeat("a", 256)} {
		if got, err := readAdminHash(strings.NewReader(s)); err != nil || got != privatecloud.HashAdminPassword(s) {
			t.Fatal("password bytes changed")
		}
	}
}
