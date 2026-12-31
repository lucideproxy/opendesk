package platform

import "github.com/lucideproxy/opendesk/host/internal/display"

func (n native) DisplayFitter(string) (display.Fitter, error) {
	return display.Fitter{Open: n.shared.OpenMonitor, Unavailable: display.ErrUnavailable}, nil
}
