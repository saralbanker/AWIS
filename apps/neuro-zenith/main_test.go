package main

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/awis/awis/internal/dsl"
)

func TestApplicationWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name, version, replies, output string
		fails                          bool
	}{
		{"complete", "1.0.0", "{\"ok\":true}\n{\"ok\":true}\n{\"ok\":true}\n",
			"{\"operation\":\"prepare\"}\n{\"operation\":\"persist\"}\n{\"operation\":\"project\"}\n{\"ok\":true,", false},
		{"missing version", "2.0.0", "", "", true},
		{"write failure", "1.0.0", "{\"ok\":true}\n{\"ok\":false}\n",
			"{\"operation\":\"prepare\"}\n{\"operation\":\"persist\"}\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			err := run(context.Background(), tc.version, strings.NewReader(tc.replies), &output)
			if (err != nil) != tc.fails {
				t.Fatalf("run returned %v", err)
			}
			if (tc.fails && output.String() != tc.output) || (!tc.fails && !strings.HasPrefix(output.String(), tc.output)) {
				t.Fatalf("unexpected application operations or outcome: %s", &output)
			}
		})
	}
}

func TestApplicationAuthoringMatchesManualV1(t *testing.T) {
	manual, err := dsl.ParseFile("../../examples/neuro-zenith/manual.workflow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	authored, _, _, err := compileWorkflow(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(manual, authored) {
		t.Fatal("manual and authored definitions differ")
	}
}
