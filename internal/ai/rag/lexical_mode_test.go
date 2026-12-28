package rag

import "testing"

func TestLexicalModeRequiresExplicitBM25(t *testing.T) {
	for _, mode := range []string{"", "vector", "unknown", "bm25"} {
		t.Run("mode="+mode, func(t *testing.T) {
			t.Setenv("KNOWLEDGE_RETRIEVAL_MODE", mode)
			if lexicalMode() != (mode == "bm25") {
				t.Fatalf("unexpected retrieval mode for %q", mode)
			}
		})
	}
}
