package main

import "testing"

func TestAPICORSCredentials(t *testing.T) {
	opt := apiCORS([]string{"https://syntropy.com.ng", "https://www.syntropy.com.ng"})
	if !opt.AllowCredentials {
		t.Fatal("AllowCredentials must be true")
	}
	if len(opt.AllowedOrigins) == 0 {
		t.Fatal("origins empty")
	}
	seen := map[string]int{}
	for _, origin := range opt.AllowedOrigins {
		if origin == "*" {
			t.Fatal("origin wildcard")
		}
		seen[origin]++
	}
	if seen["https://syntropy.com.ng"] != 1 || seen["https://admin.syntropy.com.ng"] != 1 {
		t.Fatalf("origins = %v", opt.AllowedOrigins)
	}
	for _, h := range opt.AllowedHeaders {
		if h == "*" {
			t.Fatal("header wildcard")
		}
	}
	need := []string{"Authorization", "Content-Type", "X-Syntropy-Client", "X-Request-Id"}
	have := map[string]bool{}
	for _, h := range opt.AllowedHeaders {
		have[h] = true
	}
	for _, h := range need {
		if !have[h] {
			t.Fatalf("missing header %s", h)
		}
	}

	again := apiCORS([]string{"https://admin.syntropy.com.ng", "https://syntropy.com.ng"})
	if len(again.AllowedOrigins) != 2 {
		t.Fatalf("duplicate admin origin: %v", again.AllowedOrigins)
	}
}
