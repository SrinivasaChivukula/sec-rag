package vector

import (
	"math"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	// Test orthogonal vectors (dot product = 0)
	v1 := []float32{1.0, 0.0, 0.0}
	v2 := []float32{0.0, 1.0, 0.0}
	sim := cosineSimilarity(v1, v2)
	if math.Abs(float64(sim)) > 1e-6 {
		t.Errorf("expected orthogonal similarity to be 0, got %f", sim)
	}

	// Test identical vectors (dot product = 1)
	v3 := []float32{1.0, 2.0, 3.0}
	// Normalize for testing unit similarity
	var norm float64
	for _, val := range v3 {
		norm += float64(val * val)
	}
	norm = math.Sqrt(norm)
	v3Norm := []float32{v3[0]/float32(norm), v3[1]/float32(norm), v3[2]/float32(norm)}

	simIdentical := cosineSimilarity(v3Norm, v3Norm)
	if math.Abs(float64(simIdentical)-1.0) > 1e-6 {
		t.Errorf("expected similarity of identical normalized vectors to be 1.0, got %f", simIdentical)
	}
}

func TestLocalSemanticEmbedder(t *testing.T) {
	embedder := NewLocalEmbedder()
	text := "Sample enterprise record for RAG testing"
	vec := embedder.ComputeEmbedding(text)

	// Validate output dimension
	if len(vec) != 1536 {
		t.Errorf("expected dimension 1536, got %d", len(vec))
	}

	// Validate unit vector length (should normalize to 1)
	var sum float64
	for _, val := range vec {
		sum += float64(val * val)
	}
	length := math.Sqrt(sum)
	if math.Abs(length-1.0) > 1e-5 {
		t.Errorf("expected unit vector length 1.0, got %f", length)
	}

	// Test determinism (identical texts produce identical vectors)
	vec2 := embedder.ComputeEmbedding(text)
	for i := range vec {
		if vec[i] != vec2[i] {
			t.Errorf("embeddings are non-deterministic at index %d", i)
		}
	}
}
