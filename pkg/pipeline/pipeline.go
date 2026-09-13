package pipeline

import (
	"fmt"
	"strings"

	"sec-rag/pkg/document"
	"sec-rag/pkg/llm"
	"sec-rag/pkg/vector"
)

// Reference details the source segment cited in generation.
type Reference struct {
	SourceFile string `json:"source_file"`
	ChunkID    string `json:"chunk_id"`
	Index      int    `json:"index"`
	Content    string `json:"content"`
}

// RAGResult aggregates the AI synthesized response and matching source chunks.
type RAGResult struct {
	Answer     string      `json:"answer"`
	References []Reference `json:"references"`
}

// Pipeline orchestrates document parsing, embedding generation, vector indexing, and RAG synthesis.
type Pipeline struct {
	Embedder   *vector.LocalSemanticEmbedder
	Pinecone   *vector.PineconeClient
	Claude     *llm.ClaudeClient
	LocalIndex []document.Chunk // Local in-memory fallback index
}

// NewPipeline initializes a fully orchestrated RAG engine.
func NewPipeline(pineconeKey, pineconeHost, claudeKey string) *Pipeline {
	return &Pipeline{
		Embedder:   vector.NewLocalEmbedder(),
		Pinecone:   vector.NewPineconeClient(pineconeKey, pineconeHost),
		Claude:     llm.NewClaudeClient(claudeKey),
		LocalIndex: []document.Chunk{},
	}
}

// IngestFile chunks and indexes a document locally and in Pinecone using default options.
func (p *Pipeline) IngestFile(filePath string) (int, error) {
	return p.IngestFileWithOptions(filePath, document.DefaultOptions())
}

// IngestFileWithOptions chunks and indexes a document with specified ChunkerOptions.
func (p *Pipeline) IngestFileWithOptions(filePath string, opts document.ChunkerOptions) (int, error) {
	chunks, err := document.ParseAndChunk(filePath, opts)
	if err != nil {
		return 0, fmt.Errorf("ingestion chunking failed: %w", err)
	}

	// Index in local memory fallback
	p.LocalIndex = append(p.LocalIndex, chunks...)

	// If Pinecone is configured, upload the embeddings
	if p.Pinecone.APIKey != "" && p.Pinecone.Host != "" {
		var records []vector.VectorRecord
		for _, chunk := range chunks {
			embedding := p.Embedder.ComputeEmbedding(chunk.Content)
			
			// Map metadata fields
			meta := map[string]interface{}{
				"content":     chunk.Content,
				"source_file": chunk.SourceFile,
				"chunk_index": float64(chunk.ChunkIndex),
				"chunk_id":    chunk.ID,
			}

			records = append(records, vector.VectorRecord{
				ID:       chunk.ID,
				Values:   embedding,
				Metadata: meta,
			})
		}

		// Perform batch upsert
		err = p.Pinecone.Upsert(records, "sec-rag-documents")
		if err != nil {
			return 0, fmt.Errorf("failed to upsert vectors to Pinecone: %w", err)
		}
	}

	return len(chunks), nil
}

