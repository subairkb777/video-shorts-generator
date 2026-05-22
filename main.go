package main

import (
	"flag"
	"log"

	"video-shorts-generator/internal/app"
	"video-shorts-generator/internal/config"
	"video-shorts-generator/internal/preflight"
)

func main() {
	if err := preflight.Check(); err != nil {
		log.Fatalf("preflight check failed:\n%v\n", err)
	}

	if err := config.Load(".env"); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	input := flag.String("input", "", "Path to the source video file (required).")
	outputDir := flag.String("output-dir", "output", "Directory for clips and metadata.")
	provider := flag.String("provider", config.EnvOrDefault("DEFAULT_LLM_PROVIDER", "openai"), "LLM provider: openai, groq, or anthropic.")
	model := flag.String("model", "", "Override the provider model name.")
	maxClips := flag.Int("max-clips", 5, "Maximum number of clips to generate.")
	whisperModel := flag.String("whisper-model", config.EnvOrDefault("WHISPER_MODEL", "small"), "Whisper model name.")
	language := flag.String("language", "", "Optional transcription language code.")
	chunkSize := flag.Int("chunk-size", config.EnvOrDefaultInt("TRANSCRIPT_CHUNK_SIZE", 12000), "Max transcript chars per LLM chunk.")
	flag.Parse()

	if *input == "" {
		log.Fatal("--input is required")
	}

	cfg := config.Config{
		InputVideo:   *input,
		OutputDir:    *outputDir,
		Provider:     *provider,
		Model:        config.ResolveModel(*provider, *model),
		MaxClips:     *maxClips,
		WhisperModel: *whisperModel,
		Language:     *language,
		ChunkSize:    *chunkSize,
	}

	if err := app.Run(cfg); err != nil {
		log.Fatalf("error: %v", err)
	}
}
