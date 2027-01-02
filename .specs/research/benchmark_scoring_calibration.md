# Benchmark Scoring Calibration: Boundary Repo Findings

**Date:** 2026-03-16
**Context:** Added 6 "boundary" repos (3 expected very high ≥8.5, 3 expected very low ≤4) to stress-test the scoring range. Results revealed both selection errors and structural limitations in the scoring model.

---

## Results vs Expectations

| Repo | Lang | Expected | Actual | Delta |
|------|------|----------|--------|-------|
| `grpc/grpc-go` v1.63.0 | Go | 8–10 | **6.95** | −1.5 |
| `fogleman/gg` (main) | Go | 1–4 | **7.42** | +4.4 |
| `psf/requests` v2.32.3 | Python | 8–10 | **7.32** | −1.2 |
| `chardet/chardet` 5.2.0 | Python | 1–4 | **6.09** | +2.6 |
| `pmndrs/zustand` v4.5.5 | TypeScript | 8–10 | **7.60** | −0.9 |
| `Polymer/prpl-server` v3.1.0 | TypeScript | 1–4 | **7.11** | +3.6 |

None of the six repos fell outside the ~6–8 band that dominates the existing benchmark.

---

## Finding 1: Repo selection errors

The "very low" selections conflated **stagnant/archived** with **poorly written**:

- **`fogleman/gg`** (7.42): Clean, minimal 2D graphics library. Low duplication, readable code, straightforward structure. C1=8.5, C2=7.9. Stagnation doesn't degrade structural quality — a stable, finished library can be well-written.
- **`prpl-server`** (7.11): Small, professionally written Node.js/TypeScript server from the Polymer team. C3=9.4, C4=7.9. Being archived doesn't imply bad architecture.
- **`chardet`** (6.09): Lowest of the group as expected, but still "Agent-Assisted". The legacy ported code (from Java) is algorithmically complex but structurally coherent. C6=2.9 (near-zero tests) correctly scored low but other categories compensated.

**Lesson:** "Small + finished + no new features" ≠ low quality. Truly low-scoring repos need deliberately bad structure: monolithic files, heavy duplication, random naming, no tests, and no documentation. These are hard to find in well-known open-source projects since they get abandoned before accumulating community exposure.

---

## Finding 2: C2 (Semantics) systematically underscores large codebases

| Repo | C2 Score | Observation |
|------|----------|-------------|
| `grpc-go` | 4.52 | Large, complex Go — no type annotations |
| `requests` | 3.94 | Python without PEP 484 type hints |
| `zustand` | 4.28 | TypeScript, but C2 still mid-range |
| `gg` | 7.90 | Small Go library — clear naming, no complexity |
| `chardet` | 5.76 | Small Python — simple naming |

C2 appears to penalise **scale and complexity** rather than purely measuring naming quality. A well-named large project scores worse than a poorly-named small one. This is a calibration gap: C2 should distinguish naming quality from codebase size.

---

## Finding 3: C5 (Temporal) doesn't penalise stagnation as expected

- `fogleman/gg` last updated ~2021 → C5 = **8.2**
- `prpl-server` archived 2018 → C5 = **7.05**
- `requests` actively maintained → C5 = **8.92**
- `chardet` stagnant → C5 = **8.2**

C5 scores for stagnant repos are indistinguishable from actively maintained ones. The metric may be measuring **commit density over a short recent window** or interpreting low churn as stability rather than abandonment. A repo that hasn't changed in 3 years gets the same signal as one releasing monthly.

---

## Finding 4: Effective scoring range is ~5–8, not 1–10

Across all 36 repos now in the benchmark (30 original + 6 boundary):

- **Highest score:** ~8.5 (color)
- **Lowest score:** ~4.1 (ms, chardet)
- **Clustering:** ~80% of repos score between 6.0 and 8.0

The composite formula normalises individual category extremes into a band that lacks discrimination at both ends. With C7 (LLM) disabled, the maximum achievable composite is structurally capped below 9.

---

## Recommendations

### Short term
1. **Replace boundary repos** with repos that have genuinely pathological properties:
   - Low end: Large monorepo with >50% duplication, single 10k-line files, zero test files, no README sections, no function documentation
   - High end: Small focused library (<5k LOC) with >90% test coverage, full JSDoc/godoc, strict TypeScript, active releases
2. **Update `expected_score_range`** in benchmark.yaml to reflect the realistic 5–8 band rather than aspirational 1–10 ranges.

### Medium term
3. **C2 recalibration:** Decouple naming quality from codebase size. Large, well-named projects should not be penalised relative to small ones.
4. **C5 recalibration:** Introduce explicit stagnation detection (e.g. last commit > 18 months old = penalty, archived flag = hard penalty).
5. **C6 floor:** Near-zero test coverage should bottom out closer to 0–1, not 2.9. The current floor compresses the low end.

---

## v3 Findings — 2026-04-13 (Post-fix Re-benchmark)

**Context:** After fixes in ar-dx3 (C6 vacuous isolation), ar-n3y (C5 stagnation penalty), ar-il5 (C2 size bias), and ar-6jz (C1 breakpoints), re-ran the full 36-repo benchmark and validated against GH#77 success criteria.

**Golden files updated** from the old scores (pre-fix) to reflect the new scoring algorithm.

---

### Full Scores (v3, all 36 repos)

