package document

import (
	"os"
	"testing"
)

func TestParseAndChunk(t *testing.T) {
	// Create a temporary file with mock document paragraphs
	content := "Paragraph one of the technical filing.\n\nParagraph two with some corporate operational data.\n\nParagraph three detailing the financial stats."
	tmpFile, err := os.CreateTemp("", "sec_test_*.txt")
	if err != nil {
		t.Fatalf("failed to create temporary file: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	if _, err := tmpFile.WriteString(content); err != nil {
		t.Fatalf("failed to write mock data to temp file: %v", err)
	}

	opts := ChunkerOptions{
		ChunkSize:    50,
		ChunkOverlap: 10,
	}

	chunks, err := ParseAndChunk(tmpFile.Name(), opts)
	if err != nil {
		t.Fatalf("ParseAndChunk failed: %v", err)
	}

	if len(chunks) == 0 {
		t.Errorf("expected non-zero chunks, got 0")
	}

	// Verify that each chunk maps correctly to source file and has valid IDs
	for i, chunk := range chunks {
		if chunk.SourceFile != tmpFile.Name() {
			t.Errorf("chunk %d: expected SourceFile %s, got %s", i, tmpFile.Name(), chunk.SourceFile)
		}
		if chunk.ID == "" {
			t.Errorf("chunk %d has empty ID", i)
		}
		if chunk.ChunkIndex != i {
			t.Errorf("chunk %d: expected index %d, got %d", i, i, chunk.ChunkIndex)
		}
		if chunk.TotalChunks != len(chunks) {
			t.Errorf("chunk %d: expected total %d, got %d", i, len(chunks), chunk.TotalChunks)
		}
	}
}
