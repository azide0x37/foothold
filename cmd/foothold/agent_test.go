package main

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAgentGuide(t *testing.T) {
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var guide struct {
		SchemaVersion int    `json:"schema_version"`
		RootMarker    string `json:"root_marker"`
		Guides        map[string]string
		Executable    string
		LocalExamples map[string][]string `json:"local_examples"`
		Commands      map[string]struct {
			Default       string
			ApplyFlag     string `json:"apply_flag"`
			RequiresPiOff bool   `json:"requires_pi_off"`
		}
	}
	if err := json.Unmarshal(read("docs/agent.json"), &guide); err != nil {
		t.Fatal(err)
	}
	if guide.SchemaVersion != 1 || guide.RootMarker != "AGENTS.md" || guide.Executable != "./dist/foothold" {
		t.Fatal("unexpected agent entry point")
	}
	manifest := "\n" + string(read("scripts/bundle-files.txt"))
	files := []string{guide.RootMarker, "docs/agent.json", strings.TrimPrefix(guide.Executable, "./")}
	for _, name := range []string{"skill", "interface", "setup", "operator", "security", "acceptance"} {
		files = append(files, guide.Guides[name])
	}
	for _, file := range files {
		if file == "" || !strings.Contains(manifest, "\n"+file+"\n") {
			t.Errorf("missing agent file in release manifest: %q", file)
		}
	}

	// Keep the copyable examples strictly local. Never execute arguments from the guide.
	if !reflect.DeepEqual(guide.LocalExamples, map[string][]string{
		"help":      {"help"},
		"setup":     {"preview", "--services", "--port", "0"},
		"directory": {"preview", "--home", "--port", "0"},
	}) {
		t.Error("review the local help and loopback examples")
	}
	if guide.Commands["help"].Default != "local_help" || guide.Commands["preview"].Default != "loopback_demo" ||
		!guide.Commands["verify"].RequiresPiOff || guide.Commands["prepare"].Default != "create_private_kit" ||
		guide.Commands["catalog"].Default != "listen_and_poll_gateway" {
		t.Error("missing immediate command effects")
	}
	// Probe flag parsing only. --help stops before any command accesses a kit or gateway.
	for _, command := range []string{"preview", "unifi", "provision", "grant", "revoke", "write", "prepare", "verify", "catalog"} {
		info := guide.Commands[command]
		if info.Default == "" || !strings.Contains(usage, "  foothold "+command+" ") {
			t.Errorf("missing %s in guide or CLI help", command)
		}
		hasApply := errors.Is(run([]string{command, "--apply=false", "--help"}), flag.ErrHelp)
		if hasApply && info.ApplyFlag != "--apply" || !hasApply && info.ApplyFlag != "" {
			t.Errorf("%s: incorrect apply flag %q", command, info.ApplyFlag)
		}
	}
}
