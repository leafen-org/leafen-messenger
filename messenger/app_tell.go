package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"leafen.org/leafen/leafen-messenger/messenger/guard"
	"leafen.org/leafen/leafen-messenger/messenger/realtime"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// What one app alone is told — a conversation with it begun, the links of its
// own in a message, its home opened —, in its turn among all it hears.

// toOne is what one app alone is told, as it is sent it, written down among
// the events the apps hear.
type toOne struct {
	Installation string          `json:"_to"`
	EventID      string          `json:"event_id"`
	Payload      json.RawMessage `json:"payload"`
}

// toldAlone is something written down for the apps that is one's alone, and
// whether it is: no event says to whom it goes.
func toldAlone(job string) (toOne, bool) {
	told := toOne{}
	is := strings.HasPrefix(job, `{"_to":`) && json.Unmarshal([]byte(job), &told) == nil
	return told, is
}

// tell has an app told an event, over its connection or else at its address,
// in its turn: after whatever the apps heard of before it, and before what they
// hear of next (spreadKept).
func (apps *apps) tell(ctx context.Context, one heardBy, event realtime.Event, whose string, bot bool) {
	data := apps.web.service.Data()
	if data == nil {
		return
	}
	delivery, ok := apps.delivery(ctx, one, event, whose, bot)
	if !ok {
		return
	}
	if event["bot_access_token"] == nil {
		apps.web.outbox.put(appsHear, toOne{delivery.Installation, delivery.EventID, delivery.Payload})
		return
	}
	// What gives the app a token, for a step to run, waits for it sealed, and
	// in no turn: it is of no conversation.
	sealed, err := data.Seal(string(delivery.Payload))
	if err != nil {
		guard.Failed("app told with a token", err)
		return
	}
	delivery.Sealed = sealed
	if data.Write(ctx, func(writer *store.Writer) error { return writer.QueueDelivery(delivery) }) != nil {
		return
	}
	apps.wakeDelivery()
}

// tellApp tells one app something of its own, where it hears of such, in its
// turn (tell).
func (w *web) tellApp(ctx context.Context, installation store.Installation, event realtime.Event) {
	one, found := w.apps.installation(ctx, installation)
	kind, _ := event["type"].(string)
	if asBot, _ := one.manifest.Hears(kind); !found || !asBot {
		return
	}
	event["event_ts"] = store.TS(w.now().UnixMicro())
	w.apps.tell(ctx, one, event, one.bot.ID, true)
}

// installation is one that stands, as its events are told it.
func (apps *apps) installation(ctx context.Context, installation store.Installation) (heardBy, bool) {
	installed, err := apps.installed(ctx)
	at := slices.IndexFunc(installed, func(one heardBy) bool { return one.installation.ID == installation.ID })
	if err != nil || at < 0 {
		return heardBy{}, false
	}
	return installed[at], true
}

// lastWords tells an app that goes something later, by what it is now, this
// once: nothing of it waits in the file, which the app has left by then. Each
// goes once the one before it was answered.
func (w *web) lastWords(ctx context.Context, installation store.Installation) func(...realtime.Event) {
	one, found := w.apps.installation(ctx, installation)
	return func(events ...realtime.Event) {
		told := []store.Delivery{}
		for _, event := range events {
			kind, _ := event["type"].(string)
			if asBot, _ := one.manifest.Hears(kind); !found || !asBot {
				continue
			}
			event["event_ts"] = store.TS(w.now().UnixMicro())
			if payload, err := one.payload(w, event, newSecret("Ev", 6), one.bot.ID, true, w.now(), w.origin()); err == nil {
				told = append(told, store.Delivery{Payload: payload})
			}
		}
		if len(told) == 0 {
			return
		}
		guard.Go("app event pushed", func() {
			for _, delivery := range told {
				w.apps.push(context.WithoutCancel(ctx), one, delivery)
			}
		})
	}
}
