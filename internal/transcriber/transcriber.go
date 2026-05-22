package transcriber

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"video-shorts-generator/internal/models"
	"video-shorts-generator/internal/utils"
)

// Ensure returns a TranscriptArtifact for the video, generating one if needed.
func Ensure(videoPath, outputDir, whisperModel, language string) (*models.TranscriptArtifact, error) {
	stem := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))

	for _, pair := range candidatePaths(videoPath, outputDir) {
		segs, err := loadSegments(pair[0], pair[1])
		if err == nil && len(segs) > 0 {
			// Mirror to output dir if needed
			txtOut := filepath.Join(outputDir, stem+".txt")
			srtOut := filepath.Join(outputDir, stem+".srt")
			if err := utils.EnsureDirectory(outputDir); err != nil {
				return nil, err
			}
			if pair[0] != txtOut || pair[1] != srtOut {
				_ = utils.WriteText(txtOut, utils.SegmentsToTXT(segs))
				_ = utils.WriteText(srtOut, utils.SegmentsToSRT(segs))
			}
			return &models.TranscriptArtifact{TXTPath: txtOut, SRTPath: srtOut, Segments: segs}, nil
		}
	}

	segs, err := generate(videoPath, whisperModel, language)
	if err != nil {
		return nil, err
	}
	if err := utils.EnsureDirectory(outputDir); err != nil {
		return nil, err
	}
	txtOut := filepath.Join(outputDir, stem+".txt")
	srtOut := filepath.Join(outputDir, stem+".srt")
	if err := utils.WriteText(txtOut, utils.SegmentsToTXT(segs)); err != nil {
		return nil, err
	}
	if err := utils.WriteText(srtOut, utils.SegmentsToSRT(segs)); err != nil {
		return nil, err
	}
	return &models.TranscriptArtifact{TXTPath: txtOut, SRTPath: srtOut, Segments: segs}, nil
}

func candidatePaths(videoPath, outputDir string) [][2]string {
	stem := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))
	return [][2]string{
		{
			filepath.Join(filepath.Dir(videoPath), stem+".txt"),
			filepath.Join(filepath.Dir(videoPath), stem+".srt"),
		},
		{
			filepath.Join(outputDir, stem+".txt"),
			filepath.Join(outputDir, stem+".srt"),
		},
	}
}

func loadSegments(txtPath, srtPath string) ([]models.TranscriptSegment, error) {
	if _, err := os.Stat(txtPath); err == nil {
		if segs, err := utils.ParseTranscriptTXT(txtPath); err == nil && len(segs) > 0 {
			return segs, nil
		}
	}
	if _, err := os.Stat(srtPath); err == nil {
		if segs, err := utils.ParseSRTFile(srtPath); err == nil && len(segs) > 0 {
			return segs, nil
		}
	}
	return nil, fmt.Errorf("no existing transcript found")
}

func generate(videoPath, whisperModel, language string) ([]models.TranscriptSegment, error) {
	tmpDir, err := os.MkdirTemp("", "video-shorts-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	audioPath, err := extractAudio(videoPath, tmpDir)
	if err != nil {
		return nil, err
	}

	segs, err := transcribeFasterWhisper(audioPath, whisperModel, language)
	if err == nil && len(segs) > 0 {
		return segs, nil
	}
	fmt.Printf("faster-whisper unavailable (%v), falling back to openai-whisper\n", err)

	segs, err = transcribeOpenAIWhisper(audioPath, whisperModel, language)
	if err != nil {
		return nil, err
	}
	if len(segs) == 0 {
		return nil, fmt.Errorf("transcription produced no segments")
	}
	return segs, nil
}

func extractAudio(videoPath, tmpDir string) (string, error) {
	stem := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))
	audioPath := filepath.Join(tmpDir, stem+".wav")
	out, err := exec.Command(
		"ffmpeg", "-y", "-i", videoPath,
		"-vn", "-ac", "1", "-ar", "16000", "-f", "wav", audioPath,
	).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ffmpeg audio extraction failed: %s", strings.TrimSpace(string(out)))
	}
	return audioPath, nil
}

var fasterWhisperScript = `
import json, sys
try:
    from faster_whisper import WhisperModel
    audio, model_name, lang = sys.argv[1], sys.argv[2], sys.argv[3] or None
    model = WhisperModel(model_name, device="cpu", compute_type="int8")
    segs, _ = model.transcribe(audio, language=lang, vad_filter=True, beam_size=5)
    result = [{"start": float(s.start), "end": float(s.end), "text": s.text.strip()} for s in segs if s.text.strip()]
    print(json.dumps({"segments": result}))
except Exception as e:
    import sys as _sys; print(json.dumps({"error": str(e)})); _sys.exit(1)
`

var openAIWhisperScript = `
import json, sys
try:
    import whisper
    audio, model_name, lang = sys.argv[1], sys.argv[2], sys.argv[3] or None
    model = whisper.load_model(model_name)
    result = model.transcribe(audio, language=lang)
    segs = [{"start": float(s["start"]), "end": float(s["end"]), "text": str(s["text"]).strip()}
            for s in result.get("segments", []) if str(s.get("text", "")).strip()]
    print(json.dumps({"segments": segs}))
except Exception as e:
    import sys as _sys; print(json.dumps({"error": str(e)})); _sys.exit(1)
`

func transcribeFasterWhisper(audioPath, model, language string) ([]models.TranscriptSegment, error) {
	return runWhisperScript(fasterWhisperScript, audioPath, model, language)
}

func transcribeOpenAIWhisper(audioPath, model, language string) ([]models.TranscriptSegment, error) {
	return runWhisperScript(openAIWhisperScript, audioPath, model, language)
}

func runWhisperScript(script, audioPath, model, language string) ([]models.TranscriptSegment, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("python3", "-c", script, audioPath, model, language)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("whisper script failed: %s", msg)
	}

	var payload struct {
		Segments []models.TranscriptSegment `json:"segments"`
		Error    string                     `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		return nil, fmt.Errorf("parse whisper output: %w", err)
	}
	if payload.Error != "" {
		return nil, fmt.Errorf("whisper: %s", payload.Error)
	}
	return payload.Segments, nil
}
