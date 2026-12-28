package messenger

import (
	"context"
	"maps"
	"strings"
)

// Where the MCP server's tools look: in the workspace the token is of, or, of
// an app installed over a whole organization, in each workspace it is added to
// that the person is in. The Web API's methods about a workspace want its name
// from such an app (orgTeamMethods), and an agent has none to give: what is
// found in each is put together for it.

// teams are the workspaces a method about one is called of: the one given, or
// all the token reaches — "" alone where it is of one, which goes unsaid.
func (c *mcpCaller) teams(given string) ([]string, error) {
	if given != "" || c.as.installation.Workspace != "" {
		return []string{given}, nil
	}
	ids := []string{}
	for _, one := range c.as.reached {
		ids = append(ids, one.ID)
	}
	if len(ids) == 0 {
		return nil, &mcpRefusal{"execution_failed: team_access_not_granted\n\nThe app is installed over the whole organization and added to no workspace of it yet. Its administrators add it to the person's workspace; the same call works then."}
	}
	return ids, nil
}

// oneTeam is the workspace something is made in: the one given, or the only one
// there is. Of several, the person's agent says which.
func (c *mcpCaller) oneTeam(given string) (string, error) {
	teams, err := c.teams(given)
	if err != nil || len(teams) == 1 {
		return strings.Join(teams, ""), err
	}
	named := []string{}
	for _, one := range c.as.reached {
		named = append(named, one.Name+" ("+one.ID+")")
	}
	return "", &mcpRefusal{"execution_failed: missing_argument: team_id\n\nThe person is in several workspaces of the organization. Say which with team_id: " + strings.Join(named, ", ") + ". Ask the person when what they said doesn't tell."}
}

// askedOf is a call's arguments, naming a workspace where there is one to name.
func askedOf(args map[string]any, team string) map[string]any {
	if team != "" {
		args["team_id"] = team
	}
	return args
}

// allOf are everything a method lists under a name, page after page, of every
// workspace it is asked of: each thing once, a person as they are where they are
// still in.
func (c *mcpCaller) allOf(ctx context.Context, method, listed string, args map[string]any) ([]map[string]any, error) {
	teams, err := c.teams(mcpArg(args, "team_id"))
	if err != nil {
		return nil, err
	}
	found, at := []map[string]any{}, map[string]int{}
	for _, team := range teams {
		asked := askedOf(maps.Clone(args), team)
		asked["limit"] = "1000"
		for range 50 {
			answer, err := c.call(ctx, method, asked)
			if err != nil {
				return nil, err
			}
			all, _ := answer[listed].([]any)
			for _, raw := range all {
				one, _ := raw.(map[string]any)
				id := mcpArg(one, "id")
				if was, known := at[id]; !known {
					at[id] = len(found)
					found = append(found, one)
				} else if found[was]["deleted"] == true {
					found[was] = one
				}
			}
			next := pageAfter(answer)
			if next == "" {
				break
			}
			asked["cursor"] = next
		}
	}
	return found, nil
}
