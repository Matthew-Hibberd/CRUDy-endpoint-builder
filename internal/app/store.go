package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func statePath() (string, error) {
	home, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".apix", "state.json"), nil
}

func loadState() (State, error) {
	path, err := statePath()
	if err != nil {
		return State{}, err
	}

	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultState(), nil
	}
	if err != nil {
		return State{}, err
	}

	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, err
	}

	if len(s.Environments) == 0 {
		s.Environments = []Environment{{Name: "default", Vars: map[string]string{}}}
	}

	return s, nil
}

func saveState(s State) error {
	path, err := statePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, b, 0o644)
}

func defaultState() State {
	return State{
		Requests: []RequestConfig{},
		Environments: []Environment{
			{Name: "default", Vars: map[string]string{}},
		},
	}
}

func upsertRequest(s *State, req RequestConfig) {
	for i := range s.Requests {
		if s.Requests[i].Name == req.Name {
			s.Requests[i] = req
			return
		}
	}
	s.Requests = append(s.Requests, req)
}

func deleteRequestByIndex(s *State, idx int) {
	if idx < 0 || idx >= len(s.Requests) {
		return
	}
	s.Requests = append(s.Requests[:idx], s.Requests[idx+1:]...)
}

func upsertEnvironment(s *State, env Environment) {
	for i := range s.Environments {
		if s.Environments[i].Name == env.Name {
			s.Environments[i] = env
			return
		}
	}
	s.Environments = append(s.Environments, env)
}

func getEnvironment(s State, name string) Environment {
	for _, env := range s.Environments {
		if env.Name == name {
			return env
		}
	}
	return Environment{Name: name, Vars: map[string]string{}}
}
