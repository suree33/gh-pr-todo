package main

import (
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/output"
)

func TestGroupBySet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		initial      groupBy
		input        string
		want         groupBy
		wantErr      bool
		wantErrParts []string
	}{
		{name: "file lowercase", input: "file", want: groupByFile},
		{name: "type lowercase", input: "type", want: groupByType},
		{name: "file mixed case", input: "FILE", want: groupByFile},
		{name: "type mixed case", input: "Type", want: groupByType},
		{name: "invalid", input: "bogus", wantErr: true, wantErrParts: []string{"bogus", "--group-by", `"file"`, `"type"`}},
		{name: "empty", input: "", wantErr: true, wantErrParts: []string{`""`, "--group-by", `"file"`, `"type"`}},
		{name: "invalid does not mutate existing value", initial: groupByFile, input: "bogus", want: groupByFile, wantErr: true, wantErrParts: []string{"bogus", "--group-by", `"file"`, `"type"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := tt.initial
			err := g.Set(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Set(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				msg := err.Error()
				for _, want := range tt.wantErrParts {
					if !strings.Contains(msg, want) {
						t.Errorf("Set(%q) error %q does not contain %q", tt.input, msg, want)
					}
				}
				if g != tt.want {
					t.Errorf("Set(%q) mutated value to %q, want %q", tt.input, g, tt.want)
				}
				return
			}
			if g != tt.want {
				t.Errorf("Set(%q) = %q, want %q", tt.input, g, tt.want)
			}
		})
	}
}

func TestGroupByStringAndType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		g    groupBy
		want string
	}{
		{name: "none", g: groupByNone, want: ""},
		{name: "file", g: groupByFile, want: "file"},
		{name: "type", g: groupByType, want: "type"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.g.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}

	var g groupBy
	if got := g.Type(); got != "group-by" {
		t.Errorf("Type() = %q, want %q", got, "group-by")
	}
}

func TestGroupByOutputGrouping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		g    groupBy
		want output.Grouping
	}{
		{name: "none", g: groupByNone, want: output.GroupingNone},
		{name: "file", g: groupByFile, want: output.GroupingFile},
		{name: "type", g: groupByType, want: output.GroupingType},
		{name: "unknown falls back to none", g: groupBy("bogus"), want: output.GroupingNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.g.outputGrouping(); got != tt.want {
				t.Errorf("outputGrouping() = %q, want %q", got, tt.want)
			}
		})
	}
}
