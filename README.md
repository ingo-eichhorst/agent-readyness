<div align="center">

# Agent Readiness Score (ARS)

### *Measure how ready your codebase is for AI agents*

[![Go Reference](https://pkg.go.dev/badge/github.com/ingo-eichhorst/agent-readyness.svg)](https://pkg.go.dev/github.com/ingo-eichhorst/agent-readyness)
[![Go Report Card](https://goreportcard.com/badge/github.com/ingo-eichhorst/agent-readyness)](https://goreportcard.com/report/github.com/ingo-eichhorst/agent-readyness)
[![Coverage](https://img.shields.io/badge/coverage-88.8%25-brightgreen)](https://github.com/ingo-eichhorst/agent-readyness)
[![License](https://img.shields.io/github/license/ingo-eichhorst/agent-readyness)](https://github.com/ingo-eichhorst/agent-readyness/blob/main/LICENSE)
[![Release](https://img.shields.io/github/release/ingo-eichhorst/agent-readyness)](https://github.com/ingo-eichhorst/agent-readyness/releases)

[![ARS](https://img.shields.io/badge/ARS-Agent--Ready%208.0%2F10-green)](https://github.com/ingo-eichhorst/agent-readyness)

[Quick Start](#quick-start) •
[Features](#features) •
[Installation](#installation) •
[Usage](#usage) •
[Documentation](#documentation) •
[Contributing](#-contributing)

</div>

---

AI agents are already writing, refactoring, and debugging code at scale. But they don't fail gracefully like human developers—they fail catastrophically. The properties that make code "AI-friendly" are similar to those that make it "human-friendly," but agents have zero tolerance for deviation (Borg et al., 2026).

Humans compensate for bad code with intuition, tribal knowledge, and pattern recognition. Agents cannot. Where a senior developer slows down, an agent breaks.

**The Bottom Line:**
> Investing in code quality is the highest-leverage action you can take to enable AI agent productivity.

You could spend $10M/year on the best LLM API credits. Or you could refactor your God Classes, add architecture docs, and improve test coverage—and get better results with cheaper models.

The research is clear:

- ✅ Clean code reduces agent break rates by 7-15 percentage points
- ✅ Modular architecture enables 4.5x better context retrieval
- ✅ Documentation boosts success rates by 32.8%
- ✅ Test-driven workflows achieve 82.8% task completion

Agent Readiness isn't a nice-to-have—it's the difference between an agent that ships code and one that creates busywork.

📖 **[Read the detailed research evidence →](RESEARCH.md)**

---

## Quick Start

### Install

```bash
go install github.com/ingo-eichhorst/agent-readyness/cmd/ars@latest
```

Make sure `$GOPATH/bin` (usually `~/go/bin`) is in your PATH.

### Run Your First Scan

```bash
# Disable LLM features for your first test and faster scans (CI/CD)
ars scan /path/to/repo --no-llm

# Generate beautiful HTML report
ars scan /path/to/repo --no-llm --output-html report.html

# Scan a repo with all metrics (C4: Documentation & C7: Agent need Claude CLI)
ars scan /path/to/repo
```

**That's it!** You'll get a comprehensive analysis of your codebase's agent-readiness across 7 research-backed categories.

---

## Features

<table>
<tr>
<td width="50%">

### **Research-Backed Analysis**
7 categories, 38+ metrics, all grounded in peer-reviewed research with inline citations

### **Beautiful Reports**
Interactive HTML reports with charts, expandable sections, and mobile-responsive design

### **AI-Powered Insights**
Optional LLM analysis for documentation quality and live agent evaluation

</td>
<td width="50%">

### **Multi-Language Support**
Auto-detects and analyzes Go, Python, and TypeScript codebases

### **Actionable Recommendations**
Ranked improvement suggestions with impact scores and effort estimates

### **Baseline Comparison**
Track progress over time by comparing against previous scans

</td>
</tr>
</table>

---

## 📐 Architecture

Agent Readiness Score follows a pipeline architecture with pluggable analyzers. For detailed architecture documentation:

- **[System Architecture Overview](docs/architecture-overview.mermaid)** - High-level component diagram
- **[Pipeline Flow](docs/pipeline-flow-diagram.mermaid)** - Execution flow from scan to output
- **[Analyzer Architecture](docs/analyzer-architecture.mermaid)** - Category analyzers and language support
- **[C7 Agent Evaluation](docs/c7-agent-evaluation-sequence.mermaid)** - Live agent testing workflow
- **[Data Model](docs/data-model-class-diagram.mermaid)** - Core types and structures

For AI agents and detailed implementation guidance, see [CLAUDE.md](CLAUDE.md) and [agent.md](agent.md).

---

## Prerequisites

### Required

- **[Go](https://go.dev/doc/install) 1.21+** - The programming language runtime. ARS needs the newest version, and Go downloads it by itself

  <details>
  <summary>📦 Install Go</summary>

  **macOS:**
  ```bash
  brew install go
  # OR download from: https://go.dev/dl/
  ```

  **Linux:**
  ```bash
  wget https://go.dev/dl/go1.27.5.linux-amd64.tar.gz
  sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.5.linux-amd64.tar.gz
  export PATH=$PATH:/usr/local/go/bin
  ```

  **Windows:**
  ```powershell
  # Download and run installer from: https://go.dev/dl/
  # Or via Chocolatey:
  choco install golang
  ```

  Verify installation: `go version`

  </details>

### Optional (for LLM Features)

- **[Claude Code CLI](https://code.claude.com/docs/en/quickstart)** - For advanced documentation analysis (C4) and live agent evaluation (C7)

  <details>
  <summary>🤖 Install Claude Code CLI</summary>

  **macOS / Linux:**
  ```bash
  curl -fsSL https://claude.ai/install.sh | bash
  ```

  **Windows (PowerShell):**
  ```powershell
  irm https://claude.ai/install.ps1 | iex
  ```

  **Setup:**
  ```bash
  # Complete one-time OAuth authentication
  claude auth login

  # Verify installation
  claude --version
  ```

  **Note:** No API key configuration needed - the CLI handles authentication automatically.

  </details>

---

## Installation

### Via Go Install (Recommended)

```bash
go install github.com/ingo-eichhorst/agent-readyness/cmd/ars@latest
```

The binary will be installed to `$GOPATH/bin` (usually `~/go/bin`). Make sure this is in your PATH.

### Build from Source

```bash
git clone https://github.com/ingo-eichhorst/agent-readyness.git
cd agent-readyness
go build -o ars ./cmd/ars
```

### Pre-built Binaries

Pre-built binaries will be available on the [releases page](https://github.com/ingo-eichhorst/agent-readyness/releases) for future releases.

---

## Usage

### Basic Commands

```bash
# Scan current directory
ars scan .

# Scan specific directory
ars scan /path/to/project

# Generate interactive HTML report
ars scan . --output-html report.html

# JSON output for CI/CD integration
ars scan . --json > results.json
```

### LLM Features

ARS includes **optional AI-powered analysis** that automatically enables when Claude CLI is detected:

```bash
# LLM features auto-enabled when Claude CLI is available
ars scan .
# Output: "Claude CLI detected (claude 2.x.x) - LLM features enabled"
# Both C4 (documentation analysis) and C7 (agent evaluation) run automatically

# Explicitly disable LLM features for faster scans (CI/CD)
ars scan . --no-llm
# Output: "LLM features disabled (--no-llm flag)"
```

With these features, the Claude CLI reads the scanned code and sends parts of it to the provider of the model. Use `--no-llm` for code that must not leave your computer, and for code that you do not trust (see the [Security Policy](SECURITY.md)).

### Debug Mode

When investigating C7 Agent Evaluation scores, use debug mode:

```bash
# Show debug output (prompts, responses, scoring traces)
ars scan . --debug

# Save responses for offline analysis (no Claude CLI calls on replay)
ars scan . --debug --debug-dir ./c7-debug

# Pipe output to files
ars scan . --debug --json > results.json 2>debug.log
```

---

## 🔍 What Gets Analyzed

Agent Readiness Score evaluates your codebase across **7 research-backed categories**:

<table>
<tr>
<th width="20%">Category</th>
<th width="40%">What It Measures</th>
<th width="40%">Key Metrics</th>
</tr>

<tr>
<td><strong>C1</strong><br/>Code Quality</td>
<td>Structural complexity and maintainability patterns that affect agent comprehension</td>
<td>
• Cyclomatic complexity<br/>
• Function length<br/>
• Code duplication<br/>
• Coupling metrics (Go only)
</td>
</tr>

<tr>
<td><strong>C2</strong><br/>Semantics</td>
<td>Explicitness of types, names, and intentions that help agents understand purpose</td>
<td>
• Type annotation coverage<br/>
• Naming consistency<br/>
• Magic number detection<br/>
• Interface clarity
</td>
</tr>

<tr>
<td><strong>C3</strong><br/>Architecture</td>
<td>Structural organization and dependency patterns that enable navigation</td>
<td>
• Directory depth<br/>
• Module coupling<br/>
• Share of modules in circular dependencies<br/>
• Dead code detection
</td>
</tr>

<tr>
<td><strong>C4</strong><br/>Documentation</td>
<td>Quality and completeness of human and machine-readable documentation</td>
<td>
• README presence & clarity<br/>
• Comment density<br/>
• API documentation<br/>
• Example quality (AI-evaluated)
</td>
</tr>

<tr>
<td><strong>C5</strong><br/>Temporal Dynamics</td>
<td>Change patterns and stability indicators from git history</td>
<td>
• Code churn rate<br/>
• Temporal coupling<br/>
• Hotspot identification<br/>
• Change frequency
</td>
</tr>

<tr>
<td><strong>C6</strong><br/>Testing</td>
<td>Test infrastructure that enables safe agent modifications</td>
<td>
• Test-to-source ratio<br/>
• Code coverage<br/>
• Test isolation<br/>
• Assertion quality
</td>
</tr>

<tr>
<td><strong>C7</strong><br/>Agent Evaluation</td>
<td>Live AI agent performance on real tasks (requires Claude CLI)</td>
<td>
• Task execution consistency<br/>
• Code comprehension<br/>
• Cross-file navigation<br/>
• Documentation accuracy detection
</td>
</tr>
</table>

### Score Tiers

| Score | Tier | Meaning |
|-------|------|---------|
| **8.0-10.0** | 🟢 **Agent-Ready** | Agents work efficiently with minimal supervision |
| **6.0-7.9** | 🟡 **Agent-Assisted** | Agents are productive with human oversight |
| **4.0-5.9** | 🟠 **Agent-Limited** | Agents struggle and require significant guidance |
| **0.0-3.9** | 🔴 **Agent-Hostile** | Agents fail frequently or produce incorrect results |

---

## 🏛️ Architecture Score (MMI)

The **Modularity Maturity Index (MMI)** rates from 0 to 10 how well people can understand and change a codebase: modularity (45%), hierarchy (30%) and pattern consistency (25%), from 22 criteria. Carola Lilienthal is the author of the index, its criteria, weights and limits ([sources](#sources-of-the-mmi)). ARS calculates it next to the seven categories.

- **It is not part of the composite score.** It changes no category score, no tier and no recommendation. C3 only borrows the limits of one criterion: `modules_in_cycles_pct`, the share of modules in cycles, uses those of 2.2.1 with lines between them.
- **Most projects get a range and not a single value.** ARS can measure 8 of the 22 criteria from the code alone, and they complete 25% of the weight. Nine more need a description of the intended architecture. Five are questions that only people can answer. A single value appears when every criterion that applies has a score. Until then the report shows the lowest and the highest possible value, and what is missing.
- **Where you see it:** always in the JSON output (`mmi`). In the terminal and in the HTML report only if `.arsrc.yml` has an `architecture` block, or with `--verbose`. In the terminal, `--verbose` also names the files behind each criterion.

```
Architecture (MMI): between 3.9 and 8.2, 40% of the weight measured
```

| MMI | Meaning |
|-----|---------|
| **8 to 10** | Little technical debt |
| **4 to 8** | Refactoring is needed |
| **Below 4** | Replacing the system becomes an option |

### Describe the intended architecture

Put an `architecture` block into `.arsrc.yml` in the scanned folder, or into a file that you pass with `--config`. Every part is optional. Describe the architecture you want, not the one you find: layers that are derived from today's dependencies always get full points for their order (2.1.1).

```yaml
version: 1
architecture:
  layers:                     # top to bottom: a layer may use every layer below it
    - {name: entry, match: ["/cmd/**"]}
    - {name: domain, match: ["/internal/orders/**", "/internal/billing/**"]}
    - {name: storage, match: ["/internal/db/**"]}
  modules:                    # a module may use only the modules it lists under uses
    - name: orders
      match: ["/internal/orders/**"]
      uses: [billing]
      interface: ["/internal/orders/api.go"]    # the files that others may use
    - name: billing
      match: ["/internal/billing/**"]
      uses: []
      interface: ["/internal/billing/api.go"]
  patterns:                   # same fields as modules
    - {name: repository, match: ["/internal/**/*_repo.go"], uses: []}
  ignore_cycles: ["/internal/db/model/**"]      # files whose cycles you accept
  review:                     # yes (10 points), partial (5) or no (0)
    clear_responsibilities: partial             # 1.1.5
    folders_mirror_architecture: yes            # 1.1.6
    interfaces_visible: no                      # 1.2.2
    patterns_visible: yes                       # 3.3
    domain_and_technical_separate: partial      # 3.4
    reviewed_by: [Ada, Grace]
    reviewed_at: 2026-12-30
```

**Path patterns**

- A pattern starts with `/`, the scanned folder. `*` and `?` stay inside one name. `**` stands for any number of folders, so `/cmd/**` is everything in `cmd`.
- Ranges such as `[a-z]` are not supported. For a folder called `[slug]`, write `'/app/\[slug\]/**'` in single quotes: in double quotes, YAML does not accept the `\`.
- `**` inside a name is not supported. Write `/a/**/*.py` and not `/a/**.py`.

**Rules**

- A mistake ends the scan with an error: an unknown key in the block, a file in two layers (or two modules, or two patterns), a block without a source file, an `interface` that matches none of its own files, or a name under `uses` that does not exist.
- **Interfaces (1.2.1):** the criterion needs at least one `interface`. As soon as one module has it, 1.2.1 stays missing until every module that others use has one. Otherwise one tidy module would speak for all of them. Layers can have an `interface` too, and the same rule applies to them. If only the modules have interfaces, 1.2.1 is about modules only, and the other way round. The `interface` of a pattern counts in 3.2.
- **Accepted cycles:** `ignore_cycles` leaves a cycle out only if the list covers all files of all its members. A cycle that reaches further counts in full. A Go type is a member with the file that declares it, a package with every file in its folder. The report says next to the score how many cycles are left out. One loop can count twice there, as a cycle of classes and as a cycle of packages.
- **Review:** the book has two people answer together and then discuss the result in a larger group. The report shows who answered and when.

<details>
<summary><strong>All 22 criteria and how ARS measures them</strong></summary>

| ID | What it rates | Needs |
|----|---------------|-------|
| 1.1.1 | Share of lines that belong to a module | `modules` |
| 1.1.2 | Share of lines that belong to a layer | `layers` |
| 1.1.3 | Balance of the module sizes: (largest / smallest) / number of modules | `modules` |
| 1.1.4 | The same for layers | `layers` |
| 1.1.5 | Modules, layers, packages and classes each have one clear job | `review` |
| 1.1.6 | Folders or projects mirror the layers and modules | `review` |
| 1.2.1 | Share of relations that bypass the interface of a module or layer | `interface` |
| 1.2.2 | Interfaces are visible in the folders or projects | `review` |
| 1.3.1 | Share of lines in large classes (files over 1,000 lines) | Code |
| 1.3.2 | Share of lines in long methods (over 50 lines) | Code |
| 1.3.3 | Share of classes in large packages (over 40 classes in one folder) | Code |
| 1.3.4 | Share of methods with a cyclomatic complexity over 20 | Code |
| 2.1.1 | Share of relations that break the order of the layers | `layers` |
| 2.1.2 | Share of relations that break the rules between modules | `modules` |
| 2.2.1 | Share of classes in cycles | Code |
| 2.2.2 | Share of packages in cycles | Code |
| 2.2.3 | Number of classes in the largest cycle | Code |
| 2.2.4 | Number of packages in the largest cycle | Code |
| 3.1 | Share of lines that belong to a named pattern | `patterns` |
| 3.2 | Share of relations that break the rules between patterns | `patterns` |
| 3.3 | Patterns are visible in names, types or annotations | `review` |
| 3.4 | Domain code and technical code are separate | `review` |

The book leaves some definitions open. These are the choices of ARS:

- **Large, long and complex (1.3):** the book measures a large class per file, from 1,000 lines on. For the others it gives a range: 40 to 50 executable lines for a method, 5 to 40 classes for a package, and a maximum complexity somewhere between 10 and 20. ARS takes the upper end and counts comments and blank lines too.
- **Classes and packages per cycle (2.2.3, 2.2.4):** the largest cycle, not the average.
- **Class:** in Go a named type with its methods, in Python and TypeScript a file. Cycles between free Go functions are therefore invisible. Without `ignore_cycles`, 2.2.1 and `modules_in_cycles_pct` in C3 are the same number for Python and TypeScript. For Go they can differ, because a module in C3 is a package.
- **Package:** a folder.
- **Relation:** a file that uses a file of another module, layer or pattern. Uses inside a block do not count.
- **Does not apply:** a share of nothing, or the balance of a single module, leaves the average of its section. If nothing in a section applies, there is no single value.

</details>

### Limits

- **The MMI was built for people.** It rests on how people remember and group things. It is plausible that it also says how well coding agents work, but nobody has shown it.
- **It was built for other languages.** The 22 systems compared in the book are written in Java, C#, C++ and PHP. Using its limits for Go, Python and TypeScript is a transfer. For example, the Go compiler forbids package cycles, so a Go project always gets full points for 2.2.2 and 2.2.4.
- **A model can be fitted to the code.** The score is only as honest as the description of the architecture and the answers of the reviewers.
- **Ranges do not rank projects.** Without an `architecture` block the range is at least 7.5 points wide. Compare the sections instead.

### Sources of the MMI

- Carola Lilienthal, [*Langlebige Software-Architekturen*](https://www.oreilly.com/library/view/langlebige-software-architekturen-4th/9781098169091/), 4th edition, dpunkt.verlag, 2024. Chapter 11 has the index, chapters 6 to 10 have the definitions.
- Carola Lilienthal, ["Improve Your Architecture with the Modularity Maturity Index"](https://www.oreilly.com/library/view/software-architecture-metrics/9781098112226/ch04.html), chapter 4 in *Software Architecture Metrics*, O'Reilly, 2022. The same weights and limits, in English.

---

## Documentation

- **[RESEARCH.md](RESEARCH.md)** - Detailed academic evidence and citations
- **[CHANGELOG.md](CHANGELOG.md)** - Release history and upgrade guidance
- **[CONTRIBUTING.md](CONTRIBUTING.md)** - How to contribute to this project
- **[CLAUDE.md](CLAUDE.md)** - Detailed architecture for AI agents
- **[AGENTS.md](AGENTS.md)** - Precise instructions for AI coding agents

---

## 🤝 Contributing

We welcome contributions from both humans and AI agents! 🤖🤝👥

### For Human Contributors

1. Check out issues labeled [`good first issue`](https://github.com/ingo-eichhorst/agent-readyness/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)
2. Read [CONTRIBUTING.md](CONTRIBUTING.md) for setup and workflow
3. Submit PRs following [Conventional Commits](https://www.conventionalcommits.org/)

### For AI Coding Agents

1. Read [AGENTS.md](AGENTS.md) for precise technical boundaries
2. Follow exact commands and code patterns specified
3. Complement with [CLAUDE.md](CLAUDE.md) for architecture details

### Development Setup

```bash
# Clone and build
git clone https://github.com/ingo-eichhorst/agent-readyness.git
cd agent-readyness
go build -o ars ./cmd/ars

# Run tests
go test ./...

# Run tests with coverage
go test ./... -coverprofile=cover.out
go tool cover -html=cover.out

# Update coverage badge (run this script to see current coverage)
./scripts/update-coverage-badge.sh

# Format code
gofmt -w .

# Run scan on the project itself
./ars scan .
```

---

## 📊 Example Output

```
Agent Readiness Score: 6.6 / 10
Tier: Agent-Assisted 🟡
────────────────────────────────────────
C1: Code Quality             7.2 / 10
C2: Semantic Explicitness    8.1 / 10
C3: Architectural Design     5.4 / 10
C4: Documentation Quality    4.8 / 10
C5: Temporal Dynamics        7.3 / 10
C6: Testing Infrastructure   9.1 / 10
C7: Agent Evaluation         8.9 / 10
────────────────────────────────────────

Top Recommendations
══════════════════════════════════════
  1. Improve Documentation Coverage
     Impact: +1.2 points
     Effort: Medium
     Action: Add missing README sections and API docs

  2. Reduce Architectural Complexity
     Impact: +0.8 points
     Effort: High
     Action: Break down large modules and reduce coupling
```

---

## Star History

If you find this project useful, please consider giving it a star! ⭐

<div align="center">

[![Star History Chart](https://api.star-history.com/svg?repos=ingo-eichhorst/agent-readyness&type=Date)](https://star-history.com/#ingo-eichhorst/agent-readyness&Date)

</div>

---

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

---

## Contributors

Thanks to these wonderful people for their contributions!

| Contributor | Contribution |
|---|---|
| [@raifdmueller](https://github.com/raifdmueller) | Bug report & root cause analysis ([#73](https://github.com/ingo-eichhorst/agent-readyness/issues/73)) |

---

## Acknowledgments

Built with research from leading institutions and grounded in peer-reviewed publications. See [RESEARCH.md](RESEARCH.md) for 58+ academic citations spanning:

- Software Engineering (McCabe, Fowler, Martin, Gamma)
- Programming Language Theory (Pierce, Cardelli, Wright)
- Empirical Software Studies (Nagappan, Bird, Hassan, Mockus)
- AI & LLM Research (Jimenez, Kapoor, Ouyang, Haroon, Borg)

---

<div align="center">

**Made with ❤️ for the future of AI-assisted development**

[Report Bug](https://github.com/ingo-eichhorst/agent-readyness/issues) •
[Request Feature](https://github.com/ingo-eichhorst/agent-readyness/issues)

</div>
