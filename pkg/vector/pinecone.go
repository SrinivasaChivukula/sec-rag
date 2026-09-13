package vector

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"
)

// VectorRecord represents a vector point stored in Pinecone
type VectorRecord struct {
	ID       string                 `json:"id"`
	Values   []float32              `json:"values"`
	Metadata map[string]interface{} `json:"metadata"`
}

// UpsertRequest defines the payload for Pinecone's upsert API
type UpsertRequest struct {
	Vectors   []VectorRecord `json:"vectors"`
	Namespace string         `json:"namespace,omitempty"`
}

// QueryRequest defines the search query for Pinecone's index
type QueryRequest struct {
	Namespace       string                 `json:"namespace,omitempty"`
	Vector          []float32              `json:"vector"`
	TopK            int                    `json:"topK"`
	IncludeValues   bool                   `json:"includeValues"`
	IncludeMetadata bool                   `json:"includeMetadata"`
	Filter          map[string]interface{} `json:"filter,omitempty"`
}

// Match represents a single retrieved search result
type Match struct {
	ID       string                 `json:"id"`
	Score    float32                `json:"score"`
	Metadata map[string]interface{} `json:"metadata"`
}

// QueryResponse represents Pinecone's search response
type QueryResponse struct {
	Matches   []Match `json:"matches"`
	Namespace string  `json:"namespace"`
}

// PineconeClient handles communication with a specific Pinecone index host.
type PineconeClient struct {
	APIKey  string
	Host    string // e.g. "https://sec-rag-index-12345.svc.gcp-starter.pinecone.io"
	Client  *http.Client
}

// NewPineconeClient scaffolds a custom Pinecone REST client.
func NewPineconeClient(apiKey, host string) *PineconeClient {
	return &PineconeClient{
		APIKey: apiKey,
		Host:   host,
		Client: &http.Client{Timeout: 10 * time.Second},
	}
}

// Upsert uploads vector documents to the Pinecone index.
func (p *PineconeClient) Upsert(records []VectorRecord, namespace string) error {
	if p.APIKey == "" || p.Host == "" {
		// Mock local bypass if credentials are empty
		return nil
	}

	url := fmt.Sprintf("%s/vectors/upsert", p.Host)
	reqBody := UpsertRequest{
		Vectors:   records,
		Namespace: namespace,
	}

	jsonBytes, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("failed to serialize upsert request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Api-Key", p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.Client.Do(req)
	if err != nil {
		return fmt.Errorf("pinecone request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("pinecone returned non-200 status: %d", resp.StatusCode)
	}

	return nil
}

// Query searches the Pinecone index for similar vector points.
func (p *PineconeClient) Query(vector []float32, topK int, namespace string) ([]Match, error) {
	if p.APIKey == "" || p.Host == "" {
		// Mock local bypass if credentials are empty - returns empty slice
		return []Match{}, nil
	}

	url := fmt.Sprintf("%s/query", p.Host)
	reqBody := QueryRequest{
		Vector:          vector,
		TopK:            topK,
		IncludeMetadata: true,
		IncludeValues:   false,
		Namespace:       namespace,
	}

	jsonBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize query request: %w", err)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create http request: %w", err)
	}

	req.Header.Set("Api-Key", p.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pinecone request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("pinecone returned non-200 status: %d", resp.StatusCode)
	}

	var queryResp QueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&queryResp); err != nil {
		return nil, fmt.Errorf("failed to parse query response: %w", err)
	}

	return queryResp.Matches, nil
}

// LocalSemanticEmbedder produces deterministic mock embeddings when live APIs are disabled.
// It maps input strings onto a 1536-dimensional hyper-sphere usingSHA-256 hash segments.
type LocalSemanticEmbedder struct {
	Dimension int
}

// NewLocalEmbedder generates custom high-dimension dummy embeddings.
func NewLocalEmbedder() *LocalSemanticEmbedder {
	return &LocalSemanticEmbedder{Dimension: 1536}
}

// ComputeEmbedding maps text onto a high-dimensional vector deterministically.
func (e *LocalSemanticEmbedder) ComputeEmbedding(text string) []float32 {
	vector := make([]float32, e.Dimension)
	
	// Create seed hash from text content
	hash := sha256.Sum256([]byte(text))
	seed := binary.BigEndian.Uint64(hash[0:8])

	// Seed LCG PRNG for vector values
	a := uint64(6364136223846793005)
	c := uint64(1442695040888963407)

	var normSum float64
	for i := 0; i < e.Dimension; i++ {
		seed = a*seed + c
		// Map onto [-1.0, 1.0]
		val := float32(float64(int32(seed)) / float64(math.MaxInt32))
		vector[i] = val
		normSum += float64(val * val)
	}

	// Normalize vector to unit length
	norm := math.Sqrt(normSum)
	if norm > 0 {
		for i := 0; i < e.Dimension; i++ {
			vector[i] = float32(float64(vector[i]) / norm)
		}
	}

	return vector
}

// CosineSimilarity computes unit dot product between normalized vectors
func CosineSimilarity(v1, v2 []float32) float32 {
	if len(v1) != len(v2) || len(v1) == 0 {
		return 0
	}
	var dotProduct float32
	for i := range v1 {
		dotProduct += v1[i] * v2[i]
	}
	return dotProduct
}

// cosineSimilarity provides unexported package alias for backward compatibility
func cosineSimilarity(v1, v2 []float32) float32 {
	return CosineSimilarity(v1, v2)
}
