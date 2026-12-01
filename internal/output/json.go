package output

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/Suree33/gh-pr-todo/pkg/types"
)

// workflowCommandSafeString prevents literal workflow command sequences in Actions logs without changing the decoded JSON value.
type workflowCommandSafeString string

func (s workflowCommandSafeString) MarshalJSON() ([]byte, error) {
	encoded, err := json.Marshal(string(s))
	if err != nil {
		return nil, err
	}
	encoded = bytes.ReplaceAll(encoded, []byte("##["), []byte(`#\u0023[`))
	encoded = bytes.ReplaceAll(encoded, []byte("::"), []byte(`:\u003a`))
	return encoded, nil
}

type jsonTODO struct {
	Type     workflowCommandSafeString `json:"type"`
	Severity workflowCommandSafeString `json:"severity"`
	Path     workflowCommandSafeString `json:"path"`
	Line     int                       `json:"line"`
	Comment  workflowCommandSafeString `json:"comment"`
}

type jsonResult struct {
	Count int        `json:"count"`
	TODOs []jsonTODO `json:"todos"`
}

// WriteJSON writes TODO scan results as machine-readable JSON.
func WriteJSON(w io.Writer, todos []types.TODO, policy todotype.Policy) error {
	items := make([]jsonTODO, 0, len(todos))
	for _, todo := range todos {
		items = append(items, jsonTODO{
			Type:     workflowCommandSafeString(todo.Type),
			Severity: workflowCommandSafeString(policy.SeverityFor(todo.Type)),
			Path:     workflowCommandSafeString(todo.Filename),
			Line:     todo.Line,
			Comment:  workflowCommandSafeString(todo.Comment),
		})
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(jsonResult{
		Count: len(todos),
		TODOs: items,
	})
}
