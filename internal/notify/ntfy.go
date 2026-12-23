package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ntfyMessageLimit is ntfy's message size in bytes; a longer one arrives as a
// text file.
const ntfyMessageLimit = 4096

// ntfyTopicRe is ntfy's own topic rule.
var ntfyTopicRe = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)

// Ntfy publishes events to one topic on ntfy.sh or a self-hosted server.
type Ntfy struct {
	// URL is the topic's address, like https://ntfy.sh/my-topic.
	URL string
	// Token is an access token for a protected topic. Empty sends none.
	Token  string
	Filter *VerbosityFilter
	HTTP   *http.Client
}

// NewNtfy publishes to topicURL. transport is the outbound proxy's, or nil.
func NewNtfy(topicURL, token string, filter *VerbosityFilter, transport *http.Transport) *Ntfy {
	return &Ntfy{URL: topicURL, Token: token, Filter: filter, HTTP: newPostClient(topicURL, transport)}
}

// ParseNtfyURL splits a topic address into the server root and the topic. ok
// is false when raw is not one. ntfy only runs at a domain's root, so the
// path is the topic alone.
func ParseNtfyURL(raw string) (server, topic string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	topic = strings.Trim(u.Path, "/")
	if !ntfyTopicRe.MatchString(topic) {
		return "", "", false
	}
	return u.Scheme + "://" + u.Host + "/", topic, true
}

// ntfyMessage is ntfy's publish-as-JSON body. JSON carries any script in the
// title, which a header would not.
type ntfyMessage struct {
	Topic    string   `json:"topic"`
	Title    string   `json:"title"`
	Message  string   `json:"message"`
	Tags     []string `json:"tags,omitempty"`
	Priority int      `json:"priority,omitempty"`
	Click    string   `json:"click,omitempty"`
	Icon     string   `json:"icon,omitempty"`
}

func (n *Ntfy) Notify(ctx context.Context, event Event, fields map[string]any) error {
	if !n.Filter.allows(event) {
		return nil
	}
	server, topic, ok := ParseNtfyURL(n.URL)
	if !ok {
		return errors.New("invalid topic URL")
	}
	title, body := plainText(event, fields)
	m := ntfyMessage{
		Topic: topic, Title: title, Message: cutBytes(body, ntfyMessageLimit),
		Tags: ntfyTags(event), Click: eventLink(fields),
	}
	if IsAlert(event) {
		m.Priority = 4
	}
	if img, _ := fields["image"].(string); validImageURL(img) {
		m.Icon = img
	}
	status, ok, err := postJSON(ctx, n.HTTP, server, n.Token, m)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("server answered %s", status)
	}
	return nil
}

// Enabled reports whether the filter lets event through.
func (n *Ntfy) Enabled(_ context.Context, event Event) bool { return n.Filter.allows(event) }

// ntfyTags are the emoji short codes ntfy puts before the title.
func ntfyTags(event Event) []string {
	switch event {
	case EventClaim, EventTest:
		return []string{"white_check_mark"}
	case EventProgress:
		return []string{"hourglass_flowing_sand"}
	case EventSummary:
		return []string{"bar_chart"}
	case EventRewardCode:
		return []string{"gift"}
	}
	if IsAlert(event) {
		return []string{"warning"}
	}
	return nil
}

// cutBytes shortens s to at most limit bytes, on a line end when there is
// one, else between characters.
func cutBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	const more = "\n…"
	end := limit - len(more)
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	s = s[:end]
	if i := strings.LastIndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	return s + more
}
