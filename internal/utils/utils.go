package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"video-shorts-generator/internal/models"
)

var (
	allowedVideoExtensions = map[string]struct{}{
		".mov": {},
		".mp4": {},
		".mkv": {},
		".avi": {},
	}

	timePattern = regexp.MustCompile(
		`^(?P<hours>\d{1,2}):(?P<minutes>\d{2}):(?P<seconds>\d{2})(?:[.,](?P<ms>\d{1,3}))?$`,
	)
	transcriptLinePattern = regexp.MustCompile(
		`^(?P<start>\d{2}:\d{2}:\d{2}[\.,]\d{1,3})\s*--?>\s*(?P<end>\d{2}:\d{2}:\d{2}[\.,]\d{1,3})\s*[|\-]\s*(?P<text>.+)$`,
	)
	srtTimePattern = regexp.MustCompile(
		`^(?P<start>\d{2}:\d{2}:\d{2},\d{3})\s*-->\s*(?P<end>\d{2}:\d{2}:\d{2},\d{3})$`,
	)
)

// ─── File I/O ──────────────────────────────────────────────────────────────

func EnsureDirectory(path string) error {
	return os.MkdirAll(path, 0o755)
}

func WriteText(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// ─── Timestamp helpers ─────────────────────────────────────────────────────

func FormatTimestamp(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	totalMs := int64(seconds*1000 + 0.5)
	h := totalMs / 3_600_000
	rem := totalMs % 3_600_000
	m := rem / 60_000
	rem = rem % 60_000
	s := rem / 1000
	ms := rem % 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

func FormatSRTTimestamp(seconds float64) string {
	return strings.ReplaceAll(FormatTimestamp(seconds), ".", ",")
}

func ParseTimestamp(raw string) (float64, error) {
	m := timePattern.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return 0, fmt.Errorf("invalid timestamp: %q", raw)
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	sec, _ := strconv.Atoi(m[3])
	msStr := m[4]
	if msStr == "" {
		msStr = "0"
	}
	msStr = (msStr + "000")[:3]
	ms, _ := strconv.Atoi(msStr)
	return float64(h*3600+min*60+sec) + float64(ms)/1000.0, nil
}

// ─── JSON helpers ──────────────────────────────────────────────────────────

func ExtractJSONObject(text string) string {
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	first := strings.Index(s, "{")
	last := strings.LastIndex(s, "}")
	if first == -1 || last <= first {
		return ""
	}
	return s[first : last+1]
}

func SafeParseJSON(text string) (map[string]any, error) {
	candidate := ExtractJSONObject(text)
	if candidate == "" {
		return nil, errors.New("no JSON object found in response")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(candidate), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ─── Transcript serialisation ──────────────────────────────────────────────

func ParseTranscriptTXT(path string) ([]models.TranscriptSegment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var segments []models.TranscriptSegment
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		m := transcriptLinePattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		start, err := ParseTimestamp(strings.ReplaceAll(m[1], ",", "."))
		if err != nil {
			continue
		}
		end, err := ParseTimestamp(strings.ReplaceAll(m[2], ",", "."))
		if err != nil {
			continue
		}
		if text := strings.TrimSpace(m[3]); text != "" {
			segments = append(segments, models.TranscriptSegment{Start: start, End: end, Text: text})
		}
	}
	return segments, nil
}

func ParseSRTFile(path string) ([]models.TranscriptSegment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var segments []models.TranscriptSegment
	for _, block := range strings.Split(strings.TrimSpace(string(data)), "\n\n") {
		var lines []string
		for _, l := range strings.Split(block, "\n") {
			if t := strings.TrimSpace(l); t != "" {
				lines = append(lines, t)
			}
		}
		if len(lines) < 2 {
			continue
		}
		m := srtTimePattern.FindStringSubmatch(lines[1])
		if m == nil {
			continue
		}
		start, err := ParseTimestamp(strings.ReplaceAll(m[1], ",", "."))
		if err != nil {
			continue
		}
		end, err := ParseTimestamp(strings.ReplaceAll(m[2], ",", "."))
		if err != nil {
			continue
		}
		if text := strings.TrimSpace(strings.Join(lines[2:], " ")); text != "" {
			segments = append(segments, models.TranscriptSegment{Start: start, End: end, Text: text})
		}
	}
	return segments, nil
}

func SegmentsToTXT(segs []models.TranscriptSegment) string {
	lines := make([]string, 0, len(segs))
	for _, s := range segs {
		lines = append(lines, fmt.Sprintf("%s --> %s | %s", FormatTimestamp(s.Start), FormatTimestamp(s.End), strings.TrimSpace(s.Text)))
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func SegmentsToSRT(segs []models.TranscriptSegment) string {
	blocks := make([]string, 0, len(segs))
	for i, s := range segs {
		blocks = append(blocks, strings.Join([]string{
			strconv.Itoa(i + 1),
			fmt.Sprintf("%s --> %s", FormatSRTTimestamp(s.Start), FormatSRTTimestamp(s.End)),
			strings.TrimSpace(s.Text),
		}, "\n"))
	}
	if len(blocks) == 0 {
		return ""
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// ─── Video helpers ─────────────────────────────────────────────────────────

func ValidateInputVideo(videoPath string) error {
	info, err := os.Stat(videoPath)
	if err != nil {
		return fmt.Errorf("input video not found: %s", videoPath)
	}
	if info.IsDir() {
		return fmt.Errorf("input path is a directory, not a video file: %s", videoPath)
	}
	ext := strings.ToLower(filepath.Ext(videoPath))
	if _, ok := allowedVideoExtensions[ext]; !ok {
		allowed := make([]string, 0, len(allowedVideoExtensions))
		for e := range allowedVideoExtensions {
			allowed = append(allowed, e)
		}
		sort.Strings(allowed)
		return fmt.Errorf("unsupported format %q — supported: %s", ext, strings.Join(allowed, ", "))
	}
	return nil
}

func GetVideoDuration(videoPath string) (float64, error) {
	out, err := exec.Command(
		"ffprobe", "-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoPath,
	).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("ffprobe failed: %s", strings.TrimSpace(string(out)))
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("unreadable duration from ffprobe: %q", strings.TrimSpace(string(out)))
	}
	return d, nil
}

// ─── Clip selection & validation ───────────────────────────────────────────

func ValidateClip(c models.ClipMetadata, videoDuration float64) error {
	if c.StartTime < 0 {
		return fmt.Errorf("clip %d has a negative start time", c.ClipNumber)
	}
	if c.EndTime <= c.StartTime {
		return fmt.Errorf("clip %d: end time is not after start time", c.ClipNumber)
	}
	if c.EndTime > videoDuration+0.25 {
		return fmt.Errorf("clip %d exceeds video duration", c.ClipNumber)
	}
	if c.Duration() < 20 {
		return fmt.Errorf("clip %d is too short (%.1fs)", c.ClipNumber, c.Duration())
	}
	if c.Duration() > 120 {
		return fmt.Errorf("clip %d is too long (%.1fs)", c.ClipNumber, c.Duration())
	}
	return nil
}

func overlap(a, b models.ClipMetadata) bool {
	return max(a.StartTime, b.StartTime) < min(a.EndTime, b.EndTime)
}

// SelectBestClips picks up to maxClips non-overlapping clips, prefering
// 30–90 s duration and higher confidence scores.
func SelectBestClips(clips []models.ClipMetadata, maxClips int) []models.ClipMetadata {
	sorted := make([]models.ClipMetadata, len(clips))
	copy(sorted, clips)
	sort.SliceStable(sorted, func(i, j int) bool {
		pi, pj := preferredDuration(sorted[i]), preferredDuration(sorted[j])
		if pi != pj {
			return pi < pj
		}
		if sorted[i].ConfidenceScore != sorted[j].ConfidenceScore {
			return sorted[i].ConfidenceScore > sorted[j].ConfidenceScore
		}
		return sorted[i].StartTime < sorted[j].StartTime
	})

	selected := make([]models.ClipMetadata, 0, maxClips)
	for _, c := range sorted {
		if len(selected) >= maxClips {
			break
		}
		overlaps := false
		for _, chosen := range selected {
			if overlap(c, chosen) {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		selected = append(selected, c)
	}

	sort.SliceStable(selected, func(i, j int) bool { return selected[i].StartTime < selected[j].StartTime })
	for i := range selected {
		selected[i].ClipNumber = i + 1
	}
	return selected
}

func preferredDuration(c models.ClipMetadata) int {
	if c.Duration() >= 30 && c.Duration() <= 90 {
		return 0
	}
	return 1
}

// ─── Metadata text builder ─────────────────────────────────────────────────

func BuildMetadataText(c models.ClipMetadata) string {
	norm := func(v any) string {
		switch t := v.(type) {
		case nil:
			return ""
		case string:
			return strings.TrimSpace(t)
		case []any:
			parts := make([]string, 0, len(t))
			for _, item := range t {
				if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
					parts = append(parts, s)
				}
			}
			return strings.Join(parts, ", ")
		default:
			return strings.TrimSpace(fmt.Sprint(t))
		}
	}

	yt := maps(c.YouTubeShorts)
	ig := maps(c.InstagramReels)
	li := maps(c.LinkedIn)

	return strings.Join([]string{
		fmt.Sprintf("Clip Name: clip_%03d", c.ClipNumber),
		fmt.Sprintf("Start Time: %s", FormatTimestamp(c.StartTime)),
		fmt.Sprintf("End Time: %s", FormatTimestamp(c.EndTime)),
		fmt.Sprintf("Start Sentence: %s", c.StartSentence),
		fmt.Sprintf("End Sentence: %s", c.EndSentence),
		fmt.Sprintf("Why This Clip Is Valuable: %s", c.WhyThisClipIsValuable),
		fmt.Sprintf("Confidence Score: %.2f", c.ConfidenceScore),
		"",
		"YouTube Shorts:",
		fmt.Sprintf("Title: %s", norm(yt["title"])),
		fmt.Sprintf("Description: %s", norm(yt["description"])),
		fmt.Sprintf("Hashtags: %s", norm(yt["hashtags"])),
		fmt.Sprintf("Suggested Thumbnail Text: %s", norm(yt["suggested_thumbnail_text"])),
		"",
		"Instagram Reels:",
		fmt.Sprintf("Caption: %s", norm(ig["caption"])),
		fmt.Sprintf("Hashtags: %s", norm(ig["hashtags"])),
		fmt.Sprintf("Hook Text: %s", norm(ig["hook_text"])),
		fmt.Sprintf("Suggested On-Screen Title: %s", norm(ig["suggested_on_screen_title"])),
		"",
		"LinkedIn:",
		fmt.Sprintf("Professional Headline: %s", norm(li["professional_headline"])),
		fmt.Sprintf("Caption: %s", norm(li["caption"])),
		fmt.Sprintf("Hashtags: %s", norm(li["hashtags"])),
		fmt.Sprintf("Business / Technical Value: %s", norm(li["business_technical_value"])),
		"",
	}, "\n")
}

func maps(m models.PlatformMeta) map[string]any {
	if m != nil {
		return m
	}
	return map[string]any{}
}

// ─── Chunk helper ──────────────────────────────────────────────────────────

func ChunkSegments(segs []models.TranscriptSegment, maxChars, overlapSegs int) []models.Chunk {
	var chunks []models.Chunk
	idx := 0
	for idx < len(segs) {
		var cur []models.TranscriptSegment
		chars := 0
		startTime := segs[idx].Start
		endTime := segs[idx].End
		cursor := idx
		for cursor < len(segs) {
			line := fmt.Sprintf("%s --> %s | %s",
				FormatTimestamp(segs[cursor].Start),
				FormatTimestamp(segs[cursor].End),
				strings.TrimSpace(segs[cursor].Text),
			)
			if len(cur) > 0 && chars+len(line) > maxChars {
				break
			}
			cur = append(cur, segs[cursor])
			chars += len(line)
			endTime = segs[cursor].End
			cursor++
		}
		if len(cur) == 0 {
			cur = segs[idx : idx+1]
			startTime = segs[idx].Start
			endTime = segs[idx].End
			cursor = idx + 1
		}
		buf := make([]string, 0, len(cur))
		for _, s := range cur {
			buf = append(buf, fmt.Sprintf("%s --> %s | %s",
				FormatTimestamp(s.Start), FormatTimestamp(s.End), strings.TrimSpace(s.Text)))
		}
		chunks = append(chunks, models.Chunk{
			Index:     len(chunks) + 1,
			Text:      strings.Join(buf, "\n"),
			StartTime: startTime,
			EndTime:   endTime,
		})
		if cursor >= len(segs) {
			break
		}
		next := cursor - overlapSegs
		if next <= idx {
			next = idx + 1
		}
		idx = next
	}
	return chunks
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
