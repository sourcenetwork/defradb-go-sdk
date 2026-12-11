package defra

import (
	"testing"
)

func TestGQLResultGoShaped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		raw   string
		check func(t *testing.T, data map[string]any)
	}{
		{
			name: "object list and numbers",
			raw:  `{"data":{"Block":[{"number":12,"gas":1.5,"big":18446744073709551615,"txs":[{"n":1}],"cids":["a","b"]}]}}`,
			check: func(t *testing.T, data map[string]any) {
				rows, ok := data["Block"].([]map[string]any)
				if !ok || len(rows) != 1 {
					t.Fatalf("Block = %T %v", data["Block"], data["Block"])
				}
				row := rows[0]
				if row["number"] != int64(12) || row["gas"] != 1.5 || row["big"] != uint64(18446744073709551615) {
					t.Fatalf("numbers = %T %T %T", row["number"], row["gas"], row["big"])
				}
				if _, ok := row["txs"].([]map[string]any); !ok {
					t.Fatalf("txs = %T", row["txs"])
				}
				if _, ok := row["cids"].([]any); !ok {
					t.Fatalf("cids = %T", row["cids"])
				}
			},
		},
		{
			name: "empty list",
			raw:  `{"data":{"Block":[]}}`,
			check: func(t *testing.T, data map[string]any) {
				if rows, ok := data["Block"].([]map[string]any); !ok || len(rows) != 0 {
					t.Fatalf("Block = %T %v", data["Block"], data["Block"])
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := gqlResult(tt.raw)
			if len(res.Errors) > 0 {
				t.Fatal(res.Errors)
			}
			data, ok := res.Data.(map[string]any)
			if !ok {
				t.Fatalf("data = %T", res.Data)
			}
			tt.check(t, data)
		})
	}
}

func TestAddCollectionWithComments(t *testing.T) {
	n := start(t, nil, nil)
	sdl := "type Chain {\n    # identity, unique across the whole chain:\n    # more text.\n    hash: String\n}"
	if _, err := n.DB.AddCollection(t.Context(), sdl); err != nil {
		t.Fatal(err)
	}
}
