package messenger

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/leafen-messenger/messenger/listdoc"
	"leafen.org/leafen/leafen-messenger/messenger/workflowdoc"
)

// A channel as it goes from one Leafen to another: what it is set up with — its
// canvases, lists, workflows, files, links and tabs —, and none of what was said
// in it nor of who is in it. The part is a ZIP of its own, its entries stored:
// channelEntry, then each file's bytes (fileEntry).
//
// What it names has a name of the part's own, never this server's: a person is a
// role (bringin.RoleMark), a file, a canvas or a list a filed name, the channel
// itself thisChannel. An address of this server's that leads to one of them is
// what it leads to after linkMark.
const (
	channelPartVersion = 1
	channelEntry       = "channel.json"
	fileEntry          = "files/%s"

	filedMark   = "file:"
	thisChannel = "channel:this"
	linkMark    = "share:"
)

// The most a part may hold, the channel's words apart from its files' bytes.
const (
	mostPartWords     = 64 << 20
	mostPartGiven     = 200
	mostPartFiles     = 2000
	mostPartRows      = 50_000
	mostPartWorkflows = 100
	mostPartLinks     = 500
	// mostPartNames is how high the names of its files, canvases and lists go.
	mostPartNames = mostPartGiven + mostPartFiles
)

type partChannel struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Private bool   `json:"private,omitzero"`
	Topic   string `json:"topic,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	// Roles are what the people in it are called, for where nobody is given one.
	Roles     map[string]string `json:"roles,omitempty"`
	Tabs      []partTab         `json:"tabs,omitempty"`
	Canvases  []partCanvas      `json:"canvases,omitempty"`
	Lists     []partList        `json:"lists,omitempty"`
	Files     []partFile        `json:"files,omitempty"`
	Workflows []partWorkflow    `json:"workflows,omitempty"`
}

// partTab is a tab: a canvas, a list or a file (Of), a link, a folder of links
// and files, or one of those every channel has, shown or hidden on purpose.
type partTab struct {
	Kind   string     `json:"kind"`
	Of     string     `json:"of,omitempty"`
	Label  string     `json:"label,omitempty"`
	Link   string     `json:"link,omitempty"`
	Quiet  bool       `json:"quiet,omitzero"`
	Hidden *bool      `json:"hidden,omitempty"`
	Holds  []partMark `json:"holds,omitempty"`
}

// partMark is a link or a file in a folder.
type partMark struct {
	Title string `json:"title,omitempty"`
	Link  string `json:"link,omitempty"`
	Emoji string `json:"emoji,omitempty"`
	Of    string `json:"of,omitempty"`
}

// partCanvas is a canvas, its title's line and its blocks as canvasdoc.JSON
// writes them: Markdown has no empty lines, no underline and no width of a
// table's columns. Own is the channel's own.
type partCanvas struct {
	Name   string          `json:"name"`
	Title  json.RawMessage `json:"title,omitempty"`
	Blocks json.RawMessage `json:"blocks,omitempty"`
	Cover  string          `json:"cover,omitempty"`
	Own    bool            `json:"own,omitzero"`
}

type partList struct {
	Name    string           `json:"name"`
	Title   string           `json:"title"`
	About   json.RawMessage  `json:"about,omitempty"`
	Tasks   bool             `json:"tasks,omitzero"`
	Columns []listdoc.Column `json:"columns"`
	Views   []listdoc.View   `json:"views,omitempty"`
	Rows    []partRow        `json:"rows,omitempty"`
}

// partRow is an item, after the one it stands under (Under, that one's place
// among them from one).
type partRow struct {
	Under int                        `json:"under,omitzero"`
	Cells map[string]json.RawMessage `json:"cells,omitempty"`
}

type partFile struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Called is its own name, which says what kind of file it is.
	Called string `json:"called"`
	Alt    string `json:"alt,omitempty"`
	Bytes  int64  `json:"bytes"`
}

// partWorkflow is what a workflow does. Whatever starts it, it starts nothing
// until someone there has it run.
type partWorkflow struct {
	Name     string                 `json:"name"`
	Title    string                 `json:"title"`
	About    string                 `json:"about,omitempty"`
	Does     workflowdoc.Definition `json:"does"`
	InTab    bool                   `json:"inTab,omitzero"`
	Featured bool                   `json:"featured,omitzero"`
}

var (
	filedName    = regexp.MustCompile(`^file:[1-9][0-9]{0,4}$`)
	roleName     = regexp.MustCompile(`^role:[a-z0-9]{1,16}$`)
	workflowName = regexp.MustCompile(`^workflow:[1-9][0-9]{0,4}$`)
)

func filed(n int) string { return filedMark + strconv.Itoa(n) }

// openPart is a part as it came, its bytes and what its words say.
type openPart struct {
	opened  bringin.Opened
	entries map[string]*zip.File
	channel partChannel
	// names are where each file, canvas and list of it is opened, by its name in
	// the part.
	names map[string]string
}

func (part *openPart) Close() error { return part.opened.Close() }

// damaged is a part no messenger wrote: said to whoever brings it in, and not
// tried again.
func damaged(detail string, args ...any) error {
	return &damagedPart{fmt.Sprintf(detail, args...)}
}

type damagedPart struct{ detail string }

func (part *damagedPart) Error() string { return "the channel's part is damaged: " + part.detail }

// readPart opens a part and reads what it says, checked for its shape and size:
// whoever made it may have made it by hand. What it holds is read as each is
// brought in (bring_in_make.go).
func readPart(open func() (bringin.Opened, error)) (*openPart, error) {
	opened, err := open()
	if err != nil {
		return nil, err
	}
	part := &openPart{opened: opened, entries: map[string]*zip.File{}}
	if err := part.read(); err != nil {
		return nil, errors.Join(err, opened.Close())
	}
	return part, nil
}

func (part *openPart) read() error {
	archive, err := zip.NewReader(part.opened, part.opened.Size())
	if err != nil {
		if errors.Is(err, zip.ErrFormat) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return damaged("it is no archive")
		}
		return err
	}
	if len(archive.File) > mostPartFiles+1 {
		return damaged("more than %d files", mostPartFiles)
	}
	for _, entry := range archive.File {
		// Stored alone, so its bytes are as many as they were said to be.
		if entry.Method != zip.Store || entry.CompressedSize64 != entry.UncompressedSize64 || part.entries[entry.Name] != nil {
			return damaged("%q", entry.Name)
		}
		part.entries[entry.Name] = entry
	}
	words := part.entries[channelEntry]
	if words == nil || words.UncompressedSize64 > mostPartWords {
		return damaged("no %s it can hold", channelEntry)
	}
	reader, err := words.Open()
	if err != nil {
		return damaged("%s", channelEntry)
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, mostPartWords+1))
	if errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
		return damaged("%s", channelEntry)
	} else if err != nil {
		return err
	}
	if err := bringin.ReadJSON(raw, &part.channel); err != nil {
		return damaged("%s", err)
	}
	return part.check()
}

// check says what of a part's shape is none: too many of something, or a name
// that is none or stands twice.
func (part *openPart) check() error {
	channel := part.channel
	if channel.Version != channelPartVersion {
		return damaged("version %d", channel.Version)
	}
	rows, links := 0, 0
	for _, list := range channel.Lists {
		rows += len(list.Rows)
	}
	for _, tab := range channel.Tabs {
		links += 1 + len(tab.Holds)
	}
	switch {
	case len(channel.Canvases)+len(channel.Lists) > mostPartGiven:
		return damaged("more than %d canvases and lists", mostPartGiven)
	case len(channel.Files) > mostPartFiles:
		return damaged("more than %d files", mostPartFiles)
	case rows > mostPartRows:
		return damaged("more than %d items", mostPartRows)
	case len(channel.Workflows) > mostPartWorkflows:
		return damaged("more than %d workflows", mostPartWorkflows)
	case links > mostPartLinks || len(channel.Tabs) > mostTabs:
		return damaged("more tabs or links than a channel has")
	case len(channel.Roles) > bringin.RolesMost:
		return damaged("more than %d roles", bringin.RolesMost)
	}
	part.names = map[string]string{}
	name := func(name, opens string) error {
		if number, err := strconv.Atoi(strings.TrimPrefix(name, filedMark)); !filedName.MatchString(name) || err != nil || number > mostPartNames || part.names[name] != "" {
			return damaged("%q", name)
		}
		part.names[name] = opens
		return nil
	}
	for _, one := range channel.Canvases {
		if err := name(one.Name, "docs/"); err != nil {
			return err
		}
	}
	for _, one := range channel.Lists {
		if err := name(one.Name, "lists/"); err != nil {
			return err
		}
	}
	for _, one := range channel.Files {
		if err := name(one.Name, "files/"); err != nil {
			return err
		}
		entry := part.entries[fmt.Sprintf(fileEntry, strings.TrimPrefix(one.Name, filedMark))]
		if entry == nil || one.Bytes <= 0 || uint64(one.Bytes) != entry.UncompressedSize64 {
			return damaged("%q", one.Name)
		}
	}
	named := map[string]bool{}
	for _, one := range channel.Workflows {
		if !workflowName.MatchString(one.Name) || named[one.Name] {
			return damaged("%q", one.Name)
		}
		named[one.Name] = true
	}
	return nil
}

// bytes opens a file of the part.
func (part *openPart) bytes(file partFile) (io.ReadCloser, error) {
	return part.entries[fmt.Sprintf(fileEntry, strings.TrimPrefix(file.Name, filedMark))].Open()
}

// looks is a file of the part to look into, wherever in it.
func (part *openPart) looks(file partFile) (io.ReaderAt, error) {
	entry := part.entries[fmt.Sprintf(fileEntry, strings.TrimPrefix(file.Name, filedMark))]
	at, err := entry.DataOffset()
	if err != nil {
		return nil, damaged("%q", file.Name)
	}
	return io.NewSectionReader(part.opened, at, int64(entry.UncompressedSize64)), nil
}
