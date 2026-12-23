package notify

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Webhook posts each event as JSON to a URL of the user's choice, for tools
// like Home Assistant, n8n or Node-RED.
type Webhook struct {
	URL    string
	Filter *VerbosityFilter
	HTTP   *http.Client
}

// WebhookPayload is the JSON body. Fields are only ever added to it.
type WebhookPayload struct {
	// Event is claim, progress, auth, error, canary, summary, reward_code or
	// test.
	Event Event `json:"event"`
	// Alert is true for a problem to act on.
	Alert bool `json:"alert"`
	// Title and Message are the event as ready-to-show text.
	Title   string    `json:"title"`
	Message string    `json:"message"`
	Time    time.Time `json:"time"`
	// Data holds the event's own fields, such as game, drop and cur_min.
	Data map[string]any `json:"data"`
}

// NewWebhook posts to url. transport is the outbound proxy's, or nil.
func NewWebhook(url string, filter *VerbosityFilter, transport *http.Transport) *Webhook {
	return &Webhook{URL: url, Filter: filter, HTTP: newPostClient(url, transport)}
}

func (w *Webhook) Notify(ctx context.Context, event Event, fields map[string]any) error {
	if !w.Filter.allows(event) {
		return nil
	}
	title, msg := plainText(event, fields)
	data := make(map[string]any, len(fields))
	for k, v := range fields {
		switch v := v.(type) {
		case *SummaryReport:
			data[k] = webhookReport(v)
		case error:
			data[k] = v.Error() // an error marshals to {}
		default:
			data[k] = v
		}
	}
	status, ok, err := postJSON(ctx, w.HTTP, w.URL, "", WebhookPayload{
		Event: event, Alert: IsAlert(event), Title: title, Message: msg,
		Time: time.Now().UTC().Truncate(time.Second), Data: data,
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("server answered %s", status)
	}
	return nil
}

// Enabled reports whether the filter lets event through.
func (w *Webhook) Enabled(_ context.Context, event Event) bool { return w.Filter.allows(event) }

// webhookReport is a daily summary in the payload's snake_case.
func webhookReport(r *SummaryReport) map[string]any {
	if r == nil {
		return nil
	}
	accounts := make([]map[string]any, 0, len(r.Accounts))
	for _, a := range r.Accounts {
		accounts = append(accounts, map[string]any{"account": a.Label, "platform": a.Platform, "minutes": a.Minutes})
	}
	drops := make([]map[string]any, 0, len(r.Drops))
	for _, d := range r.Drops {
		drops = append(drops, map[string]any{"game": d.Game, "drop": d.Drop, "platform": d.Platform, "account": d.Account})
	}
	return map[string]any{
		"day": r.Day.Format("2006-01-02"), "minutes": r.Minutes, "accounts": accounts, "drops": drops,
	}
}
