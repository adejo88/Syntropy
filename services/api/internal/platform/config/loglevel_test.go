package config

import (
	"log/slog"
	"testing"
)

func TestParseLogLevel(t *testing.T) {
	if ParseLogLevel("debug") != slog.LevelDebug {
		t.Fatal("debug")
	}
	if ParseLogLevel("ERROR") != slog.LevelError {
		t.Fatal("error")
	}
	if ParseLogLevel("") != slog.LevelInfo {
		t.Fatal("default")
	}
}
