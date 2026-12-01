package main

import (
	"slices"
	"testing"
)

func TestSplitTopLevel(t *testing.T) {
	got := splitTopLevel("provideServerHTTP, wire.Bind(new(biz.TxManager), new(*data.Data)), newApp", ',')
	want := []string{"provideServerHTTP", " wire.Bind(new(biz.TxManager), new(*data.Data))", " newApp"}
	if !slices.Equal(got, want) {
		t.Fatalf("splitTopLevel = %#v, want %#v", got, want)
	}
}

func TestMatchingParen(t *testing.T) {
	s := "wire.Build(provideServerHTTP, wire.Bind(new(A), new(B)), newApp)"
	open := len("wire.Build")
	got := matchingParen(s, open)
	if got != len(s)-1 {
		t.Fatalf("matchingParen = %d, want %d", got, len(s)-1)
	}
}

func TestSnake(t *testing.T) {
	for in, want := range map[string]string{
		"Platform":    "platform",
		"PingService": "ping_service",
		"Demo":        "demo",
	} {
		if got := snake(in); got != want {
			t.Errorf("snake(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateName(t *testing.T) {
	for _, name := range []string{"trade", "store-front", "a1"} {
		if err := validateName(name); err != nil {
			t.Errorf("validateName(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"Trade", "../x", "", "a"} {
		if err := validateName(name); err == nil {
			t.Errorf("validateName(%q) = nil, want error", name)
		}
	}
}

func TestDesiredProviders(t *testing.T) {
	tgt := &appTarget{
		Layer: "service",
		Services: []serviceInfo{{
			GoName:  "Demo",
			Methods: []methodInfo{{Name: "Ping"}},
		}},
	}
	got := desiredProviders(genOptions{SQLC: true, Biz: true}, tgt)
	for _, want := range []string{"provideServerHTTP", "provideServerGRPC", "data.NewData", "biz.NewDemoUsecase", "service.NewDemoService", "server.NewGRPCServer", "newApp"} {
		if !slices.Contains(got, want) {
			t.Errorf("desiredProviders 缺 %q: %#v", want, got)
		}
	}
}
