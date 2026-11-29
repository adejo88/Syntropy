package main

import (
	"os"
	"strings"
	"testing"
)

func TestCmdAPIMainDoesNotConstructAuthula(t *testing.T) {
	body, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, "authula.New") {
		t.Fatal("main.go calls authula.New")
	}
	if strings.Contains(text, "identity/authula") {
		t.Fatal("main.go imports the authula adapter")
	}
	if !strings.Contains(text, "buildIdentity(") {
		t.Fatal("main.go does not build the identity provider")
	}
	idBody, err := os.ReadFile("identity.go")
	if err != nil {
		t.Fatal(err)
	}
	idText := string(idBody)
	if strings.Contains(idText, `case "local":`) {
		t.Fatal("identity.go still has a local staff provider")
	}
	if !strings.Contains(idText, "SYNTROPY_IDENTITY_PROVIDER must be authula") {
		t.Fatal("identity.go does not refuse a non-authula provider")
	}
	if !strings.Contains(idText, "authula.Open(") {
		t.Fatal("identity.go does not open Authula")
	}
	if !strings.Contains(idText, "idProvider := local.New(authSvc, tokenSvc)") {
		t.Fatal("identity.go does not keep the local adapter for agent tokens")
	}
}
