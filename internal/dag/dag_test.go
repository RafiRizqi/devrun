package dag

import (
	"reflect"
	"strings"
	"testing"

	"github.com/RafiRizqi/devrun/internal/config"
)

func TestPlan_SingleAndLinear(t *testing.T) {
	tasks := map[string]config.TaskConfig{
		"fmt":   {Cmds: []string{"gofmt"}},
		"vet":   {Deps: []string{"fmt"}, Cmds: []string{"go vet"}},
		"build": {Deps: []string{"vet"}, Cmds: []string{"go build"}},
		"other": {Cmds: []string{"echo unused"}},
	}

	plan, err := Plan(tasks, []string{"build"})
	if err != nil {
		t.Fatalf("Plan failed: %v", err)
	}

	wantOrder := []string{"fmt", "vet", "build"}
	if !reflect.DeepEqual(plan.Order, wantOrder) {
		t.Fatalf("got order %v, want %v", plan.Order, wantOrder)
	}
	if _, included := plan.Deps["other"]; included {
		t.Fatalf("unrelated task 'other' should not be in plan")
	}
}

func TestPlan_DiamondDeduplicationAndLevels(t *testing.T) {
	//   base
	//   /  \
	//  a    b
	//   \  /
	//   app
	tasks := map[string]config.TaskConfig{
		"base": {Cmds: []string{"echo base"}},
		"a":    {Deps: []string{"base"}},
		"b":    {Deps: []string{"base"}},
		"app":  {Deps: []string{"b", "a", "a"}}, // duplicate dep also handled
	}

	plan, err := Plan(tasks, []string{"app"})
	if err != nil {
		t.Fatalf("Plan failed: %v", err)
	}

	wantOrder := []string{"base", "a", "b", "app"}
	if !reflect.DeepEqual(plan.Order, wantOrder) {
		t.Fatalf("got order %v, want %v", plan.Order, wantOrder)
	}

	wantLevels := [][]string{
		{"base"},
		{"a", "b"},
		{"app"},
	}
	if !reflect.DeepEqual(plan.Levels, wantLevels) {
		t.Fatalf("got levels %v, want %v", plan.Levels, wantLevels)
	}
}

func TestPlan_MultipleTargets(t *testing.T) {
	tasks := map[string]config.TaskConfig{
		"gen":  {},
		"lint": {Deps: []string{"gen"}},
		"test": {Deps: []string{"gen"}},
	}

	plan, err := Plan(tasks, []string{"test", "lint"})
	if err != nil {
		t.Fatalf("Plan failed: %v", err)
	}

	wantOrder := []string{"gen", "lint", "test"}
	if !reflect.DeepEqual(plan.Order, wantOrder) {
		t.Fatalf("got order %v, want %v", plan.Order, wantOrder)
	}
}

func TestPlan_MissingTargetOrDep(t *testing.T) {
	tasks := map[string]config.TaskConfig{
		"a": {Deps: []string{"missing"}},
	}

	if _, err := Plan(tasks, []string{"nope"}); err == nil || !strings.Contains(err.Error(), "unknown task \"nope\"") {
		t.Fatalf("expected unknown task error, got %v", err)
	}
	if _, err := Plan(tasks, []string{"a"}); err == nil || !strings.Contains(err.Error(), "unknown dependency \"missing\"") {
		t.Fatalf("expected unknown dependency error, got %v", err)
	}
}

func TestPlan_Cycles(t *testing.T) {
	t.Run("self cycle", func(t *testing.T) {
		tasks := map[string]config.TaskConfig{
			"a": {Deps: []string{"a"}},
		}
		_, err := Plan(tasks, []string{"a"})
		if err == nil || !strings.Contains(err.Error(), "a -> a") {
			t.Fatalf("expected self cycle error a -> a, got %v", err)
		}
	})

	t.Run("three-node cycle", func(t *testing.T) {
		tasks := map[string]config.TaskConfig{
			"a": {Deps: []string{"b"}},
			"b": {Deps: []string{"c"}},
			"c": {Deps: []string{"a"}},
		}
		_, err := Plan(tasks, []string{"a"})
		if err == nil || !strings.Contains(err.Error(), "circular dependency detected: a -> b -> c -> a") {
			t.Fatalf("expected 3-node cycle error, got %v", err)
		}
	})
}
