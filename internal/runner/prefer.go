package runner

import (
	"context"
	"sort"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// eligible lists the live channels camp can be watched on, looking further
// for channels in langs and ones the account follows. The pick and the live
// check both use it, so a channel found through a preference stays until it
// leaves that listing.
func (r *Runner) eligible(ctx context.Context, camp platform.Campaign, langs []string) ([]platform.Stream, error) {
	sess := r.cfg.Session
	sess.StreamLanguages = langs
	sess.PreferFollowed = r.cfg.PreferFollowed != nil && r.cfg.PreferFollowed()
	return r.cfg.Backend.ListEligibleChannels(ctx, sess, camp)
}

// streamLanguages are the preferred stream languages, first choice first.
func (r *Runner) streamLanguages() []string {
	if r.cfg.StreamLanguages == nil {
		return nil
	}
	return r.cfg.StreamLanguages()
}

// sortByPreference orders streams: followed channels, then preferred
// languages, then viewers. A preference never drops a channel.
func sortByPreference(streams []platform.Stream, langs []string) {
	sort.SliceStable(streams, func(i, j int) bool {
		a, b := streams[i], streams[j]
		if a.Followed != b.Followed {
			return a.Followed
		}
		if x, y := platform.LanguageRank(langs, a.Language), platform.LanguageRank(langs, b.Language); x != y {
			return x < y
		}
		return a.ViewerCount > b.ViewerCount
	})
}
