// Package indexer builds a hierarchical tree index from parsed document sections.
//
// The indexer takes flat sections from the parser and:
// 1. Organizes them into a tree based on heading levels
// 2. Uses LLM to generate summaries for each node
// 3. Optionally merges small sections and splits large ones
package indexer

import (
	"fmt"
	"strings"

	"github.com/seastarbot/treeindex-go/internal/llm"
	"github.com/seastarbot/treeindex-go/internal/parser"
	"github.com/seastarbot/treeindex-go/internal/tree"
)

// Indexer builds a tree index from document sections.
type Indexer struct {
	llm       llm.Provider
	summarize bool // Whether to generate LLM summaries
}

// New creates a new Indexer with the given LLM provider.
// If summarize is true, the indexer will use LLM to generate summaries for each node.
func New(provider llm.Provider, summarize bool) *Indexer {
	return &Indexer{
		llm:       provider,
		summarize: summarize,
	}
}

// IndexFile parses a file and builds a tree index.
func (idx *Indexer) IndexFile(path string) (*tree.Tree, error) {
	sections, err := parser.ParseFile(path)
	if err != nil {
		return nil, fmt.Errorf("parse file: %w", err)
	}
	return idx.IndexSections(path, sections)
}

// IndexSections builds a tree index from parsed sections.
func (idx *Indexer) IndexSections(name string, sections []parser.Section) (*tree.Tree, error) {
	t := tree.NewTree(name)

	// Build tree structure from heading levels
	stack := []*tree.Node{t.Root}

	for i, section := range sections {
		node := &tree.Node{
			ID:      fmt.Sprintf("n%d", i+1),
			Title:   section.Title,
			Content: section.Content,
		}

		// Find appropriate parent based on heading level
		for len(stack) > 1 && stack[len(stack)-1].Level >= section.Level {
			stack = stack[:len(stack)-1]
		}

		parentID := stack[len(stack)-1].ID
		if err := t.AddNode(parentID, node); err != nil {
			return nil, fmt.Errorf("add node: %w", err)
		}

		stack = append(stack, node)
	}

	// Generate summaries if LLM is available
	if idx.summarize && idx.llm != nil {
		if err := idx.summarizeTree(t); err != nil {
			// Non-fatal: log but continue without summaries
			fmt.Printf("Warning: summarization failed: %v\n", err)
		}
	}

	return t, nil
}

// summarizeTree generates LLM summaries for all nodes in the tree.
func (idx *Indexer) summarizeTree(t *tree.Tree) error {
	nodes := t.BreadthFirst()
	for _, node := range nodes {
		if node.ID == "root" {
			continue
		}
		summary, err := idx.summarizeNode(node)
		if err != nil {
			return fmt.Errorf("summarize node %s: %w", node.ID, err)
		}
		node.Summary = summary
	}
	return nil
}

// summarizeNode generates a summary for a single node.
func (idx *Indexer) summarizeNode(node *tree.Node) (string, error) {
	content := node.Content
	if content == "" {
		// For parent nodes, summarize children
		var childTexts []string
		for _, child := range node.Children {
			if child.Summary != "" {
				childTexts = append(childTexts, fmt.Sprintf("[%s] %s: %s", child.ID, child.Title, child.Summary))
			} else {
				childTexts = append(childTexts, fmt.Sprintf("[%s] %s: %s", child.ID, child.Title, truncateText(child.Content, 200)))
			}
		}
		content = strings.Join(childTexts, "\n")
	}

	if content == "" {
		return "", nil
	}

	systemPrompt := `You are a document summarizer. Generate a concise summary (1-2 sentences) of the given text section. 
Focus on the key points and main ideas. Do not add information not present in the text.
Respond with ONLY the summary text, no formatting or labels.`

	userPrompt := fmt.Sprintf("Summarize this section titled \"%s\":\n\n%s", node.Title, truncateText(content, 3000))

	summary, err := idx.llm.Chat("", systemPrompt, userPrompt)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(summary), nil
}

// MergeSmallNodes merges nodes with very little content into their parent.
func MergeSmallNodes(t *tree.Tree, minContentLen int) {
	mergeRecursive(t.Root, minContentLen)
}

func mergeRecursive(node *tree.Node, minLen int) {
	// Process children first (depth-first)
	var kept []*tree.Node
	for _, child := range node.Children {
		mergeRecursive(child, minLen)
		// Keep child if it has substantial content or has its own children
		if len(child.Content) >= minLen || len(child.Children) > 0 {
			kept = append(kept, child)
		} else {
			// Merge into parent
			if node.Content != "" {
				node.Content += "\n\n"
			}
			node.Content += child.Title + ": " + child.Content
		}
	}
	node.Children = kept
}

func truncateText(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
