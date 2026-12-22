package platform

import "slices"

// StreamLanguages are the stream languages both Twitch and Kick accept as a
// directory filter, as lowercase ISO 639-1 codes. An unknown code fails the
// whole Twitch request.
var StreamLanguages = []string{
	"ar", "bg", "ca", "cs", "da", "de", "el", "en", "es", "fi", "fr", "hi", "hu", "id", "it", "ja",
	"ko", "ms", "nl", "no", "pl", "pt", "ro", "ru", "sk", "sv", "th", "tl", "tr", "uk", "vi", "zh",
}

// MaxStreamLanguages caps the preferred languages, since each one costs a
// directory request per channel pick.
const MaxStreamLanguages = 3

// ValidStreamLanguages reports whether langs is a usable preference: known
// codes, no repeats, at most MaxStreamLanguages.
func ValidStreamLanguages(langs []string) bool {
	if len(langs) > MaxStreamLanguages {
		return false
	}
	for i, l := range langs {
		if !slices.Contains(StreamLanguages, l) || slices.Contains(langs[:i], l) {
			return false
		}
	}
	return true
}

// LanguageRank is lang's place in langs, or len(langs) when it is not there.
func LanguageRank(langs []string, lang string) int {
	if i := slices.Index(langs, lang); i >= 0 {
		return i
	}
	return len(langs)
}
