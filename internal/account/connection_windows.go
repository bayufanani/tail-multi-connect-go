package account

import (
	"errors"
	"fmt"
	"github.com/tailscale/wireguard-go/tun"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"net/netip"
	"tail-multi-connect-go/internal/profile"
)

// tsnet sets the default Wintun GUID to the one used by the official Windows client.
func adapterGUID(id string) (windows.GUID, error) {
	if !profile.ValidID(id) {
		return windows.GUID{}, errors.New("invalid account ID")
	}
	return windows.GUIDFromString(fmt.Sprintf("{%s-%s-%s-%s-%s}", id[:8], id[8:12], id[12:16], id[16:20], id[20:]))
}

func openAdapter(id string) (tun.Device, *adapter, func(), error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, nil, nil, errors.New("Reinstall the Tail Multi Connect service to use Wintun.")
	}
	dll, err := windows.LoadLibraryEx("wintun.dll", 0, windows.LOAD_LIBRARY_SEARCH_APPLICATION_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("Install wintun.dll beside the executable: %w", err)
	}

	guid, err := adapterGUID(id)
	if err != nil {
		windows.FreeLibrary(dll)
		return nil, nil, nil, err
	}
	dev, err := tun.CreateTUNWithRequestedGUID("TMC-"+id[:12], &guid, 1280)
	if err != nil {
		windows.FreeLibrary(dll)
		return nil, nil, nil, fmt.Errorf("Wintun: %w", err)
	}

	nic := adapter{id: winipcfg.LUID(dev.(*tun.NativeTun).LUID()), routes: make(map[netip.Addr]bool)}

	return dev, &nic, func() { dev.Close(); windows.FreeLibrary(dll) }, nil
}

func (a *adapter) dnsID(id string) string { return id }