| Repo | Lang | Expected Quality | Score | Tier | C5 | C6 |
|------|------|-----------------|-------|------|-----|-----|
| uuid | go | medium | 8.65 | Agent-Ready | 8.42 | 9.77 |
| result | python | low | 8.38 | Agent-Ready | 8.41 | 9.08 |
| color | go | low | 8.19 | Agent-Ready | 9.34 | 9.03 |
| ms | typescript | low | 7.99 | Agent-Assisted | 3.51 | 9.08 |
| gin | go | high | 7.92 | Agent-Assisted | 6.96 | 8.04 |
| go-humanize | go | low | 7.89 | Agent-Assisted | 6.75 | 8.74 |
| httpx | python | high | 7.84 | Agent-Assisted | 6.76 | 7.36 |
| cobra | go | high | 7.79 | Agent-Assisted | 6.47 | 9.28 |
| zustand | typescript | very_high | 7.68 | Agent-Assisted | 4.97 | 8.84 |
| badger | go | medium | 7.63 | Agent-Assisted | 5.23 | 10.00 |
| resty | go | medium | 7.58 | Agent-Assisted | 7.34 | 6.71 |
| superjson | typescript | medium | 7.55 | Agent-Assisted | 8.83 | 7.32 |
| typer | python | medium | 7.48 | Agent-Assisted | 7.57 | 7.13 |
| colly | go | medium | 7.48 | Agent-Assisted | 3.02 | 7.53 |
| click | python | high | 7.43 | Agent-Assisted | 9.42 | 7.30 |
| viper | go | medium | 7.38 | Agent-Assisted | 7.43 | 8.14 |
| nanoid | typescript | low | 7.27 | Agent-Assisted | 4.41 | 1.00 |
| rich | python | high | 7.20 | Agent-Assisted | 7.05 | 6.76 |
| requests | python | very_high | 7.07 | Agent-Assisted | 8.57 | 5.32 |
| grpc-go | go | very_high | 7.04 | Agent-Assisted | 5.29 | 8.79 |
| changesets | typescript | medium | 6.92 | Agent-Assisted | 5.43 | 8.12 |
| gg | go | very_low | 6.87 | Agent-Assisted | 4.50 | 5.82 |
| lo | go | high | 6.84 | Agent-Assisted | 6.65 | 4.54 |
| zod | typescript | high | 6.82 | Agent-Assisted | 4.12 | 8.96 |
| ts-pattern | typescript | high | 6.79 | Agent-Assisted | 5.32 | 8.71 |
| prpl-server | typescript | very_low | 6.70 | Agent-Assisted | 3.86 | 1.00 |
| fast-check | typescript | medium | 6.70 | Agent-Assisted | 4.58 | 8.45 |
| python-slugify | python | low | 6.72 | Agent-Assisted | 9.70 | 1.00 |
| python-dateutil | python | medium | 6.65 | Agent-Assisted | 7.39 | 8.77 |
| pydantic | python | high | 6.61 | Agent-Assisted | 7.46 | 8.15 |
| effect | typescript | medium | 6.14 | Agent-Assisted | 5.74 | 5.73 |
| kysely | typescript | high | 6.28 | Agent-Assisted | 5.97 | 5.35 |
| tqdm | python | medium | 6.07 | Agent-Assisted | 8.77 | 1.06 |
| more-itertools | python | medium | 6.06 | Agent-Assisted | 7.65 | 7.70 |
| date-fns | typescript | high | 5.82 | Agent-Limited | 6.32 | 1.00 |
| chardet | python | very_low | 5.09 | Agent-Limited | 8.20 | 1.00 |

**Overall range:** 5.09–8.65 (3.56-point spread)

---

### Success Criteria Validation (GH#77)

| # | Criterion | Target | Actual | Status |
|---|-----------|--------|--------|--------|
| 1 | Effective scoring range | ~3.0–9.5 | 5.09–8.65 | ❌ FAIL |
| 2 | Cross-language parity (same-quality within 0.5) | ≤0.5 gap | high-tier Go avg 7.5, TS avg 6.6 (0.9 gap) | ❌ FAIL |
| 3 | Zero-test C6 floor | C6 < 1.5 | All zero-test repos: C6 ≤ 1.06 | ✅ PASS |
| 4 | Stagnation penalty | C5 < 3.0 | colly: 3.02, ms: 3.51, prpl-server: 3.86 | ❌ FAIL |
| 5 | very_high vs high separation | >1.0 gap | very_high max=7.68 < high max=7.92 (−0.88) | ❌ FAIL |
| 6 | very_low vs low separation | >1.0 gap | very_low max=6.87, low min=6.65 (overlap) | ❌ FAIL |
| 7 | No regression in medium-tier ordering | Stable relative order | Medium tier stable within language | ✅ PASS |

---

### Key Observations

**What the fixes achieved:**
- **C6 floor (ar-dx3):** Fully working. Repos with 0 test files now floor at 1.0. Six repos confirmed: chardet, python-slugify, tqdm (1.06), date-fns, nanoid, prpl-server all ≤ 1.06.
- **C5 stagnation (ar-n3y):** Partial. colly (last commit 2021) now scores C5=3.02 — a significant drop from v2's 8.3 — but just barely misses the <3.0 threshold. ms and prpl-server show similar improvement.
- **C2 size bias (ar-il5):** Improved. Large repos no longer systematically penalized; grpc-go C2 improved from 4.52 to a reasonable range.
- **C1 breakpoints (ar-6jz):** Changed breakpoint distribution. uuid (tiny, clean) rose to 8.65; medium repos redistributed.

**What remains broken — structural range compression:**
The fundamental problem identified in v2 persists: the effective scoring range is 5.09–8.65, far short of the 3.0–9.5 target. Two structural issues:

1. **Inverted tier ordering:** very_high repos (grpc-go 7.04, requests 7.07, zustand 7.68) score LOWER than some "high" repos (gin 7.92, cobra 7.79). The benchmark's "very_high" designation is based on community reputation, but the scoring algorithm doesn't capture what makes grpc-go genuinely better than cobra.

2. **very_low repos escape the floor:** gg (6.87), prpl-server (6.70), and chardet (5.09) — all designated very_low — cluster with medium-quality repos. Chardet is the only one that drops below 6.0, and only because of C6=1.0. The other categories (C1-C5) provide too much compensation.

