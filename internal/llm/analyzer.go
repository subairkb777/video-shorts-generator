package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"video-shorts-generator/internal/models"
	"video-shorts-generator/internal/utils"
)

// NewClient is the factory that returns the correct Client for the given provider name.
func NewClient(provider, model string) (Client, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "openai":
		return NewOpenAIClient(model, "")
	case "groq":
		return NewGroqClient(model, "")
	case "anthropic":
		return NewAnthropicClient(model, "")
	default:
		return nil, fmt.Errorf("unsupported LLM provider: %s (supported: openai, groq, anthropic)", provider)
	}
}

// Analyzer orchestrates transcript chunking and per-chunk LLM calls.
type Analyzer struct {
	client    Client
	chunkSize int
}

// NewAnalyzer wires together a provider client and the chunking configuration.
func NewAnalyzer(client Client, chunkSize int) *Analyzer {
	return &Analyzer{client: client, chunkSize: chunkSize}
}

// AnalyzeTranscript splits segments into chunks, calls the LLM for each, and returns
// all raw candidates (sorted by confidence, validated and de-duplicated by the caller).
func (a *Analyzer) AnalyzeTranscript(
	ctx context.Context,
	segments []models.TranscriptSegment,
	videoName string,
	maxClips int,
	videoDuration float64,
) ([]models.ClipMetadata, error) {
	chunks := utils.ChunkSegments(segments, a.chunkSize, 3)
	if len(chunks) == 0 {
		return nil, nil
	}
	budget := max(2, (maxClips/len(chunks))+1)
	var candidates []models.ClipMetadata
	for _, chunk := range chunks {
		clipsFromChunk, err := a.analyzeChunk(ctx, chunk, videoName, budget)
		if err != nil {
			return nil, err
		}
		for _, clip := range clipsFromChunk {
			if clip.EndTime <= clip.StartTime || clip.EndTime > videoDuration+0.25 {
				continue
			}
			candidates = append(candidates, clip)
		}
	}
	sortByConfidence(candidates)
	return candidates, nil
}

// ─── Internal ────────────────────────────────────────────────────────────────

const systemPrompt = "You are an expert video editor and short-form content strategist. " +
	"You must return only valid JSON with no markdown, no code fences, and no commentary."

func (a *Analyzer) analyzeChunk(ctx context.Context, chunk models.Chunk, videoName string, maxClips int) ([]models.ClipMetadata, error) {
	userPrompt := buildUserPrompt(chunk, videoName, maxClips)

	raw, err := a.client.Complete(ctx, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}

	parsed, parseErr := utils.SafeParseJSON(raw)
	if parseErr != nil {
		raw, err = a.client.Complete(ctx, systemPrompt, buildRepairPrompt(raw))
		if err != nil {
			return nil, err
		}
		parsed, parseErr = utils.SafeParseJSON(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("LLM did not return valid JSON after retry: %w", parseErr)
		}
	}

	rawClips, _ := parsed["clips"].([]any)
	clips := make([]models.ClipMetadata, 0, len(rawClips))
	for _, item := range rawClips {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		clip, err := clipFromMap(m)
		if err != nil {
			continue
		}
		clips = append(clips, clip)
	}
	return clips, nil
}

