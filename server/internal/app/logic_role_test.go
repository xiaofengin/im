package app

import (
	"context"
	"testing"
)

func TestLogicRoleBasics(t *testing.T) {
	r, err := NewLogicRole(testDeps())
	if err != nil {
		t.Fatal(err)
	}
	if r.Name() != "logic" {
		t.Errorf("Name = %q, want logic", r.Name())
	}
	fr, ok := r.(fatalReporter)
	if !ok || fr.Fatal() == nil {
		t.Error("logic 角色应实现 fatalReporter 且 Fatal 非 nil")
	}
	if err := r.Stop(context.Background()); err != nil {
		t.Errorf("Stop before Start: %v", err)
	}
	if err := r.Stop(context.Background()); err != nil {
		t.Errorf("重复 Stop: %v", err)
	}
}
