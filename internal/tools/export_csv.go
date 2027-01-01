package tools

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
)

func exportCSV(_ context.Context, input map[string]any) (map[string]any, error) {
	rows, ok := input["rows"].([]any)
	if !ok || len(rows) == 0 || len(rows) > 1000 {
		return nil, fmt.Errorf("rows must be a nonempty array of up to 1000 arrays")
	}
	var str strings.Builder
	writer := csv.NewWriter(&str)
	for _, item := range rows {
		cells, ok := item.([]any)
		if !ok || len(cells) == 0 || len(cells) > 100 {
			return nil, fmt.Errorf("invalid CSV row")
		}
		row := make([]string, len(cells))
		for i, cell := range cells {
			switch v := cell.(type) {
			case string:
				row[i] = v
			case float64, bool:
				row[i] = fmt.Sprint(v)
			case nil:
			default:
				return nil, fmt.Errorf("invalid CSV cell")
			}
			if len(row[i]) > 10000 {
				return nil, fmt.Errorf("CSV cell too long")
			}
			trimmed := strings.TrimLeft(row[i], " \t\r\n")
			if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
				row[i] = "'" + row[i]
			}
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
		if str.Len() > 1000000 {
			return nil, fmt.Errorf("CSV too large")
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return map[string]any{"filename": "export.csv", "csv": str.String()}, nil
}
func init() {
	Register(Tool{"export_csv", "Convert rows (array of arrays of scalar values) to downloadable CSV", []string{"rows"}, exportCSV})
}
