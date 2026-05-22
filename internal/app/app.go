// Package app wires the pipeline together and is the single point of orchestration.
package app

import (
	"context"
	"fmt"
	"path/filepath"

	"video-shorts-generator/internal/config"
	"video-shorts-generator/internal/cutter"
	"video-shorts-generator/internal/llm"
	"video-shorts-generator/internal/models"
	"video-shorts-generator/internal/transcriber"
	"video-shorts-generator/internal/utils"
)

// Run executes the full pipeline for the given configuration.
func Run(cfg config.Config) error {
	ctx := context.Background()

	videoPath, err := filepath.Abs(filepath.Clean(cfg.InputVideo))
	if err != nil {
		return fmt.Errorf("resolve input path: %w", err)
	}
	if err := utils.ValidateInputVideo(videoPath); err != nil {
		return err
	}

	outputDir, err := filepath.Abs(filepath.Clean(cfg.OutputDir))
	if err != nil {
		return fmt.Errorf("resolve output dir: %w", err)
	}
	if err := utils.EnsureDirectory(outputDir); err != nil {
		return err
	}

	duration, err := utils.GetVideoDuration(videoPath)
	if err != nil {
		return err
	}

	transcript, err := transcriber.Ensure(videoPath, outputDir, cfg.WhisperModel, cfg.Language)
	if err != nil {
		return err
	}

	llmClient, err := llm.NewClient(cfg.Provider, cfg.Model)
	if err != nil {
		return err
	}
	analyzer := llm.NewAnalyzer(llmClient, cfg.ChunkSize)

	candidates, err := analyzer.AnalyzeTranscript(ctx, transcript.Segments, filepath.Base(videoPath), cfg.MaxClips, duration)
	if err != nil {
		return err
	}

	var valid []models.ClipMetadata
	for _, c := range candidates {
		if err := utils.ValidateClip(c, duration); err != nil {
			fmt.Printf("[app] skipping clip: %v\n", err)
			continue
		}
		valid = append(valid, c)
	}

	selected := utils.SelectBestClips(valid, cfg.MaxClips)
	if len(selected) == 0 {
		fmt.Println("[app] no valid clips found after validation and de-duplication")
		return nil
	}

	results, err := cutter.CutClips(videoPath, selected, outputDir)
	if err != nil {
		return err
	}

	for _, result := range results {
		metaPath := result.OutputPath[:len(result.OutputPath)-len(filepath.Ext(result.OutputPath))] + ".txt"
		if err := utils.WriteText(metaPath, utils.BuildMetadataText(result.Metadata)); err != nil {
			return err
		}
	}

	fmt.Printf("[app] generated %d clip(s) → %s\n", len(results), outputDir)
	return nil
}
