package pairing

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lucideproxy/opendesk/host/internal/trust"
)

const retirePath = "/api/host/retire"

func Retire(ctx context.Context, machine *Machine) error {
	token, err := trust.HostClaim{Origin: machine.Server + retirePath, MachineID: machine.ID}.SignNow(machine.Key)
	if err != nil {
		return fmt.Errorf("sign retire token: %w", err)
	}
	if _, err := newAPI(machine.Server).send(ctx, http.MethodPost, retirePath, token, nil); err != nil {
		return fmt.Errorf("retire the old registration: %w", err)
	}
	return nil
}
