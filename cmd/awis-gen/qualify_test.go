package main

import (
	"strings"
	"testing"
)

func TestCheckExecutionEvidence(t *testing.T) {
	const started = `{"Action":"run","Test":"TestPrice"}`
	const passed = `{"Action":"pass","Test":"TestPrice"}`
	const done = `{"Action":"pass"}`
	const ok = started + `{"Action":"run","Test":"TestPrice/upper"}{"Action":"pass","Test":"TestPrice/upper"}` + passed + done
	if n, err := checkTestEvents(strings.NewReader(ok), "TestPrice"); err != nil || n != 2 {
		t.Fatalf("pass: %d %v", n, err)
	}
	for _, log := range []string{
		"", done, passed + done, started + done, started + passed, started + `{"Action":"skip","Test":"TestPrice"}` + done,
		started + `{"Action":"skip","Test":"TestPrice/upper"}` + passed + done,
		started + `{"Action":"fail","Test":"TestPrice/upper"}` + passed + done,
		ok + `{"Action":"fail"}`, ok + "truncated", strings.ReplaceAll(ok, "TestPrice", "TestOther"),
	} {
		if _, err := checkTestEvents(strings.NewReader(log), "TestPrice"); err == nil {
			t.Errorf("accepted %s", log)
		}
	}
}

func TestQualifyRequiresExplicitLocalSelection(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"qualify", "-spec", "x", "-app", ".", "-out", "pkg"},
		{"verify", "-spec", "x", "-out", "pkg", "-app", "."},
		{"generate", "-spec", "x", "-out", "pkg", "-test", "TestPrice"},
		{"qualify", "-spec", "x", "-test", "TestPrice", "-out", "pkg"},
	} {
		invoke(t, 2, args...)
	}
	for _, tc := range []struct{ app, test string }{
		{"../app", "TestPrice"}, {"app/...", "TestPrice"}, {"-exec", "TestPrice"}, {"app", "TestPrice|TestB"},
		{"app", smokeTest}, {"pkg", "TestPrice"}, {"app", "./script"}, {"app", "TestPrice\\n"},
	} {
		o := options{root: root, out: "pkg", app: tc.app, test: tc.test}
		if _, err := o.qualify(t.Context(), nil, nil, nil); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}
