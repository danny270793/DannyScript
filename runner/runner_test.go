package runner

import (
	"bytes"
	"strings"
	"testing"
)

func TestProgramRunsAndPrintsNothing(t *testing.T) {
	var out bytes.Buffer
	ok := Source("prog.ds", "x: mut int <- 1\nx <- x + 1\n1 + 2\n", &out)
	if !ok {
		t.Fatalf("expected the program to run, got:\n%s", out.String())
	}
	if out.Len() != 0 {
		t.Errorf("expected no output, got %q", out.String())
	}
}

func TestRuntimeErrorPointsAtTheFileLine(t *testing.T) {
	var out bytes.Buffer
	ok := Source("prog.ds", "x: int <- 1\nx <- 2\n", &out)
	if ok {
		t.Fatal("expected the program to fail")
	}
	if !strings.Contains(out.String(), "--> prog.ds:2:1") {
		t.Errorf("expected the error on line 2 of prog.ds, got:\n%s", out.String())
	}
}

func TestSyntaxErrorPointsAtTheFileLine(t *testing.T) {
	var out bytes.Buffer
	ok := Source("prog.ds", "x: int <- 1\n\ny: int <- (1 +", &out)
	if ok {
		t.Fatal("expected the program to fail")
	}
	if !strings.Contains(out.String(), "--> prog.ds:3:15") {
		t.Errorf("expected the error on line 3 of prog.ds, got:\n%s", out.String())
	}
}
