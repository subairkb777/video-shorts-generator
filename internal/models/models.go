package models

// TranscriptSegment is a single timed unit of speech from Whisper.
type TranscriptSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Chunk is a window of transcript text sent to the LLM in a single call.
type Chunk struct {
	Index     int
	Text      string
	StartTime float64
	EndTime   float64
}

// PlatformMeta holds the platform-specific social media copy for one clip.
type PlatformMeta map[string]any

// ClipMetadata is the fully-decoded result for one clip returned by the LLM.
type ClipMetadata struct {
	ClipNumber            int          `json:"clip_number"`
	StartTime             float64      `json:"start_time"`
	EndTime               float64      `json:"end_time"`
	StartSentence         string       `json:"start_sentence"`
	EndSentence           string       `json:"end_sentence"`
	WhyThisClipIsValuable string       `json:"why_this_clip_is_valuable"`
	ConfidenceScore       float64      `json:"confidence_score"`
	YouTubeShorts         PlatformMeta `json:"youtube_shorts"`
	InstagramReels        PlatformMeta `json:"instagram_reels"`
	LinkedIn              PlatformMeta `json:"linkedin"`
}

// Duration returns the clip length in seconds.
func (c ClipMetadata) Duration() float64 {
	if c.EndTime <= c.StartTime {
		return 0
	}
	return c.EndTime - c.StartTime
}

// CutClipResult is the file path + metadata produced after cutting a clip.
type CutClipResult struct {
	ClipNumber int
	OutputPath string
	Metadata   ClipMetadata
}

// TranscriptArtifact is the on-disk representation of a completed transcript.
type TranscriptArtifact struct {
	TXTPath  string
	SRTPath  string
	Segments []TranscriptSegment
}
