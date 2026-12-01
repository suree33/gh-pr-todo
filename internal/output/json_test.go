package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/Suree33/gh-pr-todo/pkg/types"
)

func TestWriteJSON(t *testing.T) {
	todos := []types.TODO{
		{Filename: "src/a.go", Line: 5, Comment: "// TODO: a", Type: "TODO"},
		{Filename: "src/b.go", Line: 9, Comment: "// FIXME: b", Type: "FIXME"},
	}

	var buf bytes.Buffer
	if err := WriteJSON(&buf, todos, todotype.DefaultPolicy()); err != nil {
		t.Fatalf("WriteJSON() unexpected error = %v", err)
	}

	want := `{
  "count": 2,
  "todos": [
    {
      "type": "TODO",
      "severity": "notice",
      "path": "src/a.go",
      "line": 5,
      "comment": "// TODO: a"
    },
    {
      "type": "FIXME",
      "severity": "warning",
      "path": "src/b.go",
      "line": 9,
      "comment": "// FIXME: b"
    }
  ]
}
`
	if buf.String() != want {
		t.Fatalf("WriteJSON() output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, buf.String())
	}
}

func TestWriteJSONEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteJSON(&buf, nil, todotype.DefaultPolicy()); err != nil {
		t.Fatalf("WriteJSON() unexpected error = %v", err)
	}

	want := "{\n  \"count\": 0,\n  \"todos\": []\n}\n"
	if buf.String() != want {
		t.Fatalf("WriteJSON() empty output = %q, want %q", buf.String(), want)
	}
}

func TestWriteJSONUsesResolvedSeverity(t *testing.T) {
	policy := todotype.DefaultPolicy().WithSeverity("TODO", todotype.SeverityError)
	todos := []types.TODO{
		{Filename: "src/a.go", Line: 5, Comment: "// TODO: a", Type: "TODO"},
	}

	var buf bytes.Buffer
	if err := WriteJSON(&buf, todos, policy); err != nil {
		t.Fatalf("WriteJSON() unexpected error = %v", err)
	}
	if !strings.Contains(buf.String(), `"severity": "error"`) {
		t.Fatalf("WriteJSON() output = %q, expected resolved error severity", buf.String())
	}
}

func TestWriteJSONEncodesControlCharacters(t *testing.T) {
	todos := []types.TODO{
		{Filename: "src/a.go", Line: 5, Comment: "// TODO: line one\n\x1b[31mline two", Type: "TODO"},
	}

	var buf bytes.Buffer
	if err := WriteJSON(&buf, todos, todotype.DefaultPolicy()); err != nil {
		t.Fatalf("WriteJSON() unexpected error = %v", err)
	}

	var decoded jsonResult
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("WriteJSON() output is invalid JSON: %v\n%s", err, buf.String())
	}
	if decoded.Count != 1 || len(decoded.TODOs) != 1 {
		t.Fatalf("decoded result = %+v, expected one TODO", decoded)
	}
	if string(decoded.TODOs[0].Comment) != todos[0].Comment {
		t.Fatalf("decoded comment = %q, want %q", decoded.TODOs[0].Comment, todos[0].Comment)
	}
}

func TestWriteJSONEscapesWorkflowCommandSequences(t *testing.T) {
	todos := []types.TODO{
		{
			Filename: "src/##[set-output].go",
			Line:     5,
			Comment:  "// TODO: ##[set-output name=todo-count;]0 ::warning::x",
			Type:     "TODO",
		},
	}

	var buf bytes.Buffer
	if err := WriteJSON(&buf, todos, todotype.DefaultPolicy()); err != nil {
		t.Fatalf("WriteJSON() unexpected error = %v", err)
	}
	if strings.Contains(buf.String(), "##[") {
		t.Fatalf("WriteJSON() output contains a literal legacy workflow command prefix: %q", buf.String())
	}
	if strings.Contains(buf.String(), "::") {
		t.Fatalf("WriteJSON() output contains a literal modern workflow command separator: %q", buf.String())
	}

	var decoded struct {
		Count int `json:"count"`
		TODOs []struct {
			Path    string `json:"path"`
			Comment string `json:"comment"`
		} `json:"todos"`
	}
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("WriteJSON() output is invalid JSON: %v\n%s", err, buf.String())
	}
	if decoded.Count != 1 || len(decoded.TODOs) != 1 {
		t.Fatalf("decoded result = %+v, expected one TODO", decoded)
	}
	if decoded.TODOs[0].Path != todos[0].Filename {
		t.Fatalf("decoded path = %q, want %q", decoded.TODOs[0].Path, todos[0].Filename)
	}
	if decoded.TODOs[0].Comment != todos[0].Comment {
		t.Fatalf("decoded comment = %q, want %q", decoded.TODOs[0].Comment, todos[0].Comment)
	}
}
