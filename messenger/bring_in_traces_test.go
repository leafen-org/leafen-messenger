package messenger

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"slices"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// TestChannelFilesNameNobody: a file goes without what it says of who made it,
// and one that may still say it is counted for whoever shares it.
func TestChannelFilesNameNobody(t *testing.T) {
	one := channelToShare(t)
	document := bytes.Buffer{}
	written := zip.NewWriter(&document)
	for name, words := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/></Types>`,
		"docProps/core.xml":   `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:creator>SECRET writer</dc:creator></cp:coreProperties>`,
		"word/document.xml":   `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Roast slowly</w:t></w:r></w:p></w:body></w:document>`,
	} {
		entry, err := written.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(words)); err != nil {
			t.Fatal(err)
		}
	}
	if err := written.Close(); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{one.put("roast.docx", document.String(), one.channel), one.put("roast.pdf", "%PDF-1.4 /Author (SECRET writer)", one.channel)} {
		one.here(sharesAdmin, "conversations.tabs.add", map[string]string{"channel": one.channel, "file_id": file})
	}
	one.here(sharesAdmin, "conversations.setTopic", map[string]string{"channel": one.channel, "topic": "Write to beans@example.test, not Beans@example.test"})
	part, packed := one.pack(false)
	if again, _ := one.pack(false); !bytes.Equal(part, again) {
		t.Error("packed again, the part is another")
	}
	archive, err := zip.NewReader(bytes.NewReader(part), int64(len(part)))
	if err != nil {
		t.Fatal(err)
	}
	named, roast := 0, false
	for _, file := range archive.File {
		opened, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		words, err := io.ReadAll(opened)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(words, []byte("SECRET")) {
			named++
		}
		roast = roast || bytes.Contains(words, []byte("Roast slowly"))
	}
	if named != 1 || !roast {
		t.Errorf("%d files name who made them, of which a PDF alone may; what a document says went: %v", named, roast)
	}
	if !slices.Contains(packed.Holds.Counts, bringin.Count{Of: "namedFiles", N: 1}) || !slices.Contains(packed.Holds.Counts, bringin.Count{Of: "emails", N: 1}) {
		t.Errorf("told of it: %v", packed.Holds.Counts)
	}
	offer, err := one.from.BringIn().Offer(context.Background(), account.Identity{UserID: sharesAdmin}, one.thing(), false, false)
	if err != nil || inJSON(offer.Goes) != inJSON(packed.Holds) {
		t.Errorf("the window tells %s, the part has %s (%v)", inJSON(offer.Goes), inJSON(packed.Holds), err)
	}
	one.bring("named", part, nil, nil)
}