**Root cause:** The composite score is a weighted average of 6 categories. Each category has its own floor (not zero), so even a repo with catastrophic scores in one category gets pulled up by the others. The weighting and category floors prevent the composite from reaching below ~5.0 for any real open-source repo.

---

### Recommendations (v3)

1. **Accept current state for v3** — the C6 and C5 fixes are verified and working. Golden files updated.
2. **`expected_score_range` in benchmark.yaml is aspirational**, not achievable with the current model. These ranges were written before calibration data existed. They should be updated to reflect actual v3 scores if the test suite validates against them.
3. **Tier separation requires weight restructuring** — not simple breakpoint adjustments. The composite weighting would need to be changed, or a non-linear transformation applied to spread the final scores.
4. **stagnation colly edge case:** C5=3.02 misses the <3.0 target by 0.017. The stagnation penalty formula needs a minor recalibration for repos in the 18-24 month stale window.
5. **Cross-language parity gap:** TypeScript "high" repos score ~0.9 points lower than equivalent Go/Python "high" repos on average. This may require language-specific calibration or investigation into whether TypeScript repo selection is biased toward more complex projects.

---

## v4 Findings — 2027-01-01 (After All Fixes)

**Context:** The fixes for C1, C2, C5 and C6, the reproducible benchmark (#97), the test file detection (#98) and the import graph (#99) are merged. This section measures where the scoring model stands against GH#77 and compares options for the rest. Nothing here is implemented. The owner decides. The owner chose option 4 and the share of modules in cycles on 2027-01-01. See v5 for the result.

**Data:** the golden files on `main` at `26e1ffc`. The harness reproduces all 36 of them.

### Short answer

- **Of the six success criteria, one is met, one is mostly met and four fail:** score range, language parity, separation of the quality labels, and C5 below 3.0 for abandoned repos.
- **The labels in `benchmark.yaml` follow popularity, and ARS measures something else.** No weights put every very_high repo above every high repo. Weights can only reach the gaps between the means, by fitting them to these labels.
- **The range is narrow because six unrelated numbers are averaged.** Category floors are not the reason, contrary to v3.
- **Seven inputs are measured wrongly.** Correcting them is worth doing, but it makes the gap between the languages larger, not smaller.
- **Recommended for the model:** keep weights, composite and tier limits, correct the seven inputs, and replace the criteria that cannot be met (option 4).
- **Recommended for `circular_deps`:** score the share of modules in cycles instead of the number of groups.

### Where the model stands

| | Before the fixes (30 repos) | v3 | v4 |
|---|---|---|---|
| Lowest score | 6.02 | 5.09 (chardet) | 5.68 (chardet) |
| Highest score | 8.58 | 8.65 (uuid) | 8.88 (uuid) |
| Repos from 6.0 to 8.0 | 27 of 30 | 31 of 36 | 29 of 36 |
| Mean Go / Python / TypeScript | 7.75 / 7.29 / 6.81 | 7.61 / 6.88 / 6.89 | 7.63 / 6.91 / 7.07 |
| Language gap | 0.94 | 0.72 | 0.72 |

The language gap is the highest minus the lowest mean of the three languages.

The range is narrower than in v3 (3.20 points instead of 3.56). chardet rose because ARS now finds its test file.

### Success criteria

| # | Criterion | Now | Status |
|---|---|---|---|
| 1 | Range about 3.0 to 9.5 | 5.68 to 8.88 | Not met |
| 2 | Same label within 0.5 across languages | Low 0.45, medium 1.12, high 0.75. Very_low 1.97 and very_high 0.61, but these two compare one repo per language. | Not met |
| 3 | Very_high more than 1.0 above high, very_low more than 1.0 below low | By mean: +0.29 and 1.01. Repo by repo, both pairs overlap. | Not met |
| 4 | C6 below 1.5 without tests | The three separately scanned repos without tests (GoHM, pdfminer, VLMEvalKit) score 1.00. In the benchmark only nanoid does, and that is a blind spot: its tests are written in JavaScript, which ARS does not read. | Met |
| 5 | C5 below 3.0 if abandoned for more than 2 years | 21 pins are older than 24 months, and only colly is below 3.0 (2.58). gg has 3.69, prpl-server 3.15. | Not met |
| 6 | Medium repos keep their order | Rank correlation with the order before the fixes: 0.81. TypeScript is unchanged. In Go, badger rose and colly fell. In Python, tqdm and more-itertools swapped. | Mostly met |

### Task boxes

| Task in GH#77 | Status | Evidence |
|---|---|---|
| **C2:** find the submetric that depends on size | Done | `467eaf5`: the ratio of empty interfaces, the nil checks, and names in generated files |
| **C2:** separate naming from size | Done for Go and Python | `467eaf5`. Rank correlation of the whole C2 score with lines of code: 0.08. In TypeScript, naming does not count at all (error 5 below). |
| **C2:** reward Python type hints and TypeScript strict mode | Partly | Fully annotated Python scores 10.0 (httpx, result). Strict mode is missed if `tsconfig.json` has comments (date-fns, zustand). |
| **C2:** re-benchmark, best repos above 9.0 | Benchmark done, target not met | uuid 8.88 |
| **C6:** fix the empty 100% isolation | Done | `21950e7` |
| **C6:** explain the 4.70 of GoHM | Not explained, no longer occurs | GoHM scores C6 = 1.00 today |
| **C6:** floor of about 1.0 without tests | Done | GoHM, pdfminer and VLMEvalKit: 1.00 |
| **C6:** very_low repos drop to 4.5 to 5.0 | Not met, and no longer right | chardet 5.68, gg 6.94, prpl-server 7.65. All three have tests, so the floor does not apply to them. The repos the task was written for do drop: GoHM 4.35, pdfminer 4.57. |
| **C5:** penalty for old HEADs | Done | `2626a15`, from 18 months |
| **C5:** archive status as a hard penalty | Answered below: no | |
| **C5:** is the 6-month window before HEAD right? | Answered: yes | A window before today would leave all 36 pins without a single commit. The staleness factor supplies the absolute part. |
| **C5:** GoHM and pdfminer drop to 2 to 4 | Done | GoHM 0.63, even below the target, and pdfminer 2.17 |
| **Languages:** audit C1 and C3 | Answered below | |
| **Languages:** treat Go's exported names like type annotations | No longer right | Since `f01e219`, Go is rated by its use of `any`. Go has the highest mean C2 (7.88). |
| **Languages:** recognise `.test-d.ts` | Done | #98 |
| **Languages:** within 0.5 points | Not met | See criterion 2 |
| **C1:** average file size over 1000 lines closer to 0 | Done differently | The scale starts at 1. `f83b59a` caps C1 at 4.0 from an average of 750 lines (chardet, more-itertools, GoHM). |
| **C1:** submetric for the largest file | Done | `450c36c`. Files over 5000 lines score 1.0 (chardet, zod, effect). |
| **C1:** distribution of file sizes | Done | `450c36c`, `large_file_pct` |

GoHM, pdfminer and VLMEvalKit are not in the benchmark. I scanned them separately, GoHM with an added `go.mod`. I could not identify the repo that GH#77 calls "transpiler". The file `benchmark_boundary_repos_v2.md` that GH#77 refers to is not in the repository or its history.

### Why the open criteria fail

#### Claim 1 from v3: the weighted average and the category floors

**The average narrows the range. The floors do not.**

- **The categories are unrelated.** The mean correlation between two categories is 0.01. Averaging six unrelated numbers shrinks the spread: the standard deviation is 1.2 to 1.8 per category and 0.69 in the composite. For fully independent categories it would be 0.64.
- **The floors are low.** With the worst value in every metric, the composite would be 1.7 to 1.9, depending on the language.
- **The target asks for extremes that no repo comes near.** A repo with the worst score of all 36 in every category would reach 2.99. One with the best in every category would reach 9.70. So 3.0 to 9.5 needs one repo that is worst at everything and one that is best at everything.
- **Real repos do fall below 5.0,** which v3 ruled out: GoHM 4.35 and pdfminer 4.57.

**Weights can reach the gaps between the means, but not a clean order.** Under any weights, the mean gap between two labels is a weighted average of the gaps in the categories:

| Gap between means | C1 | C2 | C3 | C4 | C5 | C6 | Composite |
|---|---|---|---|---|---|---|---|
| Very_high minus high | 0.13 | −1.32 | 1.58 | 0.45 | −0.72 | 0.41 | 0.29 |
| Low minus very_low | 1.28 | −0.79 | 0.85 | 0.87 | 0.80 | 2.29 | 1.01 |

Only C3 separates very_high from high by more than 1.0, so weights that reach both gaps have to rest mostly on C3 (option 2). No weights put every very_high repo above every high repo: the best ones still miss by 0.58 points.

#### Claim 2: the labels are reputation

**Confirmed.**

| Rank correlation of the label with | Value |
|---|---|
| GitHub stars | 0.75 |
| Size class in `benchmark.yaml` | 0.61 |
| ARS score | −0.24 (not significant, p = 0.16) |

- **The labels and the score pull in opposite directions.** Six of the seven tiny repos are labelled low, and the large ones medium or higher. ARS gives small repos more points (rank correlation with lines of code: −0.69). That turns the order around. Some weights do put the five means in the order of the labels (C2 23%, C4 45%, C6 32%), but only by dropping three categories, and low to very_high then lie within 0.08 points.
- **Three comments in `benchmark.yaml` are wrong.** chardet has "no type hints", but 90% of its parameters and return values are annotated. gg and prpl-server have "no tests", but ARS finds tests in both.
- **The criterion measures the choice of repos.** With go-cmp, markupsafe and p-limit as very_high, and GoHM and pdfminer as very_low, the unchanged model reaches mean gaps of 1.05 and 3.32. This does not prove the model right either, because those repos were picked for the things ARS measures.

Nobody has measured how well agents work in these repos. Without that, neither the labels nor the score can be called right.

#### Language gap

At the same size, Python scores 0.59 and TypeScript 0.52 lower than Go (linear regression on the logarithm of the lines of code, standard error 0.19 each). So the gap is not only a matter of repo size.

**Audit of C1 and C3:** I found no advantage for Python from its conventions. Flat packages do not help it: `max_dir_depth` scores 8.8 for Go, 8.5 for Python and 7.4 for TypeScript, and `file_size_avg` 7.1, 6.3 and 8.4. The bias comes from metrics that always score 10. In C1 it favours Python and TypeScript. In C3 every language has one, and Go gains the most.

| Metric | Problem | Effect |
|---|---|---|
| C1 coupling (20% of C1) | Only measured for Go. Python and TypeScript always get 10. | C1 would be 0.50 lower for Python and 0.43 for TypeScript |
| C3 `import_complexity_avg` (15% of C3) | Only measured for Go. Python and TypeScript always get 10. | C3 would be 0.46 and 0.49 lower |
| C3 `circular_deps` (25% of C3) | Always 10 for Go, because the compiler forbids package cycles. This is true and not an error. | Without it, C3 would be 0.62 lower for Go |

The gap against Python comes mostly from C4 (0.27 of 0.72 points) and C6 (0.19). One reason in C4 is a convention: Go's doc comments count as comment density and as API documentation, Python's docstrings only as API documentation.

#### Stagnation and archived repos

- **The benchmark measures the age of the pin, not of the project.** 34 of 36 pins are older than 18 months and get a penalty. GitHub shows pushes in 2026 for 31 of these 34. colly is the only repo below 3.0, and it was last pushed to in December 2026. The three without a push for two years, gg, uuid and prpl-server, score 3.69, 7.06 and 3.15. Without the penalty, colly, go-humanize and prpl-server would be Agent-Ready.
- **The target contradicts the curve.** The factor is 0.95 after two years and 0.50 after five. A repo with C5 = 8 before the penalty falls below 3.0 after almost six years.
- **Archived repos:** result and prpl-server are archived on GitHub and score 7.23 and 3.15 in C5. Git does not know about the archive flag, so ARS would need a network call for every scan. A hard penalty (C5 = 1) would take result from 8.43 to 7.78. I advise against it: the flag says nothing about how well an agent can work with the code, and an archived repo runs into the staleness penalty anyway.

### Seven inputs that are measured wrongly

Each one was corrected in a throwaway copy of ARS and all affected repos were scanned again. No weight or breakpoint changed.

| # | Error | Repos that move | Largest move | Language gap alone (now 0.72) |
|---|---|---|---|---|
| 1 | C1 coupling scores 10 for Python and TypeScript instead of "not available" | 22 | 0.21 | 0.85 |
| 2 | C3 `import_complexity_avg`: the same | 22 | 0.24 | 0.81 |
| 3 | C4 misses `README.rst`, `README.markdown`, `CHANGES.rst`, `NEWS` and `CONTRIBUTING.rst` | 6 | 0.30 | 0.64 |
| 4 | C2 misses strict mode if `tsconfig.json` has comments. C3 already reads such files. | 2 | 0.20 | 0.72 |
| 5 | C2 computes the naming of TypeScript and then drops it | 9 | 0.12 | 0.72 |
| 6 | C5 counts lock files such as `pnpm-lock.yaml` and `go.sum` in all its metrics, mostly as hotspots and as coupled files | 19 | 0.36 | 0.75 |
| 7 | C2 counts `any` as a Go type constraint (`[T any]`) as missing type safety | 1 (lo) | 0.28 | 0.74 |
| | **All seven** | **32** | **0.43** | **0.93** |

I expected the corrections to close the language gap. They widen it, because errors 1 and 2 had been hiding part of it.

The simulation of error 3 is not complete: ARS also looks for code examples only in `README.md`. go-humanize, more-itertools, python-dateutil and chardet would gain up to 0.17 points more if it found examples in their README files.

### Options for the model

| | 1. Leave the model as it is | 2. Weights fitted to the labels | 3a. Stretch to 3.0–9.5 | 3b. 70% average, 30% weakest category | 4. Correct the inputs, replace the goals |
|---|---|---|---|---|---|
| Range | 5.68–8.88 | 4.68–9.58 | 3.00–9.50 | 5.02–8.33 | 5.70–8.88 |
| Language gap | 0.72 | 0.87 | 1.45 | 0.83 | 0.93 |
| Mean very_low / low / medium / high / very_high | 6.76 / 7.77 / 7.20 / 6.95 / 7.24 | 7.64 / 8.64 / 7.24 / 6.65 / 7.66 | 5.19 / 7.25 / 6.08 / 5.58 / 6.17 | 5.76 / 6.77 / 6.47 / 6.47 / 6.37 | 6.77 / 7.81 / 7.17 / 6.87 / 7.26 |
| Very_high minus high | 0.29 | 1.01 | 0.59 | −0.10 | 0.39 |
| Low minus very_low | 1.01 | 1.00 | 2.06 | 1.01 | 1.05 |
| Tier changes, 36 repos | 0 | 12 (8 up, 4 down) | 21 (all down) | 12 (all down) | 3 (1 up, 2 down) |
| Tier changes, 12 other repos | 0 | 1 | 6 | 6 | 0 |
| Repos that lose more than 0.25 | 0 | 9 | 33 | 35 | 4 |

- **Option 2** uses C3 65%, C6 15% and 5% for each of the others. These are the weights with the largest mean gaps if no category falls below 5%.
- **Option 3a** is a straight line, so no repo overtakes another. It changes the numbers and adds no information. It also needs a cap at 1: GoHM and pdfminer would otherwise fall to 0.30 and 0.74.
- **Option 3b** moves every repo with one weak category down. nanoid falls from 7.25 to 5.38, because its tests are written in JavaScript.
- **Option 4** includes all seven corrections. Tier changes: more-itertools up, python-slugify and effect down.

**How many users would see another tier?** ARS collects no usage data, so only the share in the benchmark can be given. The 36 repos are well-known libraries picked by hand and no random sample of what users scan, so read the intervals as a minimum of uncertainty. For option 4 it is 3 of 36, or 8%, with a 95% interval from 3% to 22%. For options 2 and 3b it is 33% (20% to 50%), for option 3a 58% (42% to 73%). Users who run `--threshold` in CI can feel any drop, not only tier changes. With option 4, 16 of the 36 repos drop, four of them by more than 0.25.

### Options for `circular_deps`

13 of the 36 repos have cycles. None of these options changes a tier.

| | Count of groups (now) | Share of modules in cycles | The worse of the two |
|---|---|---|---|
| VLMEvalKit: 146 of 166 modules (88%) | 6.0 | 1.0 | 1.0 |
| rich: 53 of 127 (42%) | 6.0 | 1.0 | 1.0 |
| superjson: 6 of 12 (50%) | 6.0 | 1.0 | 1.0 |
| kysely: 68 of 316 (22%) | 4.5 | 1.4 | 1.4 |
| tqdm: 2 of 45 (4%) | 6.0 | 8.2 | 6.0 |
| fast-check: 9 of 361 (2%) | 2.5 | 9.0 | 2.5 |
| typer: 8 of 350 (2%) | 6.0 | 9.1 | 6.0 |
| date-fns: 2 of 1263 (0.2%) | 6.0 | 9.9 | 6.0 |
| VLMEvalKit, composite | 5.25 | 4.99 | 4.99 |
| Benchmark repos that move | | 12 | 8 |
| Largest moves of the composite | | fast-check +0.34; rich, superjson and ts-pattern −0.26 | rich, superjson and ts-pattern −0.26 |
| Language gap | 0.72 | 0.75 | 0.77 |

The share uses the limits of criterion 2.2.1 in `internal/mmi` (2.5% scores 9, 10% scores 6, from 22.5% it scores 1), with lines between them. I did not fit them to the benchmark. Flatter limits (5%, 15%, 30%, 50%) move the same 12 repos and leave the gap at 0.73, but they are my own invention.

### Recommendation

#### Model: option 4

1. **Keep** the weights, the composite and the tier limits.
2. **Correct the seven inputs** as bug fixes and release them together, so that scores move once.
3. **Correct the three wrong comments in `benchmark.yaml`,** and stop using the labels as a measure of quality.
4. **Replace the criteria that cannot be met:**

| Criterion in GH#77 | Replace with | Today |
|---|---|---|
| Range 3.0 to 9.5 | One known bad repo below 5.0, one clean small repo above 8.5 | pdfminer 4.57, uuid 8.88. I chose limits and repos knowing these scores, so this only guards against a step back. |
| Languages within 0.5 per label | Every metric is measured in a language or marked as not available, and the gap at the same size is at most 0.5 | Not met: 0.59 and 0.52, after the corrections 0.79 and 0.61. With a standard error of 0.19, the values of today cannot be told apart from 0.5. |
| Labels separated by 1.0 | Success of an agent on fixed tasks in about 12 of the repos, compared with their score | Not measured |
| C5 below 3.0 after two years | Test the staleness factor itself, and let the benchmark count up to a date per pin | Factor tested by unit tests, date per pin missing |

**The price:**

- GH#77 is closed without reaching its headline numbers (range, parity, separation).
- The language gap grows from 0.72 to 0.93, about where it was before the fixes. Python repos lose 0.13 points on average. Per label, the gap grows from 0.45 to 0.56 for low, from 1.12 to 1.24 for medium and from 0.75 to 1.04 for high. No label is within 0.5 any more.
- 33 golden files change, and 3 of the 36 repos change their tier.
- It stays open whether a higher score means that agents work better. Only the third new criterion can answer that, and it costs agent runs.

**Why not the others:** Option 1 keeps known errors. Option 2 fits the model to labels that measure popularity. Option 3a only redraws the scale. Option 3b separates very_high from high worse than today.

#### `circular_deps`: share of modules in cycles

It corrects both errors of the count: one huge tangle no longer looks harmless, and a few small cycles in a large repo no longer look severe. It is also the number that GH#94 wants to report.

**The price:**

- The raw value changes from a count to a percentage. It needs a new metric name, and custom scoring configs for `circular_deps` have to be adapted.
- Eight of the 13 repos with cycles score 1.0, so the metric no longer tells them apart.
- Small projects are hit hard: in a project with eight files, two that import each other are 25% and score 1.0.
- Example files dilute the share. In typer 8 of 350 modules are in the cycle, but only 15 of the 350 belong to the package itself.
- Decision 5 in GH#94 (may ARS use the table?) was open when this was written. It has been settled since 2027-01-01: ARS uses the table, so it needs no limits of its own.

#### Both together

The price is higher than that of option 4 alone:

| | Now | Option 4 | Option 4 and share in cycles |
|---|---|---|---|
| Range | 5.68–8.88 | 5.70–8.88 | 5.70–8.88 |
| Language gap | 0.72 | 0.93 | 0.97 |
| Tier changes, 36 repos (95% interval) | 0 | 3 (3% to 22%) | 4 (4% to 25%): more-itertools up; python-slugify, effect and zod down |
| Tier changes, 12 other repos | 0 | 0 | 0 |
| Repos that lose more than 0.25 | 0 | 4 | 8, at most 0.57 (httpx) |
| Mean change for Python | 0 | −0.13 | −0.17 |
| VLMEvalKit | 5.25 | 4.93 | 4.63 |

### How far these numbers can be trusted

- **36 repos with labels chosen by hand are too few to fit weights.** With shuffled labels, fitted weights still reach both gaps in about 9% of the cases. If one very_high repo is left out of the fit, the result carries over to only one of the three. grpc-go lands 0.43 points above the mean of the high repos, zustand 0.41 below and requests 1.52 below. The three very_low repos do stay below the mean of low, prpl-server by only 0.08.
- **Very_high and very_low have three repos each,** one per language. Any statement about them rests on single repos.
- **I found the seven errors in the same 36 repos** in which I measured their effect. Elsewhere the effect can differ.
- **The 12 other repos** are those named in GH#77 and GH#94: GoHM, pdfminer, go-cmp, markupsafe, p-limit, agent-readyness, beads, gastown, golangci-lint, revive, wazero and VLMEvalKit. I did not choose them, but eight of them are Go.

### Also found

- **gg can only be scanned inside the benchmark.** It has no `go.mod`, so ARS alone reports "no analyzable source files found". In the benchmark it counts as part of ARS's own module, and its directory depth of 5 is the path `benchmark/repos/go/gg/examples`. With its own `go.mod` it scores 7.12 instead of 6.94.
- **The tag `5.2.0` of chardet does not point to the release of 2023.** It points to a commit from February 2026, so the pin makes chardet look fresh. A full SHA would be safer.
- **C3 depends most on size** (rank correlation −0.80 with lines of code). `dead_exports` is an absolute number, and 16 of the 36 repos have the minimum score. For a library, exports that it does not use itself are its public API. I did not work out an option, because someone has to decide first what this metric should say about a library.

### Method

Throwaway scripts outside the repository. Options 1 to 3 use the stored category scores. Option 4 and `circular_deps` need the single metrics, so I scanned the same checkouts with a copy of ARS that prints them. Its unchanged version gives exactly the stored scores. Stars and archive flags come from the GitHub API on 2027-01-01. Correlations are Spearman rank correlations, except those between categories (Pearson).

<details>
<summary>Scores per repo (* = tier changes)</summary>

| Repo | Lang | Label | Now | Option 4 | Option 4 and share in cycles |
|---|---|---|---|---|---|
| uuid | go | medium | 8.88 | 8.88 | 8.88 |
| result | python | low | 8.43 | 8.27 | 8.27 |
| color | go | low | 8.35 | 8.35 | 8.35 |
| python-slugify | python | low | 8.03 | 7.93 * | 7.93 * |
| ms | typescript | low | 8.02 | 8.25 | 8.25 |
| go-humanize | go | low | 7.81 | 7.95 | 7.95 |
| cobra | go | high | 7.81 | 7.81 | 7.81 |
| gin | go | high | 7.75 | 7.90 | 7.90 |
| badger | go | medium | 7.70 | 7.85 | 7.85 |
| prpl-server | typescript | very_low | 7.65 | 7.64 | 7.64 |
| zustand | typescript | very_high | 7.60 | 7.89 | 7.89 |
| resty | go | medium | 7.55 | 7.56 | 7.56 |
| superjson | typescript | medium | 7.55 | 7.54 | 7.23 |
| colly | go | medium | 7.43 | 7.42 | 7.42 |
| viper | go | medium | 7.36 | 7.56 | 7.56 |
| nanoid | typescript | low | 7.25 | 7.36 | 7.36 |
| typer | python | medium | 7.17 | 6.94 | 7.13 |
| grpc-go | go | very_high | 7.12 | 7.14 | 7.14 |
| changesets | typescript | medium | 7.09 | 7.11 | 7.11 |
| requests | python | very_high | 6.99 | 6.76 | 6.76 |
| rich | python | high | 6.99 | 6.76 | 6.45 |
| ts-pattern | typescript | high | 6.95 | 7.14 | 6.83 |
| gg | go | very_low | 6.94 | 6.94 | 6.94 |
| httpx | python | high | 6.92 | 6.56 | 6.35 |
| tqdm | python | medium | 6.90 | 6.86 | 7.00 |
| click | python | high | 6.85 | 6.74 | 6.52 |
| date-fns | typescript | high | 6.82 | 6.85 | 7.10 |
| lo | go | high | 6.80 | 7.10 | 7.10 |
| fast-check | typescript | medium | 6.69 | 6.58 | 6.99 |
| kysely | typescript | high | 6.55 | 6.31 | 6.12 |
| pydantic | python | high | 6.53 | 6.18 | 6.09 |
| python-dateutil | python | low | 6.51 | 6.56 | 6.56 |
| zod | typescript | high | 6.49 | 6.21 | 5.99 * |
| effect | typescript | medium | 6.13 | 5.70 * | 5.70 * |
| more-itertools | python | medium | 5.92 | 6.06 * | 6.06 * |
| chardet | python | very_low | 5.68 | 5.71 | 5.71 |

</details>

---

## v5 Findings: 2027-01-02 (After the Corrections)

**Context:** Option 4 of v4 and the share of modules in cycles are merged (#111 to #121). Weights, composite and tier limits are unchanged. This section has the result and checks the new criteria of GH#77.

**Data:** the golden files on `main` at `2c10ad9`, compared with v4. pdfminer is a guard that was picked because it is bad, so it is in none of the means here.

### Short answer

- **Of the four new criteria, two are met, one is half met and one is not measured.**
- **The languages are still too far apart.** At the same size, Python scores 0.77 and TypeScript 0.60 below Go. The goal is 0.5.
- **Nobody has measured yet if a higher score means that agents work better.** Only an experiment with agents can show that.

### What was corrected

The seven errors of v4, and more that turned up on the way:

| Error | PR |
|---|---|
| Coupling (C1) and import complexity (C3) scored 10 for Python and TypeScript without being measured | #111 |
| Lock files counted in C5 | #112, #119 |
| Strict mode missed in a `tsconfig.json` with comments; `any` as a Go constraint counted as missing type safety | #113 |
| Cycles counted in groups, not as the share of modules | #115 |
| Names in TypeScript not counted in C2 | #116 |
| README, changelog and contributing guide found only as Markdown | #117 |
| Duplicates compared by the kind of statement, so normal code counted as a copy | #118 (Go), #121 (Python, TypeScript) |
| Go source files counted as tests | #121 |
| Averages over several languages depended on their order | #121 |

### New criteria

| # | Criterion | Now | Status |
|---|---|---|---|
| 1 | A known bad repo stays at 5.0 or below, a clean small one at 8.5 or above | pdfminer 4.38, uuid 8.75. The benchmark fails if one of them leaves its range. Both were picked with their scores known, so this only guards against a step back. | Met |
| 2a | Every metric is measured in a language or marked as not available | No metric scores 10 without being measured. Two are always 10 for Go, because its compiler forbids import cycles and checks all types. Both are true. | Met |
| 2b | At the same size, the languages are at most 0.5 apart | Python 0.77 and TypeScript 0.60 below Go, standard error 0.22 each. Python and TypeScript are 0.17 apart. | Not met |
| 3 | In about 12 repos, agents succeed more often at fixed tasks if the score is higher | | Not measured |
| 4 | The staleness factor is tested by itself, and the benchmark counts up to a date per pin | Unit tests in `internal/scoring`, `reference_date` per repo in `benchmark.yaml` | Met |

With a standard error of 0.22, neither gap can be told apart from 0.5.

### A date per pin

The benchmark counted the age of every repo up to 2027-01-01, so it punished old pins of active projects. Now it counts up to the day of the pinned commit. Four projects had no push on GitHub for two years and keep 2027-01-01: gg, uuid, prpl-server and pdfminer.

This changes the benchmark only. A scan by a user still counts up to today. 31 repos rise, colly the most (7.20 to 7.79).

### Where the model stands

| | v4 | All corrections | And a date per pin |
|---|---|---|---|
| Lowest score | 5.68 (chardet) | 5.86 (chardet) | 5.86 (chardet) |
| Highest score | 8.88 (uuid) | 8.75 (uuid) | 8.75 (uuid) |
| Repos from 6.0 to 8.0 | 29 of 36 | 27 of 36 | 27 of 36 |
| Mean Go / Python / TypeScript | 7.63 / 6.90 / 7.07 | 7.69 / 6.81 / 7.12 | 7.82 / 6.90 / 7.16 |
| Language gap of the means | 0.73 | 0.88 | 0.92 |
| Gap to Go at the same size, Python / TypeScript | 0.59 / 0.51 | 0.73 / 0.51 | 0.77 / 0.60 |
| Agent-Ready / Assisted / Limited | 5 / 29 / 2 | 6 / 27 / 3 | 7 / 27 / 2 |

**Only "All corrections" shows what users see**, because the last column changes the benchmark and not the model. Against v4, 17 repos rise and 19 drop, by at most 0.62 (fast-check) and 0.50 (zod). Six change their tier: gin, go-humanize and more-itertools up; python-slugify, effect and zod down.

### Where the gap comes from

Part of the gap between the means, in points of the composite. A minus means that the language is ahead of Go.

| | C1 | C2 | C3 | C4 | C5 | C6 | Sum |
|---|---|---|---|---|---|---|---|
| Python | 0.30 | 0.15 | 0.34 | 0.17 | −0.06 | 0.03 | 0.92 |
| TypeScript | −0.05 | 0.07 | 0.32 | 0.21 | 0.11 | −0.01 | 0.66 |

C3 is the largest part in both languages. One reason is known: without `modules_in_cycles_pct`, C3 would be 0.61 lower for Go, 0.11 higher for Python and 0.17 higher for TypeScript. C6 no longer adds to the gap, now that Go source files do not count as tests.

It is open if the rest is a bias of ARS or if the chosen Go repos are better. The experiment of criterion 3 would show that too.

### Known limits

- Generated and copied files count like written code, for example `deno/lib/` in zod and the sample outputs of mypy in pydantic.
- Tests in JavaScript are not read, so nanoid looks like a repo without tests.
- `coverage_percent` takes the first report that it finds for all languages. No benchmark repo has one.
- A clone with `--depth=1` has only one commit, so its age is that of HEAD, even if HEAD changes only lock files.

### Method

As in v4. The size is the number of lines in the source files without tests. With the scores of v4, this gives 0.59 and 0.51, where v4 has 0.59 and 0.52.

<details>
<summary>Scores per repo (* = another tier than in v4)</summary>

| Repo | Lang | v4 | All corrections | And a date per pin |
|---|---|---|---|---|
| uuid | go | 8.88 | 8.75 | 8.75 |
| result | python | 8.43 | 8.43 | 8.59 |
| go-humanize | go | 7.81 | 8.14 * | 8.51 * |
| ms | typescript | 8.02 | 8.48 | 8.48 |
| gin | go | 7.75 | 8.03 * | 8.21 * |
| color | go | 8.35 | 8.08 | 8.19 |
| python-slugify | python | 8.03 | 7.93 * | 8.10 |
| zustand | typescript | 7.60 | 7.89 | 7.99 |
| cobra | go | 7.81 | 7.96 | 7.98 |
| badger | go | 7.70 | 7.77 | 7.79 |
| colly | go | 7.43 | 7.20 | 7.79 |
| resty | go | 7.55 | 7.65 | 7.68 |
| prpl-server | typescript | 7.65 | 7.64 | 7.64 |
| viper | go | 7.36 | 7.58 | 7.61 |
| nanoid | typescript | 7.25 | 7.36 | 7.38 |
| fast-check | typescript | 6.69 | 7.31 | 7.35 |
| grpc-go | go | 7.12 | 7.21 | 7.34 |
| superjson | typescript | 7.55 | 7.23 | 7.30 |
| tqdm | python | 6.90 | 7.18 | 7.25 |
| date-fns | typescript | 6.82 | 7.17 | 7.25 |
| changesets | typescript | 7.09 | 7.19 | 7.21 |
| lo | go | 6.80 | 7.18 | 7.21 |
| typer | python | 7.17 | 7.16 | 7.19 |
| requests | python | 7.00 | 6.85 | 7.02 |
| ts-pattern | typescript | 6.95 | 6.93 | 6.97 |
| gg | go | 6.94 | 6.73 | 6.73 |
| click | python | 6.90 | 6.64 | 6.71 |
| rich | python | 6.99 | 6.56 | 6.63 |
| httpx | python | 6.92 | 6.49 | 6.54 |
| python-dateutil | python | 6.30 | 6.21 | 6.40 |
| kysely | typescript | 6.55 | 6.35 | 6.40 |
| pydantic | python | 6.53 | 6.23 | 6.27 |
| more-itertools | python | 5.92 | 6.15 * | 6.19 * |
| zod | typescript | 6.49 | 5.99 * | 6.00 |
| effect | typescript | 6.13 | 5.94 * | 5.96 * |
| chardet | python | 5.68 | 5.86 | 5.86 |

pdfminer, the lower guard, has 4.38.

</details>
