package ffmpeg

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
)

type Executor interface {
	Run(ctx context.Context, name string, args ...string) error
}

type CommandExecutor struct{}

type Runner struct {
	Executor Executor
}

func BuildHLSArgs(inputPath string, outputDir string) []string {
	segmentPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "segment_%03d.ts"))
	playlistPattern := filepath.ToSlash(filepath.Join(outputDir, "%v", "index.m3u8"))

	return []string{
		"-y",
		"-i", inputPath,
		"-filter_complex", "[0:v]split=2[v360src][v720src];[v360src]scale=-2:360[v360];[v720src]scale=-2:720[v720]",
		"-map", "[v360]",
		"-map", "0:a:0",
		"-c:v:0", "libx264",
		"-b:v:0", "800k",
		"-maxrate:v:0", "856k",
		"-bufsize:v:0", "1200k",
		"-c:a:0", "aac",
		"-b:a:0", "96k",
		"-map", "[v720]",
		"-map", "0:a:0",
		"-c:v:1", "libx264",
		"-b:v:1", "2800k",
		"-maxrate:v:1", "2996k",
		"-bufsize:v:1", "4200k",
		"-c:a:1", "aac",
		"-b:a:1", "128k",
		"-f", "hls",
		"-hls_time", "10",
		"-hls_playlist_type", "vod",
		"-hls_segment_filename", segmentPattern,
		"-master_pl_name", "master.m3u8",
		"-var_stream_map", "v:0,a:0,name:360p v:1,a:1,name:720p",
		playlistPattern,
	}
}

func (r Runner) RunHLS(ctx context.Context, inputPath string, outputDir string) error {
	executor := r.Executor
	if executor == nil {
		executor = CommandExecutor{}
	}
	if err := executor.Run(ctx, "ffmpeg", BuildHLSArgs(inputPath, outputDir)...); err != nil {
		return fmt.Errorf("%s", truncate(err.Error()))
	}
	return nil
}

func (CommandExecutor) Run(ctx context.Context, name string, args ...string) error {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %v: %s", err, string(output))
	}
	return nil
}

func truncate(message string) string {
	if len(message) <= 500 {
		return message
	}
	return message[:500]
}
