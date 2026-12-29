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

func TestSetupAndTestIdentity(t *testing.T) {
	const start = `{"Action":"run","Test":"TestPrice"}`
	const end = `{"Action":"pass","Test":"TestPrice"}`
	const done = `{"Action":"pass"}`
	if n, err := checkTestEvents(strings.NewReader(done), ""); err != nil || n != 0 {
		t.Fatalf("setup %d %v", n, err)
	}
	if _, err := checkTestEvents(strings.NewReader(start+end+done), ""); err == nil {
		t.Fatal("accepted test inside setup control")
	}
	for _, body := range []string{
		start + end + start + end, start + end + end, start + strings.ReplaceAll(start+end, "TestPrice", "TestPrices") + end,
	} {
		if _, err := checkTestEvents(strings.NewReader(body+done), "TestPrice"); err == nil {
			t.Errorf("ambiguous test %s", body)
		}
	}
	for _, name := range []string{"Test", "TestÜbersicht", "Test_Price2", "Test申請"} {
		if !validTestName(name) {
			t.Errorf("rejected %s", name)
		}
	}
	for _, name := range []string{"testPrice", "Testprice", "TestPrice/sub", "Test.+", "Test Price", smokeTest} {
		if validTestName(name) {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestHandlerCoverage(t *testing.T) {
	const label = "example.test/consumer/bindings_gen.go:10: Execute "
	for _, tc := range []struct {
		line          string
		want, invalid bool
	}{
		{label + "0.0%", false, false}, {label + "100.0%", true, false},
		{"other/" + label + "100.0%", false, true}, {label + "50.0%", false, true}, {"", false, true},
	} {
		hit, err := handlerCoverage(tc.line, "example.test/consumer")
		if (err != nil) != tc.invalid || hit != tc.want {
			t.Errorf("coverage %q got %v %v", tc.line, hit, err)
		}
	}
}
