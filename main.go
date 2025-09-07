package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Snippet represents a found question comment and its surrounding code
type Snippet struct {
	FilePath string
	LineNum  int
	Content  []string // Lines of code around the question comment
	Comment  string   // The exact comment line
}

// Global configuration
var (
	projectRoot      string
	ignoredDirsFlag  string // Comma-separated string for command line
	targetExtsFlag   string // Comma-separated string for command line
	contextLines     int
	ignoredDirs      []string
	targetExtensions map[string]bool
)

// Regex to find '?' within single-line comments (//) or multi-line comments (/* ... */)
// This regex is a bit complex to ensure the '?' is truly *inside* a comment.
// It looks for:
// 1. '//' followed by any characters (non-greedy) then '?'
// 2. '/*' followed by any characters (non-greedy) then '?' then any characters (non-greedy) then '*/'
// Note: This won't handle comments that span multiple lines perfectly for multi-line blocks,
// but it will catch the line where the '?' appears within a multi-line comment.
var questionCommentRegex = regexp.MustCompile(`(//.*?(\?.*|$))|(/\*.*?\?.*?\*/)`)

func init() {
	flag.StringVar(&projectRoot, "root", ".", "The root directory to scan (e.g., './frontend' or '.')")
	flag.StringVar(&ignoredDirsFlag, "ignore", "node_modules,build,.git,.vscode,dist", "Comma-separated list of directories to ignore")
	flag.StringVar(&targetExtsFlag, "exts", ".js,.jsx,.ts,.tsx", "Comma-separated list of file extensions to scan (e.g., '.js,.ts')")
	flag.IntVar(&contextLines, "context", 2, "Number of lines before and after the comment to include as context")

	// After flags are parsed, populate dynamic slices/maps
	flag.Parse()

	ignoredDirs = strings.Split(ignoredDirsFlag, ",")
	targetExtensions = make(map[string]bool)
	for _, ext := range strings.Split(targetExtsFlag, ",") {
		targetExtensions[strings.TrimSpace(ext)] = true
	}
}

// isIgnored checks if a file or directory path should be skipped
func isIgnored(path string) bool {
	// Normalize path separators for consistency
	normalizedPath := filepath.ToSlash(path)

	for _, dir := range ignoredDirs {
		trimmedDir := strings.TrimSpace(dir)
		if trimmedDir == "" {
			continue
		}
		// Check if the path contains the ignored directory as a component
		// e.g., /project/node_modules/package or /project/build
		if strings.Contains(normalizedPath, "/"+trimmedDir+"/") {
			return true
		}
		// Special case for root-level ignored directories (e.g., if projectRoot is "my-app" and dir is "node_modules")
		if filepath.Base(path) == trimmedDir {
			return true
		}
	}
	return false
}

// processFile reads a file and extracts question comments
func processFile(filePath string) ([]Snippet, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file %s: %w", filePath, err)
	}
	defer file.Close()

	var snippets []Snippet
	scanner := bufio.NewScanner(file)
	lineNum := 0
	var fileLines []string // Store all lines to easily get context

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		fileLines = append(fileLines, line)

		if questionCommentRegex.MatchString(line) {
			// Extract the full comment line
			commentText := questionCommentRegex.FindString(line)

			// Determine start and end lines for context
			startIdx := max(0, lineNum-1-contextLines)
			endIdx := min(len(fileLines), lineNum-1+contextLines+1) // +1 for 0-index, +1 for slice exclusive end

			context := []string{}
			for i := startIdx; i < endIdx; i++ {
				context = append(context, fileLines[i])
			}

			snippets = append(snippets, Snippet{
				FilePath: filePath,
				LineNum:  lineNum,
				Content:  context,
				Comment:  strings.TrimSpace(commentText),
			})
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file %s: %w", filePath, err)
	}

	return snippets, nil
}

// Helper to find the maximum of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Helper to find the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	var allSnippets []Snippet

	fmt.Printf("Scanning project root: %s\n", projectRoot)
	fmt.Printf("Ignoring directories: %s\n", strings.Join(ignoredDirs, ", "))
	fmt.Printf("Scanning file extensions: %s\n", targetExtsFlag)
	fmt.Printf("Context lines: %d\n", contextLines)
	fmt.Println("--------------------------------------------------")

	err := filepath.Walk(projectRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// Print error but don't stop the walk for other files/dirs
			fmt.Fprintf(os.Stderr, "Error accessing path %q: %v\n", path, err)
			return nil
		}

		if info.IsDir() {
			if isIgnored(path) {
				fmt.Printf("SKIP Directory: %s\n", path)
				return filepath.SkipDir // Skip this directory and its contents
			}
			return nil
		}

		// Process only relevant file types
		ext := strings.ToLower(filepath.Ext(path))
		if !targetExtensions[ext] {
			return nil
		}

		// If it's a file we care about, process it
		fileSnippets, err := processFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error processing file %s: %v\n", path, err)
		}
		allSnippets = append(allSnippets, fileSnippets...)

		return nil
	})

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error walking the path %q: %v\n", projectRoot, err)
		os.Exit(1)
	}

	// Display results
	if len(allSnippets) == 0 {
		fmt.Println("\nNo question comments found. Your code is perfectly clear! (Or you need to write more questions 😉)")
		return
	}

	fmt.Println("\n--- Found Question Comments ---\n")
	for _, s := range allSnippets {
		fmt.Printf("📁 %s\n", s.FilePath)
		fmt.Printf("   Line: %d\n", s.LineNum)
		fmt.Printf("   ❓ Comment: %s\n", s.Comment)
		fmt.Println("   Code Context:")
		for i, line := range s.Content {
			// Add line numbers and highlight the exact comment line
			prefix := fmt.Sprintf("     %d | ", s.LineNum-contextLines+i)
			if s.LineNum == s.LineNum-contextLines+i { // If it's the actual comment line
				fmt.Printf("\033[1;33m%s%s\033[0m\n", prefix, line) // Yellow bold for comment line
			} else {
				fmt.Printf("   %s%s\n", prefix, line)
			}
		}
		fmt.Println("--------------------------------------------------")
	}
	fmt.Printf("\nFound %d question comments in total.\n", len(allSnippets))
}
