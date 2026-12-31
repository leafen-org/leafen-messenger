package messenger

import (
	"context"

	"leafen.org/leafen/leafen-messenger/messenger/huddle/media"
)

// The names of the two settings of the server's start for its calls (UseCallSettings).
const (
	CallsPortSetting    = media.PortSetting
	CallsAddressSetting = media.AddressSetting
)

// UseCallSettings hands the messenger what is written in the server's two
// start settings for its calls: the one port of UDP their sound and pictures
// come by, and the address people of other networks find it at. Both are
// for whoever keeps a server behind a firewall or a cluster's gateway; ""
// is what it is without them.
func (service *Service) UseCallSettings(port, address string) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.calls = media.Named(port, address)
}

func (service *Service) callsOutside() media.Outside {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return service.calls
}

// StartTroubles are what of the server's start settings the messenger can't
// go by now, for whoever administers the server.
func (service *Service) StartTroubles(ctx context.Context) []media.Trouble {
	service.mu.RLock()
	web := service.web
	service.mu.RUnlock()
	if web == nil {
		return nil
	}
	return web.media.Troubles(ctx)
}