func buildUserPrompt(chunk models.Chunk, videoName string, maxClips int) string {
	return fmt.Sprintf(`Analyze the transcript chunk from a long video called %s.

Goals:
- Find the best short-form clip candidates for YouTube Shorts, Instagram Reels, and LinkedIn.
- Prefer clips that are 30 to 90 seconds long.
- Strongly prefer a compelling hook in the first 3 seconds.
- Prefer educational, practical, insightful, surprising, or useful professional content.
- Avoid duplicate, overlapping, or near-duplicate clips.
- Use the exact timestamps from the transcript lines below.
- If there are no good clips, return an empty array.

Return JSON in this exact shape:
{
  "clips": [
    {
      "clip_number": 1,
      "start_time": "HH:MM:SS.mmm",
      "end_time": "HH:MM:SS.mmm",
      "start_sentence": "string",
      "end_sentence": "string",
      "why_this_clip_is_valuable": "string",
      "confidence_score": 0.0,
      "youtube_shorts": {
        "title": "string",
        "description": "string",
        "hashtags": ["#tag1"],
        "suggested_thumbnail_text": "string"
      },
      "instagram_reels": {
        "caption": "string",
        "hashtags": ["#tag1"],
        "hook_text": "string",
        "suggested_on_screen_title": "string"
      },
      "linkedin": {
        "professional_headline": "string",
        "caption": "string",
        "hashtags": ["#tag1"],
        "business_technical_value": "string"
      }
    }
  ]
}

Rules:
- confidence_score must be a number 0–1.
- Professional, engaging captions only. No clickbait.
- Hashtags must be relevant to business, technology, education, webinars, or product demos.
- Timestamps must stay within the chunk window below.
- Return at most %d clips.

Chunk window:
- Start: %s
- End:   %s

Transcript:
%s`,
		videoName, maxClips,
		utils.FormatTimestamp(chunk.StartTime),
		utils.FormatTimestamp(chunk.EndTime),
		chunk.Text,
	)
}

func buildRepairPrompt(invalid string) string {
	return fmt.Sprintf(
		"The previous response was not valid JSON. Return only valid JSON matching the requested schema. "+
			"No markdown, no explanations.\n\nInvalid response:\n%s", invalid,
	)
}

func clipFromMap(data map[string]any) (models.ClipMetadata, error) {
	start, err := parseAnyTime(data["start_time"])
	if err != nil {
		return models.ClipMetadata{}, fmt.Errorf("start_time: %w", err)
	}
	end, err := parseAnyTime(data["end_time"])
	if err != nil {
		return models.ClipMetadata{}, fmt.Errorf("end_time: %w", err)
	}
	confidence := math.Min(1, math.Max(0, anyFloat(data["confidence_score"])))

	getMap := func(key string) map[string]any {
		m, _ := data[key].(map[string]any)
		if m == nil {
			return map[string]any{}
		}
		return m
	}

	return models.ClipMetadata{
		ClipNumber:            int(anyFloat(data["clip_number"])),
		StartTime:             start,
		EndTime:               end,
		StartSentence:         strings.TrimSpace(fmt.Sprint(data["start_sentence"])),
		EndSentence:           strings.TrimSpace(fmt.Sprint(data["end_sentence"])),
		WhyThisClipIsValuable: strings.TrimSpace(fmt.Sprint(data["why_this_clip_is_valuable"])),
		ConfidenceScore:       confidence,
		YouTubeShorts:         getMap("youtube_shorts"),
		InstagramReels:        getMap("instagram_reels"),
		LinkedIn:              getMap("linkedin"),
	}, nil
}

func parseAnyTime(v any) (float64, error) {
	switch t := v.(type) {
	case float64:
		return t, nil
	case json.Number:
		return t.Float64()
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return 0, fmt.Errorf("empty time string")
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f, nil
		}
		return utils.ParseTimestamp(s)
	default:
		return 0, fmt.Errorf("unsupported time type %T", v)
	}
}

func anyFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	default:
		return 0
	}
}

func sortByConfidence(clips []models.ClipMetadata) {
	// stdlib sort is available in the parent package; import is inline to keep this file lean
	n := len(clips)
	for i := 1; i < n; i++ {
		for j := i; j > 0; j-- {
			a, b := clips[j-1], clips[j]
			swap := a.ConfidenceScore < b.ConfidenceScore ||
				(a.ConfidenceScore == b.ConfidenceScore && a.StartTime > b.StartTime)
			if !swap {
				break
			}
			clips[j-1], clips[j] = clips[j], clips[j-1]
		}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
