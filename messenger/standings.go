package messenger

import (
	"context"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// Standings is how the server's accounts stand in the messenger
// (app.Service's Standings): a member of any workspace is one of its
// people, someone in channels alone its guest.
func (service *Service) Standings() account.Standings {
	return account.Standings{
		Of: func(ctx context.Context, userIDs []string) (map[string]account.Standing, error) {
			data := service.Data()
			if data == nil {
				return nil, errNotOpen
			}
			members, err := data.MembersByAccount(ctx, userIDs)
			if err != nil {
				return nil, err
			}
			standings := map[string]account.Standing{}
			for id, member := range members {
				standings[id] = account.StandsAsGuest
				if member {
					standings[id] = account.StandsAsMember
				}
			}
			return standings, nil
		},
		Alone: func(ctx context.Context, userIDs []string) (map[string]bool, error) {
			data := service.Data()
			if data == nil {
				return nil, errNotOpen
			}
			return cameAlone(ctx, data, userIDs)
		},
		Version: func(ctx context.Context) (string, error) {
			data := service.Data()
			if data == nil {
				return "", errNotOpen
			}
			return data.MembersVersion(ctx)
		},
	}
}

// cameAlone says which of the accounts are members of the messenger only by
// having come by themselves into workspaces that were open: until 0.10.4 those
// let in anyone with an account on the server, a guest of a page or a file as
// well (fromOutside). One whose address a workspace's own list lets in came by
// the word of whoever looks after it.
func cameAlone(ctx context.Context, data *store.Store, accounts []string) (map[string]bool, error) {
	came, err := data.CameAlone(ctx, accounts)
	if err != nil {
		return nil, err
	}
	alone := map[string]bool{}
	for id, places := range came {
		alone[id] = true
		for _, place := range places {
			set, err := settingsOf(ctx, data, place.Workspace)
			if err != nil {
				return nil, err
			}
			if set.joinsByDomain(place.Email) {
				delete(alone, id)
			}
		}
	}
	return alone, nil
}
