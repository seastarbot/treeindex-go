// Package retriever implements reasoning-based document retrieval.
//
// Instead of vector similarity search, the retriever uses LLM reasoning
// to navigate the document tree and find relevant sections. The approach:
// 1. Present the LLM with a compact tree outline
// 2. Ask the LLM which nodes are relevant to the query
// 3. Extract and present the relevant content
package retriever

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/seastarbot/treeindex-go/internal/llm"
	"github.com/seastarbot/treeindex-go/internal/tree"
)

// Retriever finds relevant content using LLM reasoning.
type Retriever struct {
	llm llm.Provider
}

// New creates a new Retriever with the given LLM provider.
func New(provider llm.Provider) *Retriever {
	return &Retriever{llm: provider}
}

// Result represents a retrieval result.
type Result struct {
	NodeID   string  `json:"node_id"`
	Title    string  `json:"title"`
	Path     string  `json:"path"`
	Content  string  `json:"content"`
	Score    float64 `json:"score"` // LLM-assigned relevance score (0-1)
	Reason   string  `json:"reason"`
}

// Retrieve finds relevant nodes for the given query.
// It uses multi-step reasoning: first identify relevant branches,
// then drill down to specific nodes.
func (r *Retriever) Retrieve(t *tree.Tree, query string, topK int) ([]Result, error) {
	if topK <= 0 {
		topK = 5
	}

	// Step 1: Get compact tree outline
	treeOutline := t.RenderCompact()

	// Step 2: Ask LLM to identify relevant nodes
	relevantIDs, err := r.identifyRelevantNodes(treeOutline, query, topK*2)
	if err != nil {
		return nil, fmt.Errorf("identify nodes: %w", err)
	}

	// Step 3: Retrieve content for identified nodes
	var results []Result
	for _, id := range relevantIDs {
		node := t.FindNode(id)
		if node == nil {
			continue
		}

		// Get full path context
		path := strings.Join(t.Path(id), " > ")
		content := node.Content
		if content == "" && len(node.Children) > 0 {
			// For parent nodes, include child summaries
			var childInfo []string
			for _, child := range node.Children {
				if child.Summary != "" {
					childInfo = append(childInfo, fmt.Sprintf("- %s: %s", child.Title, child.Summary))
				}
			}
			content = strings.Join(childInfo, "\n")
		}

		results = append(results, Result{
			NodeID:  id,
			Title:   node.Title,
			Path:    path,
			Content: content,
			Score:   0.5, // Will be re-scored
		})
	}

	// Step 4: Re-rank with LLM if we have results
	if len(results) > 0 {
		reranked, err := r.rerankResults(results, query)
		if err == nil {
			results = reranked
		}
	}

	// Trim to topK
	if len(results) > topK {
		results = results[:topK]
	}

	return results, nil
}

// identifyRelevantNodes asks the LLM which tree nodes are relevant to the query.
func (r *Retriever) identifyRelevantNodes(treeOutline, query string, maxNodes int) ([]string, error) {
	systemPrompt := `You are a document retrieval system. Given a document tree outline and a user query,
identify which nodes are most relevant to answering the query.

Rules:
- Return node IDs (like "n1", "n2") that are relevant
- Consider parent nodes if their children might be relevant
- Be specific but don't miss important context
- Return a JSON array of node IDs, ordered by relevance`

	userPrompt := fmt.Sprintf(`Document tree:
%s

Query: %s

Return a JSON array of relevant node IDs (e.g., ["n1", "n3", "n5"])`, treeOutline, query)

	response, err := r.llm.Chat("", systemPrompt, userPrompt)
	if err != nil {
		return nil, fmt.Errorf("LLM query failed: %w", err)
	}

	// Parse JSON array from response
	var ids []string
	// Try to extract JSON array from response
	response = strings.TrimSpace(response)
	// Find the JSON array in the response
	start := strings.Index(response, "[")
	end := strings.LastIndex(response, "]")
	if start >= 0 && end > start {
		jsonStr := response[start : end+1]
		if err := json.Unmarshal([]byte(jsonStr), &ids); err != nil {
			return nil, fmt.Errorf("parse node IDs: %w (response: %s)", err, response)
		}
	}

	if len(ids) > maxNodes {
		ids = ids[:maxNodes]
	}

	return ids, nil
}

// rerankResults uses LLM to re-rank and score results.
func (r *Retriever) rerankResults(results []Result, query string) ([]Result, error) {
	// Build context of results
	var resultTexts []string
	for i, res := range results {
		resultTexts = append(resultTexts, fmt.Sprintf("Result %d [%s] %s:\n%s",
			i+1, res.NodeID, res.Title, truncate(res.Content, 300)))
	}

	systemPrompt := `You are a relevance scoring system. Score each result on how well it answers the query.
Return a JSON array of scores (0.0 to 1.0) in the same order as the results.
Only return the JSON array, nothing else.`

	userPrompt := fmt.Sprintf(`Query: %s

Results:
%s

Return scores as JSON array (e.g., [0.9, 0.3, 0.7])`,
		query, strings.Join(resultTexts, "\n\n"))

	response, err := r.llm.Chat("", systemPrompt, userPrompt)
	if err != nil {
		return results, nil // Return original order on error
	}

	// Parse scores
	var scores []float64
	response = strings.TrimSpace(response)
	start := strings.Index(response, "[")
	end := strings.LastIndex(response, "]")
	if start >= 0 && end > start {
		jsonStr := response[start : end+1]
		json.Unmarshal([]byte(jsonStr), &scores)
	}

	// Apply scores
	for i := range results {
		if i < len(scores) {
			results[i].Score = scores[i]
		}
	}

	// Sort by score (descending)
	for i := 0; i < len(results); i++ {
		for j := i + 1; j < len(results); j++ {
			if results[j].Score > results[i].Score {
				results[i], results[j] = results[j], results[i]
			}
		}
	}

	return results, nil
}

// Answer generates a final answer using the retrieved content.
func (r *Retriever) Answer(query string, results []Result) (string, error) {
	if len(results) == 0 {
		return "I couldn't find relevant information in the document to answer your question.", nil
	}

	// Build context from results
	var contextParts []string
	for i, res := range results {
		contextParts = append(contextParts, fmt.Sprintf("--- Source %d: %s (path: %s) ---\n%s",
			i+1, res.Title, res.Path, res.Content))
	}

	systemPrompt := `You are a helpful assistant that answers questions based on the provided document context.
- Answer based ONLY on the provided context
- If the context doesn't contain enough information, say so
- Cite specific sources when possible
- Be concise and accurate`

	userPrompt := fmt.Sprintf(`Context from document:
%s

Question: %s

Answer:`, strings.Join(contextParts, "\n\n"), query)

	answer, err := r.llm.Chat("", systemPrompt, userPrompt)
	if err != nil {
		return "", fmt.Errorf("generate answer: %w", err)
	}

	return strings.TrimSpace(answer), nil
}

func truncate(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
