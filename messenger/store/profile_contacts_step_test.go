package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestProfileContactsStep: an organization from before the directory's
// contact fields has each of them once, off and in its section, beside those
// it had; one made since has them as it is made.
func TestProfileContactsStep(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Write(ctx, func(w *Writer) error {
		for _, line := range []string{
			`DELETE FROM profile_standard WHERE position > 9`,
			`INSERT INTO organizations (id, name, created_at) VALUES ('E1', 'E1', 1)`,
			stepProfileContacts,
			`INSERT INTO organizations (id, name, created_at) VALUES ('E2', 'E2', 1)`,
		} {
			if _, err := w.exec(line); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, org := range []string{"E1", "E2"} {
		fields, err := store.ProfileFields(ctx, org)
		if err != nil {
			t.Fatal(err)
		}
		sections, ids := map[string]string{}, map[string]bool{}
		for _, one := range fields {
			if !one.Hidden || one.Source == "scim" && one.Attribute == "" {
				t.Errorf("%s: %+v", org, one)
			}
			sections[one.Standard], ids[one.ID] = one.Section, true
		}
		if len(fields) != 13 || len(ids) != 13 || sections["employee_type"] != "header" || sections["alternate_email"] != "contact" ||
			sections["work_phone"] != "contact" || sections["mobile_phone"] != "contact" {
			t.Errorf("%s: %d fields, %v", org, len(fields), sections)
		}
	}
}
