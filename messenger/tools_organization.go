package messenger

// organizationTools are for whoever looks after an organization of several
// workspaces (org_members.go); a role below an owner's is given and taken by
// messenger-make-admin and messenger-make-member, with its ID.
func organizationTools() []apiTool {
	user := text("The member's ID (U…).")
	return []apiTool{
		{name: "list-org-members", title: "List the organization's members", method: "admin.organization.members", reads: true,
			about: "Lists the people of an organization of several workspaces, whoever looks after it first: what each is in it and in its workspaces, and what the caller may make them (may). For its owners and administrators, 100 at a time (cursor for more).",
			input: map[string]any{"query": text("Words in their name, email or ID."), "leads": yes("Only its owners and administrators."), "cursor": text(aCursor)}},
		{name: "make-org-owner", title: "Make someone an owner of the organization", method: "admin.users.setOwner",
			about: "Makes a full member an owner of the whole organization, in each of its workspaces. For its owners; only its primary owner takes that back (messenger-make-admin, messenger-make-member).",
			input: map[string]any{"user_id": user, "team_id": text("The organization's ID (E…), the enterprise_id of messenger-list-org-members.")}, needs: []string{"user_id", "team_id"}},
		{name: "transfer-org-ownership", title: "Transfer the organization's ownership", method: "admin.organization.transferOwnership",
			about: "Makes a full member the primary owner of an organization of several workspaces; whoever is it now, who alone may ask for this, becomes one of its owners. Each workspace stays whose it is. Only the new one can transfer it again.", input: map[string]any{"user_id": user}, needs: []string{"user_id"}},
	}
}
