package messenger

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"leafen.org/leafen/leafen-messenger/messenger/canvasdoc"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// What an app installed on the server writes in the messenger, as a person
// who let it, has nothing read from an address outside that the administrator
// didn't let the app reach: what it wrote into the address would leave with
// it, and an app that may send nothing out would have a way out. A link stays
// a link, with no preview read of it (keepsLinks), nor its site's icon where it
// stands at a conversation's top (leavesIcon); a picture at an address
// outside — in a block or a card, in a canvas, in a workflow's canvas — is
// refused, with why, unless the app may go there itself
// (account.Checks.AppPictures). What a person writes, and an app of the
// messenger's own (a bot, a webhook), is held to none of this: an
// administrator let that one in by its own rules.

// fromInstalledApp says whether an app installed on the server makes a call.
func fromInstalledApp(call *slackapi.Call) bool { return call.Person.App.ID != "" }

// keepsLinks says whether a message's links stay as they are: asked so
// (unfurl_links false), or by an app installed on the server.
func keepsLinks(call *slackapi.Call) bool {
	return fromInstalledApp(call) || call.Args["unfurl_links"] != nil && !flag(call, "unfurl_links")
}

// maySend refuses a call of an installed app's for the pictures what it
// writes would show from outside, where it may not have one of them read.
func (w *web) maySend(ctx context.Context, api *slackapi.API, call *slackapi.Call) error {
	places, outside := canvasdoc.Places{}, []string{}
	if origin, err := api.Origin(call); err == nil {
		places = placesOf(origin)
	}
	for _, address := range picturesOf(call.Args, places) {
		if from := w.pictureFrom(ctx, address); from != "" && !slices.Contains(outside, from) {
			outside = append(outside, from)
		}
	}
	if len(outside) > 0 && call.Method == canvasesEditMethod {
		// One in the canvas already goes nowhere it doesn't: an app may write back what it read there.
		had := picturesThere(ctx, api, call, places)
		outside = slices.DeleteFunc(outside, func(address string) bool { return slices.Contains(had, address) })
	}
	if len(outside) == 0 {
		return nil
	}
	why, err := w.outsideClosedTo(ctx, call, outside)
	if err != nil || why == "" {
		return err
	}
	return &slackapi.Error{Code: "picture_outside", Messages: []string{"[ERROR] " + why +
		" Upload the picture (files.getUploadURLExternal) and name it by slack_file, or have the app's manifest ask for the address."}}
}

// outsideClosedTo is why the app that makes a call may have none of these
// addresses outside read, "" where it may.
func (w *web) outsideClosedTo(ctx context.Context, call *slackapi.Call, outside []string) (string, error) {
	if w.checks.AppPictures == nil {
		return "The server lets no app go outside.", nil
	}
	return w.checks.AppPictures(ctx, call.Person, outside)
}

// leavesIcon says whether the icon of the site a link leads to is left unread,
// the link put at a conversation's top by an installed app that may not go
// there itself: whoever opened the conversation had it read, and what the app
// wrote into the address left with it.
func (w *web) leavesIcon(ctx context.Context, call *slackapi.Call, link string) (bool, error) {
	if !fromInstalledApp(call) {
		return false, nil
	}
	from := w.pictureFrom(ctx, link)
	if from == "" {
		return false, nil
	}
	why, err := w.outsideClosedTo(ctx, call, []string{from})
	return why != "", err
}

// asBrowsersRead is an address as a browser reads it: without what it passes
// over around it, or line breaks and tabs in it, a slash that leans the other
// way as any.
func asBrowsersRead(address string) string {
	return strings.Map(func(one rune) rune {
		switch one {
		case '\t', '\n', '\r':
			return -1
		case '\\':
			return '/'
		}
		return one
	}, strings.TrimFunc(address, func(one rune) bool { return unicode.In(one, unicode.Space, unicode.C) }))
}

// pictureFrom is the address outside a picture is read from, "" for one that
// stands on this server, or nowhere.
func (w *web) pictureFrom(ctx context.Context, address string) string {
	address = asBrowsersRead(itsOwnSite(asBrowsersRead(address)))
	start := strings.ToLower(address)
	if !strings.HasPrefix(start, "http:") && !strings.HasPrefix(start, "https:") && !strings.HasPrefix(start, "//") {
		return ""
	}
	if _, ours := w.service.serviceLinks().Here(ctx, address); ours {
		return ""
	}
	return address
}

// picturesThere are those the canvas a call edits shows already, none where
// it can't be read.
func picturesThere(ctx context.Context, api *slackapi.API, call *slackapi.Call, places canvasdoc.Places) []string {
	answer, err := api.Again(ctx, canvasesGetContentMethod, call, map[string]any{"canvas_id": arg(call, "canvas_id")})
	if err != nil {
		return nil
	}
	return picturesOf(map[string]any{"document_content": answer["document_content"]}, places)
}

