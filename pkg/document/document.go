package document

import (
	"fmt"
	"os"
	"strings"
)

// Chunk represents a semantically coherent block of text extracted from a larger document.
type Chunk struct {
	ID         string            `json:"id"`
	Content    string            `json:"content"`
	SourceFile string            `json:"source_file"`
	ChunkIndex int               `json:"chunk_index"`
	TotalChunks int              `json:"total_chunks"`
	Metadata   map[string]string `json:"metadata"`
}

// ChunkerOptions sets configurations for split size and overlap.
type ChunkerOptions struct {
	ChunkSize    int // Max characters per chunk
	ChunkOverlap int // Characters to overlap between consecutive chunks
}

// DefaultOptions returns standard robust settings for enterprise text documents.
func DefaultOptions() ChunkerOptions {
	return ChunkerOptions{
		ChunkSize:    1000,
		ChunkOverlap: 200,
	}
}

// ParseAndChunk reads a file and splits it into overlapping segments, preserving structure.
func ParseAndChunk(filePath string, opts ChunkerOptions) ([]Chunk, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	text := string(data)
	// Standardize line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")

	// Split by paragraphs to avoid dividing thoughts mid-paragraph where possible
	paragraphs := strings.Split(text, "\n\n")
	var chunks []Chunk
	var currentChunk strings.Builder
	var currentSize int
	chunkIndex := 0

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if len(para) == 0 {
			continue
		}

		// If a single paragraph is larger than chunk size, split it by sentences or lines
		if len(para) > opts.ChunkSize {
			// Flush existing chunk first
			if currentBuilderSize := currentChunk.Len(); currentBuilderSize > 0 {
				chunks = append(chunks, Chunk{
					Content:    strings.TrimSpace(currentChunk.String()),
					SourceFile: filePath,
					ChunkIndex: chunkIndex,
					Metadata:   make(map[string]string),
				})
				chunkIndex++
				currentChunk.Reset()
				currentSize = 0
			}

			// Split oversized paragraph by lines
			lines := strings.Split(para, "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if len(line) == 0 {
					continue
				}

				if currentSize+len(line)+1 > opts.ChunkSize {
					// Commit this chunk
					if currentChunk.Len() > 0 {
						chunks = append(chunks, Chunk{
							Content:    strings.TrimSpace(currentChunk.String()),
							SourceFile: filePath,
							ChunkIndex: chunkIndex,
							Metadata:   make(map[string]string),
						})
						chunkIndex++
					}

					// Retain overlap from last chunk if space permits
					overlapStart := currentChunk.Len() - opts.ChunkOverlap
					if overlapStart < 0 {
						overlapStart = 0
					}
					overlapText := currentChunk.String()[overlapStart:]
					currentChunk.Reset()
					currentChunk.WriteString(overlapText)
					currentChunk.WriteString("\n")
					currentChunk.WriteString(line)
					currentSize = currentChunk.Len()
				} else {
					if currentChunk.Len() > 0 {
						currentChunk.WriteString("\n")
					}
					currentChunk.WriteString(line)
					currentSize = currentChunk.Len()
				}
			}
			continue
		}

		// Standard sliding paragraph consolidation
		if currentSize+len(para)+2 > opts.ChunkSize {
			chunks = append(chunks, Chunk{
				Content:    strings.TrimSpace(currentChunk.String()),
				SourceFile: filePath,
				ChunkIndex: chunkIndex,
				Metadata:   make(map[string]string),
			})
			chunkIndex++

			// Create overlapping prefix
			overlapText := ""
			fullText := currentChunk.String()
			if len(fullText) > opts.ChunkOverlap {
				overlapText = fullText[len(fullText)-opts.ChunkOverlap:]
			} else {
				overlapText = fullText
			}

			currentChunk.Reset()
			currentChunk.WriteString(overlapText)
			currentChunk.WriteString("\n\n")
			currentChunk.WriteString(para)
			currentSize = currentChunk.Len()
		} else {
			if currentChunk.Len() > 0 {
				currentChunk.WriteString("\n\n")
			}
			currentChunk.WriteString(para)
			currentSize = currentChunk.Len()
		}
	}

	// Commit any trailing text
	if currentChunk.Len() > 0 {
		chunks = append(chunks, Chunk{
			Content:    strings.TrimSpace(currentChunk.String()),
			SourceFile: filePath,
			ChunkIndex: chunkIndex,
			Metadata:   make(map[string]string),
		})
		chunkIndex++
	}

	// Populate metadata and precise chunk IDs
	total := len(chunks)
	for i := range chunks {
		chunks[i].TotalChunks = total
		chunks[i].ID = fmt.Sprintf("chunk-%s-%03d", sanitizeFilename(filePath), i)
		chunks[i].Metadata["source"] = filePath
		chunks[i].Metadata["chunk_id"] = chunks[i].ID
		chunks[i].Metadata["index"] = fmt.Sprintf("%d", i)
		chunks[i].Metadata["total"] = fmt.Sprintf("%d", total)
	}

	return chunks, nil
}

// sanitizeFilename extracts clean path identifiers for vector IDs
func sanitizeFilename(path string) string {
	parts := strings.Split(path, string(os.PathSeparator))
	filename := parts[len(parts)-1]
	filename = strings.ReplaceAll(filename, ".", "_")
	filename = strings.ReplaceAll(filename, "-", "_")
	return strings.ToLower(filename)
}
