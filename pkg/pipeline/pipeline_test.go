package pipeline

import (
	"os"
	"testing"

	"sec-rag/pkg/document"
)

func TestRAGPipelineLocalFallback(t *testing.T) {
	// Initialize with empty keys to force offline local-fallback configurations
	engine := NewPipeline("", "", "")

	// Write mock SEC text file
	content := "Zenith reported fiscal revenue of $142.8 million in FY2025.\n\nThe research teams launched the SEC-RAG system."
	tmpFile, err := os.CreateTemp("", "pipeline_test_*.txt")
	if err != nil {
		t.Fatalf("failed to create temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("failed to write mock data to temp file: %v", err)
	}

	// 1. Ingest File with custom chunk size to verify multi-chunking
	chunks, err := engine.IngestFileWithOptions(tmpFile.Name(), document.ChunkerOptions{ChunkSize: 65, ChunkOverlap: 10})
	if err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if chunks != 2 {
		t.Errorf("expected 2 chunks, got %d", chunks)
	}

	if len(engine.LocalIndex) != 2 {
		t.Errorf("expected local fallback index length to be 2, got %d", len(engine.LocalIndex))
	}

	// 2. Query Pipeline (Local Fallback Similarity Search)
	result, err := engine.Query("What was the FY2025 revenue?", 1)
	if err != nil {
		t.Fatalf("pipeline query failed: %v", err)
	}

	if result.Answer == "" {
		t.Errorf("expected synthesized answer, got empty string")
	}

	if len(result.References) == 0 {
		t.Errorf("expected reference tracking citation, got 0 references")
	} else {
		ref := result.References[0]
		if ref.SourceFile != tmpFile.Name() {
			t.Errorf("expected source file reference %s, got %s", tmpFile.Name(), ref.SourceFile)
		}
	}
}
