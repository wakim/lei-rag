package rag

import (
	"context"
	"fmt"

	"leirag/internal/store"
)

// MatchNeighbor marks a chunk added because its article is adjacent to a
// retrieved article (task 9.6). Like FTS-only and direct hits, it has no
// vector score and keeps zero.
const MatchNeighbor = "neighbor"

// NeighborConfig controls the optional neighbor expansion. Radius is how many
// articles before and after an anchor are read (0 disables the stage); Anchors
// is how many of the top results are expanded; Max caps the chunks added in
// total, on top of TopK.
type NeighborConfig struct {
	Radius  int
	Anchors int
	Max     int
}

// Enabled reports whether the stage adds anything.
func (c NeighborConfig) Enabled() bool {
	return c.Radius > 0 && c.Anchors > 0 && c.Max > 0
}

func (c NeighborConfig) validate() error {
	if c.Radius < 0 || c.Anchors < 0 || c.Max < 0 {
		return fmt.Errorf("neighbor settings must not be negative: %+v", c)
	}
	return nil
}

// expandNeighbors appends, after the ranked list, the chunks of articles
// adjacent to the first Anchors results. A neighbor must share its anchor's
// hierarchy path, so expansion never crosses a chapter or section boundary
// (nor the CF's ADCT boundary). Neighbors go after the ranked results so rank
// metrics are unchanged; they are separate results so the answer may cite them
// and the citation post-check accepts them.
func (r *Retriever) expandNeighbors(ctx context.Context, results []Result, cfg NeighborConfig) ([]Result, error) {
	if !cfg.Enabled() || len(results) == 0 {
		return results, nil
	}
	seen := make(map[int64]struct{}, len(results))
	for _, result := range results {
		seen[result.ID] = struct{}{}
	}
	expanded := results
	added := 0
	for i := 0; i < len(results) && i < cfg.Anchors && added < cfg.Max; i++ {
		anchor := results[i]
		if anchor.LawID == 0 {
			continue
		}
		rows, err := r.queries.GetNeighbors(ctx, store.GetNeighborsParams{
			LawID:     anchor.LawID,
			Ordinal:   anchor.Ordinal,
			Ordinal_2: int32(cfg.Radius),
		})
		if err != nil {
			return nil, fmt.Errorf("buscar vizinhos de %s/%s: %w", anchor.LawSlug, anchor.Article, err)
		}
		for _, row := range rows {
			if added >= cfg.Max {
				break
			}
			if row.Path != anchor.Path {
				continue
			}
			if _, duplicate := seen[row.ID]; duplicate {
				continue
			}
			seen[row.ID] = struct{}{}
			expanded = append(expanded, Result{
				ID:           row.ID,
				LawID:        anchor.LawID,
				LawSlug:      anchor.LawSlug,
				LawShortName: anchor.LawShortName,
				Article:      row.Article,
				Ordinal:      row.Ordinal,
				Part:         row.Part,
				Path:         row.Path,
				Score:        0,
				Content:      row.Content,
				URL:          anchor.URL,
				Match:        MatchNeighbor,
			})
			added++
		}
	}
	return expanded, nil
}
