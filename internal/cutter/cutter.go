// Package cutter cuts video clips from a source file using FFmpeg.
package cutter

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"video-shorts-generator/internal/models"
	"video-shorts-generator/internal/utils"
)

// CutClips cuts each ClipMetadata out of videoPath and writes the results to outputDir.
func CutClips(videoPath string, clips []models.ClipMetadata, outputDir string) ([]models.CutClipResult, error) {
	if err := utils.EnsureDirectory(outputDir); err != nil {
		return nil, err
	}
	results := make([]models.CutClipResult, 0, len(clips))
	for _, clip := range clips {
		outPath := filepath.Join(outputDir, fmt.Sprintf("clip_%03d.mp4", clip.ClipNumber))
		if err := cutOne(videoPath, clip, outPath); err != nil {
			return nil, err
		}
		results = append(results, models.CutClipResult{
			ClipNumber: clip.ClipNumber,
			OutputPath: outPath,
			Metadata:   clip,
		})
	}
	return results, nil
}

func cutOne(videoPath string, clip models.ClipMetadata, outputPath string) error {
	out, err := exec.Command(
		"ffmpeg", "-y",
		"-ss", fmt.Sprintf("%.3f", clip.StartTime),
		"-i", videoPath,
		"-t", fmt.Sprintf("%.3f", clip.Duration()),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "18",
		"-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart",
		outputPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed for clip %d: %s", clip.ClipNumber, strings.TrimSpace(string(out)))
	}
	return nil
}
