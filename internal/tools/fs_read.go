package tools

import (
	"ard/internal/agent"
	"ard/internal/files"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	DirectoryReadDepthLimit = 2
	bytesPerKilobyte        = 1024
	bytesPerMegabyte        = bytesPerKilobyte * 1024
)

var _ rawTool[ReadToolArgs] = (*ReadTool)(nil)

type ReadTool struct {
	storage *files.Storage
}

func NewReadTool(storage *files.Storage, logger *slog.Logger) *typedTool[ReadToolArgs] {
	return NewTypedTool(&ReadTool{storage: storage}, logger)
}

func (t *ReadTool) Name() agent.ToolName { return "read" }

func (t *ReadTool) Description() string {
	return `Read text files, image files and directories, text files optionally
limited to a line range, reads dir structure in 2 levels depth`
}

type ReadToolArgs struct {
	Path      string `json:"path"                 jsonschema:"Path to file or directory, e.g. 'shared' 'shared/project-x/README.md', 'shared/img.png'"`
	StartLine *int   `json:"start_line,omitempty" jsonschema:"First line of text file to read (default: 1)"`
	EndLine   *int   `json:"end_line,omitempty"   jsonschema:"Last line of text file to read (default: end of file)"`
}

func (t *ReadTool) CallWith(_ context.Context, args ReadToolArgs) ([]agent.ContentPart, error) {
	// read directory
	info, err := t.storage.Root().Stat(args.Path)
	if err != nil {
		return nil, mapFSErrs(err)
	}
	if info.IsDir() {
		repr, err := t.ReadDir(args.Path)
		if err != nil {
			return nil, mapFSErrs(err)
		}
		return Result(repr), nil
	}

	// if is image
	if imageType := detectImageType(args.Path); imageType != "" {
		data, err := t.storage.Root().ReadFile(args.Path)
		if err != nil {
			return nil, err
		}

		content, err := agent.NewImageContent(imageType, data)
		if err != nil {
			return nil, agent.NewAgentMistakeError(err.Error())
		}

		return []agent.ContentPart{content}, nil
	}

	text, err := t.ReadTextFile(args.Path, args.StartLine, args.EndLine)
	if err != nil {
		return nil, mapFSErrs(err)
	}
	return Result(text), nil
}

func (t *ReadTool) ReadTextFile(p string, start, end *int) (string, error) {
	data, err := t.storage.Root().ReadFile(p)
	if err != nil {
		return "", mapFSErrs(err)
	}

	if isBinary(data) {
		return "", agent.NewAgentMistakeError("you can't read binary file")
	}

	if start != nil || end != nil {
		lines := extractLines(data, start, end)
		return lines, nil
	}

	return string(data), nil
}

func (t *ReadTool) ReadDir(p string) (string, error) {
	var sb strings.Builder
	rootParts := strings.Split(p, string(os.PathSeparator))
	err := fs.WalkDir(t.storage.Root().FS(), filepath.ToSlash(p), func(path string, d fs.DirEntry, err error) error {
		// Represent path
		labels := t.defineLabels(path, d, err)
		fmt.Fprintf(&sb, "%s %s\n", path, strings.Join(labels, " "))

		if err != nil {
			return fs.SkipDir
		}

		// Skip if depth limit reached
		if d.IsDir() && isDepthLevelLimit(rootParts, filepath.Clean(path), DirectoryReadDepthLimit) {
			return fs.SkipDir
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	return sb.String(), nil
}

func isDepthLevelLimit(rootPathParts []string, currentPath string, depthLimit int) bool {
	parts := strings.Split(currentPath, string(os.PathSeparator))
	return len(parts) > len(rootPathParts)+depthLimit
}

func (t *ReadTool) defineLabels(path string, d fs.DirEntry, err error) []string {
	labels := []string{}

	// error label
	if err != nil {
		errLabel := fmt.Sprintf("%s [err: %v]\n", path, err)
		labels = append(labels, errLabel)
		return labels
	}

	// directory label
	if d.IsDir() {
		labels = append(labels, "[dir]")
	}

	// size label
	info, err := d.Info()
	if err == nil {
		size := int(info.Size())
		labels = append(labels, formatSize(size))
	}

	data, err := t.storage.Root().ReadFile(path)
	if err == nil {
		if isBinary(data) {
			// Binary file add binary label
			labels = append(labels, "[bin]")
		} else {
			// Text file add a lines label
			lineCount := bytes.Count(data, []byte("\n"))
			if len(data) > 0 && data[len(data)-1] != '\n' {
				lineCount++
			}
			labels = append(labels, fmt.Sprintf("[%d lines]", lineCount))
		}
	}

	return labels
}

func detectImageType(p string) agent.AllowedMIME {
	switch strings.TrimPrefix(path.Ext(p), ".") {
	case "png":
		return agent.Png
	case "bmp":
		return agent.Bmp
	case "jpeg", "jpg":
		return agent.Jpeg
	case "webp":
		return agent.Webp
	default:
		return ""
	}
}

func extractLines(data []byte, from, to *int) string {
	lines := strings.Split(string(data), "\n")
	total := len(lines)

	startLine := 1
	endLine := total

	if from != nil {
		startLine = *from
	}
	if to != nil {
		endLine = *to
	}

	startLine = max(1, min(startLine, total))
	endLine = max(startLine, min(endLine, total))

	return strings.Join(lines[startLine-1:endLine], "\n")
}

func formatSize(n int) string {
	switch {
	case n >= bytesPerMegabyte:
		return fmt.Sprintf("%.1fmb", float64(n)/bytesPerMegabyte)
	case n >= bytesPerKilobyte:
		return fmt.Sprintf("%.1fkb", float64(n)/bytesPerKilobyte)
	default:
		return fmt.Sprintf("%db", n)
	}
}
