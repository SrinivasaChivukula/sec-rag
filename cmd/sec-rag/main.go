package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"sec-rag/pkg/pipeline"
)

// ANSI color escape codes for terminal aesthetics
const (
	ColorReset  = "\033[0m"
	ColorBlue   = "\033[34;1m"
	ColorCyan   = "\033[36;1m"
	ColorGreen  = "\033[32;1m"
	ColorYellow = "\033[33;1m"
	ColorRed    = "\033[31;1m"
	ColorPurple = "\033[35;1m"
	ColorWhite  = "\033[37;1m"
)

func printHeader() {
	fmt.Println(ColorPurple + `========================================================================` + ColorReset)
	fmt.Println(ColorBlue + `   ████████╗███████╗ ██████╗      ██████╗  █████╗  ██████╗ ` + ColorReset)
	fmt.Println(ColorBlue + `   ██╔═════╝██╔════╝██╔════╝      ██╔══██╗██╔══██╗██╔════╝ ` + ColorReset)
	fmt.Println(ColorCyan + `   ████████╗█████╗  ██║           ██████╔╝███████║██║  ███╗` + ColorReset)
	fmt.Println(ColorCyan + `   ╚════██║██╔══╝  ██║           ██╔══██╗██╔══██║██║   ██║` + ColorReset)
	fmt.Println(ColorGreen + `   ████████║███████╗╚██████╗      ██║  ██║██║  ██║╚██████╔╝` + ColorReset)
	fmt.Println(ColorGreen + `   ╚═══════╝╚══════╝ ╚═════╝      ╚═╝  ╚═╝╚═╝  ╚═╝ ╚═════╝ ` + ColorReset)
	fmt.Println(ColorPurple + `========================================================================` + ColorReset)
	fmt.Println(ColorWhite + `  SEC-RAG: Enterprise Knowledge Intelligence Agent | Go Core v1.0.0` + ColorReset)
	fmt.Println(ColorPurple + `========================================================================` + ColorReset)
}

func main() {
	// Proactively load environment variables
	_ = godotenv.Load()

	mode := flag.String("mode", "cli", "Execution mode: 'cli' (interactive) or 'server' (REST API)")
	port := flag.Int("port", 8080, "HTTP server port (only for server mode)")
	flag.Parse()

	printHeader()

	// Fetch API Keys
	claudeKey := os.Getenv("ANTHROPIC_API_KEY")
	pineconeKey := os.Getenv("PINECONE_API_KEY")
	pineconeHost := os.Getenv("PINECONE_INDEX_HOST")

	// Instantiate Pipeline
	engine := pipeline.NewPipeline(pineconeKey, pineconeHost, claudeKey)

	// Ingest sample document if it exists in local data folder
	sampleFile := "data/sample_sec.txt"
	if _, err := os.Stat(sampleFile); err == nil {
		fmt.Printf("%s[SYSTEM]%s Automatically ingesting default file: %s%s%s\n", 
			ColorYellow, ColorReset, ColorCyan, sampleFile, ColorReset)
		chunks, err := engine.IngestFile(sampleFile)
		if err != nil {
			fmt.Printf("%s[ERROR]%s Ingesting default document failed: %v\n", ColorRed, ColorReset, err)
		} else {
			fmt.Printf("%s[SUCCESS]%s Loaded %d semantic document fragments into context space.\n", 
				ColorGreen, ColorReset, chunks)
		}
	} else {
		fmt.Printf("%s[INFO]%s Standard document data directory empty or uninitialized. Standby for manual inputs.\n", 
			ColorCyan, ColorReset)
	}

	if *mode == "cli" {
		runCLIMode(engine)
	} else if *mode == "server" {
		runServerMode(engine, *port)
	} else {
		log.Fatalf("Unknown execution mode: %s. Use 'cli' or 'server'.", *mode)
	}
}

// runCLIMode triggers an interactive terminal chat sessions
func runCLIMode(engine *pipeline.Pipeline) {
	fmt.Println("\n" + ColorGreen + "⚡ Interactive Session Ready. Ask queries or type 'exit' / 'quit' to terminate." + ColorReset)
	fmt.Println(ColorCyan + "API Configuration Status:" + ColorReset)
	if engine.Claude.APIKey == "" {
		fmt.Println("  • Claude API: " + ColorYellow + "OFFLINE FALLBACK MOCK ENABLED (No key detected)" + ColorReset)
	} else {
		fmt.Println("  • Claude API: " + ColorGreen + "ACTIVE (Live Claude 3.5 Sonnet Integration)" + ColorReset)
	}
	if engine.Pinecone.APIKey == "" {
		fmt.Println("  • Pinecone DB: " + ColorYellow + "LOCAL MEMORY VECTOR SEARCH FALLBACK ENABLED (No index config)" + ColorReset)
	} else {
		fmt.Println("  • Pinecone DB: " + ColorGreen + "ACTIVE (Live Vector Database Sync)" + ColorReset)
	}
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print(ColorBlue + "sec-rag-agent> " + ColorReset)
		if !scanner.Scan() {
			break
		}
		query := strings.TrimSpace(scanner.Text())
		if len(query) == 0 {
			continue
		}
		if query == "exit" || query == "quit" {
			fmt.Println(ColorYellow + "Terminating session. Operational log closed." + ColorReset)
			break
		}

		fmt.Println(ColorCyan + "\nAnalyzing retrieved document fragments and synthesizing answer..." + ColorReset)
		result, err := engine.Query(query, 3)
		if err != nil {
			fmt.Printf("%s[ERROR]%s Processing failed: %v\n\n", ColorRed, ColorReset, err)
			continue
		}

		fmt.Println(ColorGreen + "=== Cited Answer ===" + ColorReset)
		fmt.Println(result.Answer)
		fmt.Println()

		if len(result.References) > 0 {
			fmt.Println(ColorCyan + "=== Source References ===" + ColorReset)
			for i, ref := range result.References {
				fmt.Printf(" [%d] ID: %s | Source: %s\n", i+1, ref.ChunkID, ref.SourceFile)
			}
			fmt.Println()
		}
	}
}

// runServerMode starts a lightweight, responsive JSON HTTP REST API
func runServerMode(engine *pipeline.Pipeline, port int) {
	http.HandleFunc("/ingest", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Only POST is supported", http.StatusMethodNotAllowed)
			return
		}

		var payload struct {
			FilePath string `json:"file_path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "Bad request payload", http.StatusBadRequest)
			return
		}

		chunks, err := engine.IngestFile(payload.FilePath)
		if err != nil {
			http.Error(w, fmt.Sprintf("Ingest failed: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":       "success",
			"file_path":    payload.FilePath,
			"chunks_added": chunks,
		})
	})

	http.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Only POST is supported", http.StatusMethodNotAllowed)
			return
		}

		var payload struct {
			Question string `json:"question"`
			TopK     int    `json:"top_k"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "Bad request payload", http.StatusBadRequest)
			return
		}

		if payload.TopK <= 0 {
			payload.TopK = 3
		}

		result, err := engine.Query(payload.Question, payload.TopK)
		if err != nil {
			http.Error(w, fmt.Sprintf("Query failed: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("%s[SERVER]%s SEC-RAG REST API server listening actively on %shttp://localhost%s%s...\n", 
		ColorGreen, ColorReset, ColorCyan, addr, ColorReset)
	fmt.Println("  • POST /ingest   -> body: {\"file_path\": \"string\"}")
	fmt.Println("  • POST /query    -> body: {\"question\": \"string\", \"top_k\": 3}")
	log.Fatal(http.ListenAndServe(addr, nil))
}
