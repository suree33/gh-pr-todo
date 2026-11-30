package output

import (
	"encoding/json"
	"io"

	"github.com/Suree33/gh-pr-todo/internal/todotype"
	"github.com/Suree33/gh-pr-todo/pkg/types"
)

type jsonTODO struct {
	Type     string `json:"type"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Comment  string `json:"comment"`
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
			Type:     todo.Type,
			Severity: string(policy.SeverityFor(todo.Type)),
			Path:     todo.Filename,
			Line:     todo.Line,
			Comment:  todo.Comment,
		})
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(jsonResult{
		Count: len(todos),
		TODOs: items,
	})
}
