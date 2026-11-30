package rag

import "sort"

const (
	MatchVector = "vector"
	MatchFTS    = "fts"
	MatchBoth   = "both"
)

type rankedResult struct {
	result  Result
	score   float64
	ftsRank int
}

// MergeRRF fuses vector and full-text rankings with reciprocal rank fusion.
// Each input is already in rank order and a chunk contributes at most once per
// ranking. Fused scores determine ordering only: Result.Score remains the
// vector cosine score, and an FTS-only chunk keeps zero because it has no vector
// score. Match distinguishes that zero from a real vector score. The inputs are
// not modified.
func MergeRRF(vector, fts []Result, k int, topK int) []Result {
	if k <= 0 || topK <= 0 {
		return nil
	}

	byID := make(map[int64]*rankedResult, len(vector)+len(fts))
	ordered := make([]*rankedResult, 0, len(vector)+len(fts))
	for rank, result := range vector {
		if _, exists := byID[result.ID]; exists {
			continue
		}
		result.Match = MatchVector
		entry := &rankedResult{
			result: result,
			score:  1 / (float64(k) + float64(rank+1)),
		}
		byID[result.ID] = entry
		ordered = append(ordered, entry)
	}

	for rank, result := range fts {
		contribution := 1 / (float64(k) + float64(rank+1))
		if entry, exists := byID[result.ID]; exists {
			if entry.ftsRank != 0 {
				continue
			}
			entry.ftsRank = rank + 1
			entry.score += contribution
			entry.result.Match = MatchBoth
			continue
		}
		result.Match = MatchFTS
		result.Score = 0
		entry := &rankedResult{
			result:  result,
			score:   contribution,
			ftsRank: rank + 1,
		}
		byID[result.ID] = entry
		ordered = append(ordered, entry)
	}

	// Stable sorting makes equal fused scores deterministic: vector rank order
	// wins ties, followed by the order in which FTS-only chunks were appended.
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].score > ordered[j].score
	})
	if len(ordered) > topK {
		ordered = ordered[:topK]
	}

	merged := make([]Result, len(ordered))
	for i, entry := range ordered {
		merged[i] = entry.result
	}
	return merged
}
