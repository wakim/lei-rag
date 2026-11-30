package rag

import "sort"

const (
	MatchVector  = "vector"
	MatchFTS     = "fts"
	MatchBoth    = "both"
	MatchArticle = "article"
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
// score. Match distinguishes that zero from a real vector score (MatchFTS and
// MatchArticle). The inputs are not modified.
//
// RRF favors chunks present in both lists, so a unique top vector hit can fall
// outside topK. The best vector candidate is therefore guaranteed a slot: if it
// is not already in the fused topK, it replaces the last item. This preserves
// the strongest semantic hit for the answer and the not-found guard without
// changing TOP_K.
func MergeRRF(vector, fts []Result, k int, topK int) []Result {
	if k <= 0 || topK <= 0 {
		return nil
	}

	byID := make(map[int64]*rankedResult, len(vector)+len(fts))
	ordered := make([]*rankedResult, 0, len(vector)+len(fts))
	var topVector *rankedResult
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
		if topVector == nil {
			topVector = entry
		}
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
	if topVector != nil {
		found := false
		for _, entry := range ordered {
			if entry == topVector {
				found = true
				break
			}
		}
		if !found && len(ordered) > 0 {
			// Keep the best semantic hit even if fusion ranked it below topK.
			ordered[len(ordered)-1] = topVector
		}
	}

	merged := make([]Result, len(ordered))
	for i, entry := range ordered {
		merged[i] = entry.result
	}
	return merged
}
