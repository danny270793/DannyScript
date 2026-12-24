package runner

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckFindsMissingWith(t *testing.T) {
	src := "from system/io import Stdout\n\nfrom Stdout call PrintLine \"hello\"\n"
	got := Check("x.ds", src)
	if len(got) != 1 {
		t.Fatalf("want 1 problem, got %d: %v", len(got), got)
	}
	e := got[0]
	if e.Line != 3 || e.Column != 28 || e.Length != 7 {
		t.Errorf("wrong position: line %d column %d length %d", e.Line, e.Column, e.Length)
	}
	if !strings.Contains(e.Msg, `expected "with"`) {
		t.Errorf("wrong message: %s", e.Msg)
	}
}

func TestCheckAcceptsEveryExample(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.ds")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples found: %v", err)
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// index.ds is a scratch file the author keeps editing.
		if filepath.Base(f) == "index.ds" {
			continue
		}
		if got := Check(f, string(src)); len(got) != 0 {
			t.Errorf("%s: %v", f, got)
		}
	}
}

func TestCheckJSONPrintsAnEmptyArrayForGoodSource(t *testing.T) {
	var out bytes.Buffer
	if code := CheckJSON("x.ds", strings.NewReader("define x as integer by set 1\n"), &out); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if strings.TrimSpace(out.String()) != "[]" {
		t.Errorf("want [], got %s", out.String())
	}
}

func TestCheckJSONShape(t *testing.T) {
	var out bytes.Buffer
	CheckJSON("x.ds", strings.NewReader("define x as integer = 5\n"), &out)
	var got []map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got) != 1 {
		t.Fatalf("bad JSON %q: %v", out.String(), err)
	}
	if got[0]["line"] != float64(1) || got[0]["column"] != float64(21) || got[0]["help"] == "" {
		t.Errorf("unexpected problem: %v", got[0])
	}
}

func TestCheckFindsUnknownNames(t *testing.T) {
	cases := map[string]string{
		"from system/network import Socket\n":                                    "there is no library system/network",
		"from system/io import Directory\n":                                      "Directory is not in system/io",
		"from system/io import Stdout\nfrom Stdout call GetContents\n":           "Stdout has no GetContents",
		"from nothing import A\n":                                                "there is no module nothing",
		"call Missing\n":                                                         "Missing is not defined",
		"from system/io import Stdout\nfrom Stdout call PrintLine with \"$x\"\n": "x is not defined",
		"define x as integer by set 1\nchange x to 2\n":                          "x is not mutable",
	}
	for src, want := range cases {
		got := Check("x.ds", src)
		if len(got) != 1 || got[0].Msg != want {
			t.Errorf("%q: want %q, got %v", src, want, got)
		}
	}
}
