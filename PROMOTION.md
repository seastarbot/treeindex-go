# TreeIndex-Go — Promotion Materials

## 🐦 Twitter / X Thread

### Tweet 1 (Hook)
New open source project: TreeIndex-Go 🌳

A RAG framework that does NOT use vector embeddings.

Instead of: Document → Chunks → Embeddings → Vector DB
It does: Document → Tree Index → LLM Reasoning → Precise Extraction

Zero dependencies. Single binary. Pure Go.

### Tweet 2 (Why)
Why skip vectors?

- Embedding quality varies wildly on small/domain-specific docs
- Vector DB = another service to deploy and maintain
- Your LLM already understands document structure
- Tree indexing is simpler, faster to build, easier to debug

### Tweet 3 (How it works)
How TreeIndex works:

1. Parse document → heading structure becomes a tree
2. LLM generates summaries for each node
3. On query: LLM reads the tree outline, identifies relevant branches
4. Drills down to extract exact content

No cosine similarity. No embedding space. Just reasoning.

### Tweet 4 (Features)
TreeIndex-Go features:

🔶 Zero external dependencies (Go stdlib only)
🌳 Hierarchical tree index
🧠 LLM reasoning retrieval (OpenAI / Anthropic)
📄 PDF + Markdown support
📦 Single `go build` binary
💾 JSON-persisted indexes
🛠️ CLI + library API

### Tweet 5 (Demo)
Quick demo:

```bash
# View document tree (no LLM needed)
./treeindex tree whitepaper.pdf

# Build index with LLM summaries
OPENAI_API_KEY=sk-xxx ./treeindex index whitepaper.pdf

# Query
./treeindex query whitepaper.treeindex.json "What's the main argument?"
```

### Tweet 6 (CTA)
Open source, MIT license, ready to use:

github.com/seastarbot/treeindex-go

Built for GocoBase knowledge base backend. Contributions welcome!

#GoLang #RAG #LLM #OpenSource #AI

---

## 📰 Hacker News (Show HN)

**Title:** Show HN: TreeIndex-Go – Vectorless RAG using LLM tree reasoning

**Post:**

Hey HN,

I built TreeIndex-Go, a RAG framework in Go that replaces vector embeddings with LLM tree reasoning.

The core idea: instead of chunking documents into vectors and doing similarity search, TreeIndex builds a hierarchical tree from the document's heading structure, generates LLM summaries for each node, and uses LLM reasoning to navigate the tree and find relevant content.

**Why this approach?**

1. Vector search depends on embedding model quality — often poor for short, domain-specific, or technical docs
2. Requires a vector database (another infra dependency)
3. LLMs are already excellent at understanding document structure and locating information

**How it works:**

- Parse PDF/Markdown → extract heading hierarchy → build tree
- LLM summarizes each node (parent nodes summarize children)
- On query: present tree outline to LLM → it identifies relevant nodes → drill down for content
- Optional: LLM re-ranks results and generates a synthesized answer

**Key design decisions:**

- Zero external Go dependencies (net/http for LLM API calls only)
- Single binary deployment
- JSON-persisted indexes (load/query without re-parsing)
- Supports OpenAI, Anthropic, and any OpenAI-compatible API

**Tradeoffs:**

- Uses more LLM tokens per query than vector search (the tree navigation requires multiple LLM calls)
- Index building is slower than vector embedding
- But: retrieval quality is often better for structured documents, and you skip the entire vector DB infrastructure

Built as the knowledge base backend for GocoBase. MIT licensed.

github.com/seastarbot/treeindex-go

Would love feedback, especially on:
- Tree structure design decisions
- How to handle very large documents (100+ pages)
- Comparison approaches against hybrid vector+tree methods

---

## 🔴 Reddit

### r/golang

**Title:** TreeIndex-Go: A vectorless RAG framework in pure Go

**Post:**

I built a RAG framework that skips vector embeddings entirely and uses LLM reasoning to navigate a document tree instead.

The approach:
- Parse document (PDF/Markdown) into a heading-based tree
- LLM generates summaries for each node
- On query: LLM reads the tree outline, identifies relevant branches, drills down to extract content

Zero Go dependencies — just stdlib + net/http to call LLM APIs. Single binary, MIT license.

Would appreciate any feedback from Go devs. Especially curious about:
- Better ways to handle the tree data structures
- Concurrency patterns for parallel LLM calls
- Error handling patterns for API failures

GitHub: github.com/seastarbot/treeindex-go

### r/LocalLLaMA

**Title:** Alternative to vector RAG: Tree-based document indexing with LLM reasoning

**Post:**

For those of you running local models and frustrated with vector RAG quality:

I built TreeIndex-Go, a framework that uses hierarchical tree indexing + LLM reasoning instead of vector embeddings.

The idea: instead of embedding chunks and doing cosine similarity (which often fails on domain-specific content), build a tree from the document's structure and let the LLM navigate it.

Works with any OpenAI-compatible API (so Ollama, vLLM, llama.cpp, etc.)

Zero dependencies, single binary, MIT license.

github.com/seastarbot/treeindex-go
