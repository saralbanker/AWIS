// The Neuro-Zenith application starts this command and owns every operation
// behind the private pipe. No note content or database credentials enter AWIS.
package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/awis/awis/internal/authoring"
	"github.com/awis/awis/internal/core"
	"github.com/awis/awis/internal/engine"
	"github.com/awis/awis/internal/runner/native"
	"github.com/awis/awis/internal/storage"
)

//go:embed intent.yaml
var intent []byte

const namespace = "neuro-zenith"

type handler struct {
	id   string
	send *json.Encoder
	recv *bufio.Scanner
}

func (h handler) ID() string { return "neuro-zenith." + h.id + "@1.0.0" }

func (h handler) Execute(_ core.StepContext) (core.StepResult, error) {
	if err := h.send.Encode(map[string]string{"operation": h.id}); err != nil {
		return core.StepResult{}, err
	}
	if !h.recv.Scan() {
		return core.StepResult{}, errors.New("application response missing or too large")
	}
	var reply struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal(h.recv.Bytes(), &reply); err != nil || !reply.OK {
		return core.StepResult{}, errors.New("application operation failed")
	}
	return core.StepResult{}, nil
}

func compileWorkflow(send *json.Encoder, recv *bufio.Scanner) (*core.WorkflowDefinition, []core.StepHandler, authoring.PackageInfo, error) {
	catalog := make(map[string]authoring.ApplicationComponent)
	for _, id := range []string{"prepare", "persist", "project"} {
		h := handler{id: id, send: send, recv: recv}
		catalog[id+"@1.0.0"] = authoring.ApplicationComponent{
			Contract: authoring.Component{
				ID: id, Version: "1.0.0", Kind: "native", Handler: h.ID(), Timeout: "5s", MaxAttempts: 1,
			},
			Handler: h,
		}
	}
	return authoring.CompileApplication(intent, namespace, catalog)
}

func run(ctx context.Context, version string, in io.Reader, out io.Writer) error {
	send := json.NewEncoder(out)
	recv := bufio.NewScanner(in)
	recv.Buffer(make([]byte, 128), 1024)
	def, handlers, info, err := compileWorkflow(send, recv)
	if err != nil {
		return err
	}
	db, err := storage.Open(":memory:", time.Now)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	store := storage.NewSQLiteStorage(db, time.Now)
	if err := store.RegisterWorkflow(ctx, *def); err != nil {
		return err
	}
	runner := native.New()
	for _, h := range handlers {
		runner.Register(h)
	}
	eng := engine.New(store, map[core.StepType]engine.Runner{core.StepTypeNative: runner}, engine.Config{}, nil)
	id, err := eng.SubmitExact(ctx, namespace, def.ID, core.SemVer(version), nil)
	if err != nil {
		return err
	}

	for range 16 {
		if err := eng.Tick(ctx); err != nil {
			return err
		}
		instance, err := store.GetInstance(ctx, id)
		if err != nil {
			return err
		}
		switch instance.Status {
		case core.InstanceStatusCompleted:
			return send.Encode(map[string]any{"ok": true, "version": instance.DefinitionVersion, "workflow_sha256": info.WorkflowSHA256})
		case core.InstanceStatusFailed:
			return errors.New("workflow handler failed")
		}
	}
	return errors.New("workflow exceeded the tick limit")
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: neuro-zenith-awis <exact-version>")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	err := run(ctx, os.Args[1], os.Stdin, os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
