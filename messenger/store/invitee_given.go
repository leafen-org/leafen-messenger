package store

// What administrators made someone invited, beside what others gave them
// (invitee_places.go): the profile written for them, and a channel's manager.
// They are the person's as they come, who comes with neither: what they say
// of themselves stands.

// profileGiven are what is written in a profile for someone else. Their name
// isn't among them: they say it as they come.
var profileGiven = []string{"title", "phone", "pronouns", "name_pronunciation", "start_date"}

// takesProfile has the person's profile (p) take on what is said in the
// invited one's (i) and nowhere in theirs, of the claims (c) that hold.
func takesProfile(claims, holds string) []string {
	takes := ""
	for _, field := range profileGiven {
		if takes != "" {
			takes += ", "
		}
		takes += field + ` = iif(p.` + field + ` = '', i.` + field + `, p.` + field + `)`
	}
	return []string{
		`UPDATE profiles AS p SET ` + takes + ` FROM ` + claims + ` AS c JOIN profiles AS i ON i.user = c.old
	WHERE p.user = c.new AND p.org = i.org` + holds,
		`INSERT INTO profile_values (user, field, value, alt) SELECT p.user, v.field, v.value, v.alt FROM ` + claims + ` AS c
	JOIN profile_values AS v ON v.user = c.old JOIN profiles AS p ON p.user = c.new JOIN profile_fields AS f ON f.id = v.field AND f.org = p.org
	WHERE true` + holds + ` ON CONFLICT DO NOTHING`,
	}
}

// claimGiven gives the person (?2) what administrators made the invited one
// (?1): before the channels they were both put in are the person's alone.
func (w *Writer) claimGiven(invitee, person int64) error {
	for _, move := range append(takesProfile(oneClaim, ""),
		`UPDATE conversation_members AS p SET channel_manager = 1, manager_since = i.manager_since FROM conversation_members AS i
	WHERE i.user = ?1 AND i.channel_manager = 1 AND p.conversation = i.conversation AND p.user = ?2 AND p.channel_manager = 0`,
		`DELETE FROM profile_values WHERE user = ?1 AND ?2 = ?2`) {
		if _, err := w.exec(move, invitee, person); err != nil {
			return err
		}
	}
	return nil
}

// stepInviteesNamed gives those who came by an invitation before an arrival
// did what a channel or an app still says of the invited one, and the profile
// written for them where they haven't touched theirs since they came. It
// changes words alone and adds a profile's field where there is none, so it
// can't fail for what a file holds either (stepInviteesRead).
var stepInviteesNamed = func() string {
	sql := claimedInvitees
	for _, word := range inviteeWords {
		switch word.table {
		case "conversations", "app_access", "admin_app_acl":
			sql += word.backfill()
		}
	}
	for _, take := range takesProfile(everyClaim, ` AND p.updated_at <= (SELECT u.created_at FROM users AS u WHERE u.pk = p.user)`) {
		sql += take + ";\n"
	}
	return sql + "DROP TABLE temp.claimed_invitees;\n"
}()
