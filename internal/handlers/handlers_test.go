package handlers

import (
	"strings"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Hello World":        "hello-world",
		"  Chef's Knife 8\"": "chef-s-knife-8",
		"Aurora Headphones":  "aurora-headphones",
		"---weird---":        "weird",
		"":                   "",
		"Café au lait":       "caf-au-lait",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseDollars(t *testing.T) {
	cases := map[string]int64{
		"19.99": 1999,
		"0":     0,
		"100":   10000,
		"abc":   0,
		"":      0,
		"0.01":  1,
	}
	for in, want := range cases {
		if got := parseDollars(in); got != want {
			t.Errorf("parseDollars(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMoney(t *testing.T) {
	if got := money(0); got != "$0.00" {
		t.Errorf("money(0) = %q", got)
	}
	if got := money(12345); got != "$123.45" {
		t.Errorf("money(12345) = %q", got)
	}
	if got := money(5); got != "$0.05" {
		t.Errorf("money(5) = %q", got)
	}
}

func TestStars(t *testing.T) {
	if got := stars(4.6); got != "★★★★★" {
		t.Errorf("stars(4.6) = %q", got)
	}
	if got := stars(2.4); got != "★★☆☆☆" {
		t.Errorf("stars(2.4) = %q", got)
	}
	if got := stars(0); got != "☆☆☆☆☆" {
		t.Errorf("stars(0) = %q", got)
	}
	if got := stars(9); got != "★★★★★" {
		t.Errorf("stars(9) = %q", got)
	}
}

func TestOrderNumber(t *testing.T) {
	a, b := orderNumber(), orderNumber()
	if !strings.HasPrefix(a, "ORD-") || len(a) != 16 {
		t.Errorf("orderNumber() = %q, bad format", a)
	}
	if a == b {
		t.Error("orderNumber() generated duplicate")
	}
}

func TestTimeAgo(t *testing.T) {
	if got := timeAgo(time.Now()); got != "just now" {
		t.Errorf("timeAgo(now) = %q", got)
	}
}
