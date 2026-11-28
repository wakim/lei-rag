package rag

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updatePromptGoldens = flag.Bool("update", false, "update prompt golden files")

func TestBuildMessagesGolden(t *testing.T) {
	cdcResult := Result{
		LawShortName: "CDC",
		Article:      "Art. 49",
		Path:         "Título I",
		Content:      "O consumidor pode desistir do contrato.",
	}
	lgpdResult := Result{
		LawShortName: "LGPD",
		Article:      "Art. 7",
		Path:         "Capítulo II",
		Content:      "Tratamento de dados pessoais.",
	}

	tests := []struct {
		name     string
		question string
		history  []Turn
		results  []Result
	}{
		{
			name:     "no_history",
			question: "Posso desistir do contrato?",
			results:  []Result{cdcResult},
		},
		{
			name:     "history",
			question: "E se eu comprei na loja física?",
			history: []Turn{
				{Role: "user", Content: "Posso devolver um produto comprado pela internet?"},
				{Role: "assistant", Content: "Sim, em até 7 dias [CDC, art. 49]."},
			},
			results: []Result{cdcResult},
		},
		{
			name:     "multiple_results",
			question: "Quais trechos foram recuperados?",
			results:  []Result{lgpdResult, cdcResult},
		},
		{
			name:     "empty_context",
			question: "Qual é a resposta?",
			results:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			messages := BuildMessages(tt.question, tt.history, tt.results)
			var got bytes.Buffer
			encoder := json.NewEncoder(&got)
			encoder.SetEscapeHTML(false)
			encoder.SetIndent("", "  ")
			if err := encoder.Encode(messages); err != nil {
				t.Fatalf("encode messages: %v", err)
			}

			goldenPath := filepath.Join("testdata", "prompt_"+tt.name+".golden")
			if *updatePromptGoldens {
				if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
					t.Fatalf("create golden directory: %v", err)
				}
				if err := os.WriteFile(goldenPath, got.Bytes(), 0o644); err != nil {
					t.Fatalf("write golden file: %v", err)
				}
				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden file: %v", err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("messages differ from %s\nwant:\n%s\ngot:\n%s", goldenPath, want, got.Bytes())
			}
		})
	}
}