// guardPictures puts maySend in front of every method an installed app may
// change something by, before one kept on another server is asked there.
func (w *web) guardPictures(api *slackapi.API) {
	for name := range appsMay {
		if reads, there := api.Effect(name); reads || !there {
			continue
		}
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			if !fromInstalledApp(call) {
				return nil, false, nil
			}
			err := w.maySend(ctx, api, call)
			return nil, err != nil, err
		})
	}
}

// pictureNames are the fields blocks and cards name a picture's address by
// (messenger-web/src/kit/Blocks.tsx and MessageKit.tsx draw them).
var pictureNames = []string{"image_url", "thumbnail_url", "thumb_url", "author_icon", "footer_icon", "icon_url"}

// justSaid are the arguments that are only what they say: a message may say
// how a block is written. What an app keeps in metadata isn't shown.
var justSaid = []string{"text", "markdown_text", "metadata"}

// picturesOf are the addresses of the pictures a call's arguments show.
func picturesOf(args map[string]any, places canvasdoc.Places) []string {
	shown := []string{}
	for name, value := range args {
		if slices.Contains(justSaid, name) {
			continue
		}
		written, text := value.(string)
		if !text {
			raw, err := json.Marshal(value)
			if err != nil {
				continue
			}
			written = string(raw)
		}
		// Given as JSON or as what it reads as, an argument is the same.
		var given any
		if written = strings.TrimSpace(written); !strings.HasPrefix(written, "[") && !strings.HasPrefix(written, "{") || json.Unmarshal([]byte(written), &given) != nil {
			continue
		}
		if shown = picturesIn(given, places, shown); name == "document_content" {
			shown = append(shown, picturesInCanvas(given, places)...)
		} else if name == "definition" {
			shown = append(shown, picturesOfWorkflow(written, places)...)
		}
	}
	return shown
}

func picturesIn(value any, places canvasdoc.Places, shown []string) []string {
	switch one := value.(type) {
	case []any:
		for _, inner := range one {
			shown = picturesIn(inner, places, shown)
		}
	case map[string]any:
		for name, inner := range one {
			// A name in other letters is read as the same where it is read as Go reads one.
			named := func(as string) bool { return strings.EqualFold(as, name) }
			if address, _ := inner.(string); address != "" && slices.ContainsFunc(pictureNames, named) {
				shown = append(shown, address)
			}
			file, _ := inner.(map[string]any)
			for part, address := range file {
				// A file of the messenger's may be named by its address.
				if address, _ := address.(string); address != "" && named("slack_file") && strings.EqualFold(part, "url") {
					shown = append(shown, address)
				}
			}
			if named("document_content") {
				shown = append(shown, picturesInCanvas(inner, places)...)
			}
			shown = picturesIn(inner, places, shown)
		}
	}
	return shown
}

// picturesInCanvas are those a canvas's words show ({"type": "markdown", "markdown": …}).
func picturesInCanvas(given any, places canvasdoc.Places) []string {
	content, _ := given.(map[string]any)
	written, _ := content["markdown"].(string)
	blocks, err := canvasdoc.FromMarkdown(written, places)
	if err != nil {
		return nil // the method refuses it
	}
	return canvasdoc.Pictures(blocks)
}

// picturesOfWorkflow are those the canvases a workflow writes would show.
func picturesOfWorkflow(written string, places canvasdoc.Places) []string {
	shown, definition := []string{}, workflowdoc.Definition{}
	if json.Unmarshal([]byte(written), &definition) != nil {
		return nil // the method refuses it
	}
	definition.Walk(func(step workflowdoc.Step, _ []workflowdoc.Step) {
		if content := step.Word("content"); content != "" {
			shown = append(shown, picturesInCanvas(map[string]any{"markdown": content}, places)...)
		}
	})
	return shown
}

// canvasWords is what a step writes in a canvas, as Markdown. Where an
// installed app or an agent set the run going, what it gave the run may stand in an
// address: a picture outside that the workflow doesn't name as it is written
// is a link there, as the links of its messages stay links. Of a workflow that
// came in, so is each it isn't told to send to (bring_in_addresses.go).
func (turn *turn) canvasWords(ctx context.Context, step workflowdoc.Step, places canvasdoc.Places) string {
	content := turn.drawn(ctx, step, "content")
	if !turn.state.quiet() && turn.workflow.Brought == "" {
		return content
	}
	blocks, err := canvasdoc.FromMarkdown(content, places)
	if err != nil {
		return content // whoever reads it says what is wrong
	}
	its, said := []string{}, addressesSaid{}
	if turn.workflow.Brought == "" {
		its = picturesInCanvas(map[string]any{"markdown": step.Word("content")}, places)
	} else if !turn.state.quiet() {
		said = saidIn(turn.state.Definition)
	}
	if stays := func(address string) bool {
		return slices.Contains(its, address) || turn.web.pictureFrom(ctx, address) == "" || said.has(address)
	}; slices.ContainsFunc(canvasdoc.Pictures(blocks), func(address string) bool { return !stays(address) }) {
		return canvasdoc.Markdown(canvasdoc.Linked(blocks, stays))
	}
	return content
}
