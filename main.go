package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const defaultOutputFile = "summary.txt"

type config struct {
	dir        string
	extensions []string
	outFile    string
	appendMode bool
	showHelp   bool
}

func main() {
	cfg, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Println("Error:", err)
		printUsage()
		os.Exit(1)
	}
	if cfg.showHelp {
		printUsage()
		return
	}

	totalWritten, err := run(cfg)
	checkError(err)

	switch totalWritten {
	case 0:
		fmt.Println("No matching files found.")
	case 1:
		fmt.Printf("File written to '%s'!\n", cfg.outFile)
	default:
		fmt.Printf("Files written to '%s'!\n", cfg.outFile)
	}
}

func printUsage() {
	fmt.Println("Usage: docsum [flags] <dir path> <file ext>")
	fmt.Println("\nFlags:")
	fmt.Println("  -o, --out <file>   Output file path (default 'summary.txt')")
	fmt.Println("  -a, --append       Append output to existing output file")
	fmt.Println("      --then <ext>   Run again for an additional file extension (repeatable)")
	fmt.Println("  -h, --help         Show this help message")
}

func normalizeExt(ext string) (string, error) {
	cleaned := strings.TrimPrefix(strings.TrimSpace(ext), ".")
	if cleaned == "" {
		return "", fmt.Errorf("invalid file extension %q", ext)
	}
	return cleaned, nil
}

func parseArgs(args []string) (config, error) {
	cfg := config{
		outFile: defaultOutputFile,
	}
	if len(args) == 0 {
		cfg.showHelp = true
		return cfg, nil
	}

	var positionals []string
	var thenExts []string
	flagsDone := false

	for i := 0; i < len(args); i++ {
		arg := args[i]

		if !flagsDone {
			switch {
			case arg == "--":
				flagsDone = true
				continue
			case arg == "-h" || arg == "--help":
				cfg.showHelp = true
				return cfg, nil
			case arg == "-a" || arg == "--append":
				cfg.appendMode = true
				continue
			case arg == "-o" || arg == "--out":
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
					return cfg, fmt.Errorf("flag %s requires a file path argument", arg)
				}
				i++
				out := strings.TrimSpace(args[i])
				if out == "" {
					return cfg, fmt.Errorf("flag %s requires a valid file path argument", arg)
				}
				cfg.outFile = out
				continue
			case strings.HasPrefix(arg, "-o=") || strings.HasPrefix(arg, "--out="):
				flagName := "-o"
				val := strings.TrimPrefix(arg, "-o=")
				if strings.HasPrefix(arg, "--out=") {
					flagName = "--out"
					val = strings.TrimPrefix(arg, "--out=")
				}
				val = strings.TrimSpace(val)
				if val == "" {
					return cfg, fmt.Errorf("flag %s requires a valid file path argument", flagName)
				}
				cfg.outFile = val
				continue
			case arg == "--then":
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
					return cfg, fmt.Errorf("flag --then requires a file extension argument")
				}
				i++
				ext, err := normalizeExt(args[i])
				if err != nil {
					return cfg, err
				}
				thenExts = append(thenExts, ext)
				continue
			case strings.HasPrefix(arg, "--then="):
				val := strings.TrimPrefix(arg, "--then=")
				ext, err := normalizeExt(val)
				if err != nil {
					return cfg, fmt.Errorf("flag --then requires a valid file extension argument")
				}
				thenExts = append(thenExts, ext)
				continue
			case strings.HasPrefix(arg, "-") && arg != "-":
				return cfg, fmt.Errorf("unknown flag: %s", arg)
			}
		}

		positionals = append(positionals, arg)
	}

	if len(positionals) < 2 {
		return cfg, fmt.Errorf("expected <dir path> and <file ext>, got %d positional argument(s)", len(positionals))
	}
	if len(positionals) > 2 {
		return cfg, fmt.Errorf("unexpected extra argument %q (use --then <ext> for additional extensions)", positionals[2])
	}

	primaryExt, err := normalizeExt(positionals[1])
	if err != nil {
		return cfg, err
	}

	cfg.dir = positionals[0]
	cfg.extensions = append([]string{primaryExt}, thenExts...)
	return cfg, nil
}

func run(cfg config) (int, error) {
	outputPath := cfg.outFile
	if outputPath == "" {
		outputPath = defaultOutputFile
	}

	allEntries, err := getDirContents(cfg.dir)
	if err != nil {
		return 0, err
	}

	shouldAppend := cfg.appendMode
	totalFiles := 0

	for _, ext := range cfg.extensions {
		paths := filterDirContents(ext, allEntries)
		if len(paths) == 0 {
			continue
		}

		validPaths, contents, err := getContentsFromFiles(paths, cfg.dir)
		if err != nil {
			return totalFiles, err
		}
		if len(validPaths) == 0 {
			continue
		}

		names := isolateFileNames(validPaths)
		commentToken := getCommentToken(ext)
		resultStr := createResultString(names, contents, commentToken)

		if shouldAppend {
			if err := appendToFile(outputPath, resultStr); err != nil {
				return totalFiles, err
			}
		} else {
			if err := os.WriteFile(outputPath, []byte(resultStr), 0644); err != nil {
				return totalFiles, err
			}
			shouldAppend = true
		}

		totalFiles += len(validPaths)
	}

	return totalFiles, nil
}

func getDirContents(root string) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", root)
	}

	files := make([]string, 0)
	fileSystem := os.DirFS(root)
	err = fs.WalkDir(fileSystem, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func filterDirContents(ext string, contents []string) []string {
	result := make([]string, 0)
	suffix := fmt.Sprintf(".%s", ext)
	for _, entry := range contents {
		if strings.HasSuffix(entry, suffix) {
			result = append(result, entry)
		}
	}
	return result
}

func checkError(err error) {
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
}

func getContentsFromFiles(filepaths []string, root string) ([]string, []string, error) {
	validPaths := make([]string, 0, len(filepaths))
	result := make([]string, 0, len(filepaths))
	dirFS := os.DirFS(root)

	for _, path := range filepaths {
		contents, err := fs.ReadFile(dirFS, path)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Warning:", err)
			continue
		}
		validPaths = append(validPaths, path)
		result = append(result, string(contents))
	}
	return validPaths, result, nil
}

func isolateFileNames(filepaths []string) []string {
	result := make([]string, len(filepaths))
	for i, path := range filepaths {
		result[i] = filepath.Base(path)
	}
	return result
}

func getCommentToken(ext string) string {
	doubleSlashLangs := []string{"c", "h", "hpp", "cpp", "cc", "java", "js", "ts", "go", "odin", "rs", "zig"}
	hashLangs := []string{"py", "rb"}
	var result string
	switch {
	case slices.Contains(doubleSlashLangs, ext):
		result = "//"
	case slices.Contains(hashLangs, ext):
		result = "#"
	default:
		result = "-"
	}
	return result
}

func createResultString(paths []string, contents []string, commentToken string) string {
	result := ""
	for i := range len(paths) {
		temp := fmt.Sprintf("%s %s\n", commentToken, paths[i])
		result += temp
		result += strings.Trim(contents[i], " \n")
		result += "\n\n"
	}
	result = strings.Trim(result, " \n")
	result += "\n"
	return result
}

func appendToFile(path string, text string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("unable to open %q: %w", path, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("unable to stat %q: %w", path, err)
	}
	if info.Size() > 0 {
		text = fmt.Sprintf("\n%s", text)
	}
	if _, err := file.WriteString(text); err != nil {
		return fmt.Errorf("unable to append to %q: %w", path, err)
	}
	return nil
}
