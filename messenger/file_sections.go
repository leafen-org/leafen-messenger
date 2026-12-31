package messenger

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/leafen-messenger/messenger/richtext"
)

// A person's own sections of files and links in the Files tab, beside Starred:
// kept whole in their preference file_sections as a JSON list, so every device of
// theirs has them. A file, or a link, is in one of them at most. Starred's links
// are a list of their own (starred_links), as its files are (starred_files).

// mostFileSections is how many sections one may make.
const mostFileSections = 100

type fileSection struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	Emoji string     `json:"emoji"`
	Files []string   `json:"files"`
	Links []keptLink `json:"links"`
}

// keptLink is a link among the files a person keeps: its address, its page's
// name and where its site's icon is, "" where they weren't known, as neither is
// kept of a thing of this server's.
type keptLink struct {
	Link  string `json:"link"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// linksOK says whether links are ones the screens can draw, none of them there
// already (kept).
func linksOK(links []keptLink, kept map[string]bool) bool {
	for _, one := range links {
		if !richtext.Opens(one.Link) || kept[one.Link] || utf8.RuneCountInString(one.Title) > mostFolderName ||
			one.Icon != "" && !strings.HasPrefix(one.Icon, "https://") && !strings.HasPrefix(one.Icon, "http://") {
			return false
		}
		kept[one.Link] = true
	}
	return true
}

// starredLinksOK says whether a value is links the screens can read: "" for
// none.
func starredLinksOK(value string) bool {
	if value == "" {
		return true
	}
	var links []keptLink
	return len(value) <= mostListed && json.Unmarshal([]byte(value), &links) == nil && linksOK(links, map[string]bool{})
}

// fileSectionsOK says whether a value is sections the screens can read: ""
// for none.
func fileSectionsOK(value string) bool {
	if value == "" {
		return true
	}
	var sections []fileSection
	if len(value) > mostListed || json.Unmarshal([]byte(value), &sections) != nil || len(sections) > mostFileSections {
		return false
	}
	made, files, links := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, one := range sections {
		if one.ID == "" || len(one.ID) > 32 || made[one.ID] || one.Name == "" || utf8.RuneCountInString(one.Name) > 80 || one.Emoji != "" && !emojiRule.MatchString(one.Emoji) {
			return false
		}
		made[one.ID] = true
		if slices.ContainsFunc(one.Files, func(file string) bool { return !fileIDRule.MatchString(file) || files[file] }) {
			return false
		}
		for _, file := range one.Files {
			files[file] = true
		}
		if !linksOK(one.Links, links) {
			return false
		}
	}
	return true
}
