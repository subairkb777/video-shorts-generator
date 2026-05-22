# Video Shorts Generator

A Go-based automation tool that turns a long local video into short-form clips for YouTube Shorts, Instagram Reels, and LinkedIn.

It will:

- accept a local `.mov`, `.mp4`, `.mkv`, or `.avi` file
- extract audio locally with FFmpeg
- generate a transcript locally with `faster-whisper` first, then fall back to `openai-whisper`
- analyze transcript chunks with an LLM provider
- identify strong short clip candidates
- cut clips locally with FFmpeg
- generate a metadata `.txt` file for each clip

## Project Structure

```text
video-shorts-generator/
  README.md
  requirements.txt
  .env.example
  main.go
  transcriber.go
  llm_analyzer.go
  video_cutter.go
  utils.go
```

## macOS Installation

### 1. Install system dependencies

```bash
brew update
brew install ffmpeg go python
```

### 2. Prepare the Whisper runtime

The Go tool delegates transcription to a local Python Whisper runtime so the audio never leaves your machine.

Prefer faster-whisper:

```bash
python3 -m pip install --upgrade pip
python3 -m pip install faster-whisper
```

Optional fallback:

```bash
python3 -m pip install openai-whisper
```

### 3. Create and activate your Go workspace

```bash
cd video-shorts-generator
cp .env.example .env
```

### 4. Download Go dependencies

```bash
go mod tidy
```

## Configuration

Set the provider and model names in `.env`:

```bash
DEFAULT_LLM_PROVIDER=openai
OPENAI_API_KEY=...
OPENAI_MODEL=gpt-4o-mini
GROQ_API_KEY=...
GROQ_MODEL=llama-3.1-70b-versatile
ANTHROPIC_API_KEY=...
ANTHROPIC_MODEL=claude-3-5-sonnet-20241022
WHISPER_MODEL=small
```

Supported providers:

- OpenAI
- Groq
- Anthropic

Only transcript text is sent to the LLM. The video itself is never uploaded.

## Usage

Basic run:

```bash
go run . --input 0521.mov
```

Limit the number of clips:

```bash
go run . --input 0521.mov --max-clips 10
```

Choose Groq:

```bash
go run . --input 0521.mov --provider groq
```

Choose OpenAI:

```bash
go run . --input 0521.mov --provider openai
```

Build a binary:

```bash
go build -o video-shorts-generator
./video-shorts-generator --input 0521.mov
```

## Output

The tool creates the output folder automatically.

Example output:

```text
output/
  clip_001.mp4
  clip_001.txt
  clip_002.mp4
  clip_002.txt
  0521.txt
  0521.srt
```

Each metadata file includes:

- clip timing and transcript context
- YouTube Shorts title, description, hashtags, and thumbnail text
- Instagram Reels caption, hashtags, hook text, and on-screen title
- LinkedIn headline, caption, hashtags, and business value

## Notes

- Clips are selected to favor 30 to 90 seconds.
- Overlapping clips are filtered out.
- Timestamp validation happens before cutting.
- For long videos, the transcript is processed in chunks so the LLM prompt stays manageable.
- If the LLM returns invalid JSON, the tool retries with a JSON-only repair prompt.

## Troubleshooting

If FFmpeg is missing:

```bash
brew install ffmpeg
```

If transcription fails on a large file, try a smaller Whisper model name in `.env`:

```bash
WHISPER_MODEL=base
```

If you run into provider errors, confirm the API key and model name in `.env`.
