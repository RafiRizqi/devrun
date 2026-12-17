package dag

import (
	"fmt"
	"sort"
	"strings"

	"github.com/RafiRizqi/devrun/internal/config"
)

// ExecutionPlan represents a validated, deduplicated DAG execution plan for target tasks.
type ExecutionPlan struct {
	Order      []string
	Deps       map[string][]string
	Dependents map[string][]string
	Levels     [][]string
}

// Plan resolves target tasks and their transitive dependencies into an ExecutionPlan.
// It detects missing tasks/dependencies, eliminates diamond duplicates, and reports exact cycle paths.
func Plan(tasks map[string]config.TaskConfig, targets []string) (*ExecutionPlan, error) {
	if len(targets) == 0 {
		return nil, fmt.Errorf("at least one target task is required")
	}

	uniqueTargets := make([]string, 0, len(targets))
	seenTargets := make(map[string]bool, len(targets))
	for _, t := range targets {
		if _, ok := tasks[t]; !ok {
			return nil, fmt.Errorf("unknown task %q", t)
		}
		if !seenTargets[t] {
			seenTargets[t] = true
			uniqueTargets = append(uniqueTargets, t)
		}
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int)
	stack := make([]string, 0)
	subgraph := make(map[string]bool)

	var dfs func(name string) error
	dfs = func(name string) error {
		switch state[name] {
		case visiting:
			start := 0
			for i, s := range stack {
				if s == name {
					start = i
					break
				}
			}
			cycle := append(append([]string{}, stack[start:]...), name)
			return fmt.Errorf("circular dependency detected: %s", strings.Join(cycle, " -> "))
		case visited:
			return nil
		}

		state[name] = visiting
		stack = append(stack, name)
		subgraph[name] = true

		task := tasks[name]
		for _, dep := range task.Deps {
			if _, ok := tasks[dep]; !ok {
				return fmt.Errorf("task %q: unknown dependency %q", name, dep)
			}
			if err := dfs(dep); err != nil {
				return err
			}
		}

		stack = stack[:len(stack)-1]
		state[name] = visited
		return nil
	}

	for _, t := range uniqueTargets {
		if err := dfs(t); err != nil {
			return nil, err
		}
	}

	deps := make(map[string][]string, len(subgraph))
	dependents := make(map[string][]string, len(subgraph))
	inDegree := make(map[string]int, len(subgraph))

	for name := range subgraph {
		deps[name] = []string{}
		dependents[name] = []string{}
		inDegree[name] = 0
	}

	for name := range subgraph {
		seenDep := make(map[string]bool)
		for _, dep := range tasks[name].Deps {
			if seenDep[dep] {
				continue
			}
			seenDep[dep] = true
			deps[name] = append(deps[name], dep)
			dependents[dep] = append(dependents[dep], name)
			inDegree[name]++
		}
	}

	for name := range subgraph {
		sort.Strings(deps[name])
		sort.Strings(dependents[name])
	}

	// Compute deterministic topological order and depth levels via Kahn's algorithm.
	ready := make([]string, 0)
	for name, deg := range inDegree {
		if deg == 0 {
			ready = append(ready, name)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(subgraph))
	levels := make([][]string, 0)

	for len(ready) > 0 {
		level := append([]string(nil), ready...)
		levels = append(levels, level)
		order = append(order, level...)

		var nextReady []string
		for _, node := range level {
			for _, parent := range dependents[node] {
				inDegree[parent]--
				if inDegree[parent] == 0 {
					nextReady = append(nextReady, parent)
				}
			}
		}
		sort.Strings(nextReady)
		ready = nextReady
	}

	return &ExecutionPlan{
		Order:      order,
		Deps:       deps,
		Dependents: dependents,
		Levels:     levels,
	}, nil
}
