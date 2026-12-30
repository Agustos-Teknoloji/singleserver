package singleserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Runs the awk program of the deploy script on small Dockerfiles.
func TestTestBuildStages(t *testing.T) {
	script, err := os.ReadFile("deploy_script.sh")
	if err != nil {
		t.Fatal(err)
	}
	program := regexp.MustCompile(`(?s)awk -v app="\$app_name" '\n(.*?)\n    ' Dockerfile`).FindSubmatch(script)
	if program == nil {
		t.Fatal("the awk program is missing")
	}
	const ruby = "FROM ruby:4 AS base\nFROM base AS build\nRUN bundle install\n"
	const rust = "FROM docker.io/library/rust:1.98 AS view-engine\nRUN cargo build\n"
	for _, tc := range []struct {
		name, app, dockerfile string
		ok                    bool
		cargo, bundler        int
	}{
		{"source build", "iesdesk-test", rust + "FROM docker.io/library/rust:1.98 AS engine\n" + ruby, true, 2, 1},
		{"engine package", "iesdesk-test", "# no cargo here\nFROM scratch AS engine_archive\n" + ruby, true, 0, 1},
		{"one Rust stage renamed", "iesdesk-test", rust + "FROM docker.io/library/rust:1.98 AS other\n" + ruby, false, 1, 1},
		{"Rust image without a stage name", "iesdesk-test", "FROM rust:1.98\n" + ruby, false, 0, 1},
		{"no Ruby build stage", "iesdesk-test", "FROM ruby:4 AS base\n", false, 0, 0},
		{"other app", "pataraz-test", ruby, true, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "Dockerfile")
			if err := os.WriteFile(file, []byte(tc.dockerfile), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("awk", "-v", "app="+tc.app, string(program[1]), file)
			var out strings.Builder
			cmd.Stdout = &out
			if err := cmd.Run(); (err == nil) != tc.ok {
				t.Fatalf("exit %v, want ok=%v", err, tc.ok)
			}
			if n := strings.Count(out.String(), "ARG CARGO_BUILD_JOBS=1"); n != tc.cargo {
				t.Fatalf("%d Cargo limits, want %d", n, tc.cargo)
			}
			if n := strings.Count(out.String(), "ARG BUNDLE_JOBS=1"); n != tc.bundler {
				t.Fatalf("%d Bundler limits, want %d", n, tc.bundler)
			}
		})
	}
}