// Query executes a vector search and calls Claude for a cited synthesis.
func (p *Pipeline) Query(question string, topK int) (*RAGResult, error) {
	var matchedChunks []document.Chunk
	var references []Reference

	// Step 1: Search relevant documents
	if p.Pinecone.APIKey != "" && p.Pinecone.Host != "" {
		queryEmbedding := p.Embedder.ComputeEmbedding(question)
		matches, err := p.Pinecone.Query(queryEmbedding, topK, "sec-rag-documents")
		if err != nil {
			return nil, fmt.Errorf("vector index query failed: %w", err)
		}

		for _, match := range matches {
			content, _ := match.Metadata["content"].(string)
			source, _ := match.Metadata["source_file"].(string)
			idx, _ := match.Metadata["chunk_index"].(float64)
			cid, _ := match.Metadata["chunk_id"].(string)

			matchedChunks = append(matchedChunks, document.Chunk{
				ID:         cid,
				Content:    content,
				SourceFile: source,
				ChunkIndex: int(idx),
			})

			references = append(references, Reference{
				SourceFile: source,
				ChunkID:    cid,
				Index:      int(idx),
				Content:    content,
			})
		}
	} else {
		// Fallback Local Memory Search (computes similarity against all loaded chunks)
		matches := p.localVectorSearch(question, topK)
		for _, chunk := range matches {
			matchedChunks = append(matchedChunks, chunk)
			references = append(references, Reference{
				SourceFile: chunk.SourceFile,
				ChunkID:    chunk.ID,
				Index:      chunk.ChunkIndex,
				Content:    chunk.Content,
			})
		}
	}

	// Step 2: Build Context Prompt
	var contextBuilder strings.Builder
	for _, chunk := range matchedChunks {
		contextBuilder.WriteString(fmt.Sprintf("--- START OF FRAGMENT [%s] (Source: %s) ---\n", chunk.ID, chunk.SourceFile))
		contextBuilder.WriteString(chunk.Content)
		contextBuilder.WriteString(fmt.Sprintf("\n--- END OF FRAGMENT [%s] ---\n\n", chunk.ID))
	}

	// Step 3: Construct System System Prompt with strict guidelines
	systemPrompt := `You are SEC-RAG, an advanced Enterprise Knowledge Intelligence Agent.
Your objective is to provide high-accuracy, production-ready synthesis of the retrieved technical document fragments.

STRICT INSTRUCTIONS:
1. ONLY formulate answers using the text explicitly provided in the source fragments. Do NOT assume, extrapolate, or use outside knowledge.
2. If the answer cannot be confidently deduced from the fragments, state: "I am unable to answer this question based on the provided enterprise documentation."
3. You MUST cite every claim, metric, or structural detail back to its specific Source Fragment ID (e.g., [chunk_sample_txt_001]). Place citations directly next to the factual statement.
4. Keep the output clean, highly organized, and structured in markdown bullets or key value layouts where appropriate.`

	// Step 4: Construct user prompt
	userPrompt := fmt.Sprintf("Retrieved Context Documents:\n\n%s\nUser Question: %s\n\nPlease synthesize a cited response:", 
		contextBuilder.String(), question)

	// Step 5: Execute LLM generation
	answer, err := p.Claude.GenerateAnswer(userPrompt, systemPrompt)
	if err != nil {
		return nil, fmt.Errorf("llm answer generation failed: %w", err)
	}

	return &RAGResult{
		Answer:     answer,
		References: references,
	}, nil
}

// localVectorSearch ranks loaded chunks based on cosine similarity of local embeddings
func (p *Pipeline) localVectorSearch(query string, topK int) []document.Chunk {
	if len(p.LocalIndex) == 0 {
		return nil
	}

	queryVec := p.Embedder.ComputeEmbedding(query)
	type scoreRecord struct {
		chunk document.Chunk
		score float32
	}

	var scores []scoreRecord
	for _, chunk := range p.LocalIndex {
		chunkVec := p.Embedder.ComputeEmbedding(chunk.Content)
		score := cosineSimilarity(queryVec, chunkVec)
		scores = append(scores, scoreRecord{chunk: chunk, score: score})
	}

	// Simple bubble sort for TopK (since TopK is small and list sizes are typical for CLI RAG)
	for i := 0; i < len(scores)-1; i++ {
		for j := 0; j < len(scores)-i-1; j++ {
			if scores[j].score < scores[j+1].score {
				scores[j], scores[j+1] = scores[j+1], scores[j]
			}
		}
	}

	limit := topK
	if limit > len(scores) {
		limit = len(scores)
	}

	result := make([]document.Chunk, limit)
	for i := 0; i < limit; i++ {
		result[i] = scores[i].chunk
	}

	return result
}

// cosineSimilarity computes unit dot product between normalized vectors
func cosineSimilarity(v1, v2 []float32) float32 {
	if len(v1) != len(v2) || len(v1) == 0 {
		return 0
	}
	var dotProduct float32
	for i := range v1 {
		dotProduct += v1[i] * v2[i]
	}
	return dotProduct
}
