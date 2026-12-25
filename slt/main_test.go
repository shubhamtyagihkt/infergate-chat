// Service level tests (SLTs) for infergate-chat, built on
// go.versusclub.in/arena. They build the real binaries and drive them over
// HTTP; nothing is faked. See the README for the prerequisites.
package slt_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.versusclub.in/arena"

	"github.com/shubhamtyagihkt/infergate-chat/slt/harness"
)

var (
	chat    = &harness.Chat{Binary: harness.Binary{Package: "."}}
	ollama  = &harness.Ollama{}
	gateway = &harness.Gateway{Binary: harness.Binary{Package: "./cmd/infergate"}, Ollama: ollama}
	// orchestrator stays unbuilt if its source tree is not there.
	orchestrator     = &harness.Binary{Package: "./cmd/orchestrator"}
	haveOrchestrator bool
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	repo := filepath.Dir(wd) // slt/ lives in the repository root
	chat.Binary.Dir = repo
	gateway.Binary.Dir = harness.EnvOr("SLT_GATEWAY_DIR", filepath.Join(repo, "..", "infergate-lite"))
	orchestrator.Dir = harness.EnvOr("SLT_ORCHESTRATOR_DIR", filepath.Join(repo, "..", "infergate-orchestrator"))

	services := []arena.LifeCycle{ollama, gateway, chat}
	_, err = os.Stat(filepath.Join(orchestrator.Dir, "cmd", "orchestrator"))
	if haveOrchestrator = err == nil; haveOrchestrator {
		services = append(services, orchestrator)
	} else if !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "slt:", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := arena.StartAll(ctx, services...); err != nil {
		fmt.Fprintln(os.Stderr, "slt: starting infrastructure:", err)
		return 1
	}
	code := m.Run()
	if err := arena.StopAll(context.Background(), services...); err != nil {
		fmt.Fprintln(os.Stderr, "slt: stopping infrastructure:", err)
	}
	return code
}
