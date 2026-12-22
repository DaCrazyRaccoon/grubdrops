package runner

import (
	"context"
	"slices"
	"sort"

	"github.com/grubdrops/grubdrops/internal/platform"
)

// eligible lists the live channels camp can be watched on, looking further
// for the preferred ones. That costs extra requests, so only a pick uses it;
// live checks ask the backend without preferences.
func (r *Runner) eligible(ctx context.Context, camp platform.Campaign) ([]platform.Stream, error) {
	sess := r.cfg.Session
	sess.StreamLanguages = r.streamLanguages()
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

// preferred reports whether s was moved up by a preference.
func preferred(s platform.Stream, langs []string) bool {
	return s.Followed || slices.Contains(langs, s.Language)
}

// stillLive looks up a watched channel that left the eligible list. A small
// channel picked by preference can fall out of the busiest ones, or the
// setting can change, while it streams on. A failed lookup keeps the watch.
func (r *Runner) stillLive(ctx context.Context, camp platform.Campaign, s *platform.Stream) bool {
	if s == nil || (s.Language == "" && !s.Followed) || r.cfg.ForceLookup == nil {
		return false
	}
	cur, live, err := r.cfg.ForceLookup(ctx, s.Channel)
	return err != nil || (live && sameGame(camp, cur))
}
