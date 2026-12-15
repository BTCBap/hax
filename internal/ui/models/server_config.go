package models

import (
	"fmt"
	"strings"

	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
)

// maxRecentServers keeps the recent server list short, matching the config cap.
const maxRecentServers = 5

// sameServerEndpoint reports whether two entries point at the same server.
func sameServerEndpoint(a, b backend.SavedServer) bool {
	return strings.EqualFold(a.Host, b.Host) && a.Port == b.Port
}

// saveBackendConfig saves backendCfg while preserving every other setting in
// config.json and recording the chosen Electrum server as a recent entry for
// its network.
func saveBackendConfig(cm *config.ConfigManager, backendCfg *backend.BackendConfig, serverName string) error {
	if cm == nil {
		return fmt.Errorf("config manager unavailable")
	}
	if backendCfg == nil {
		return fmt.Errorf("backend configuration is required")
	}
	existing, err := cm.Load()
	if err != nil {
		return err
	}
	cfg := &config.AppConfig{Version: 1, FirstRunComplete: true}
	if existing != nil {
		*cfg = *existing
	}
	if cfg.Version < 1 {
		cfg.Version = 1
	}
	cfg.FirstRunComplete = true
	cfg.Backend = backendCfg

	if backendCfg.Type == backend.BackendTypeElectrum && backendCfg.Electrum != nil {
		ec := backendCfg.Electrum
		name := strings.TrimSpace(serverName)
		if name == "" {
			name = ec.Host
		}
		saved := backend.SavedServer{
			Name:    name,
			Host:    ec.Host,
			Port:    ec.Port,
			UseSSL:  ec.UseSSL,
			UseTor:  ec.UseTor,
			Network: backend.NormalizeNetwork(backendCfg.Network),
		}
		deduped := make([]backend.SavedServer, 0, maxRecentServers)
		deduped = append(deduped, saved)
		for _, rs := range cfg.RecentServers {
			if len(deduped) >= maxRecentServers {
				break
			}
			if sameServerEndpoint(rs, saved) {
				continue
			}
			deduped = append(deduped, rs)
		}
		cfg.RecentServers = deduped
	}
	return cm.Save(cfg)
}

// recentServersForNetwork returns the recent servers that provably belong to
// network. Legacy entries without a network are kept only when they name a
// known public server for that network.
func recentServersForNetwork(servers []backend.SavedServer, network string) []backend.SavedServer {
	return backend.FilterServersForNetwork(servers, network)
}

// removeRecentServer drops server from config.json's recent list without
// disturbing entries for other networks or unrelated settings.
func removeRecentServer(cm *config.ConfigManager, server backend.SavedServer) error {
	if cm == nil {
		return nil
	}
	existing, err := cm.Load()
	if err != nil {
		return err
	}
	if existing == nil {
		return nil
	}
	kept := make([]backend.SavedServer, 0, len(existing.RecentServers))
	for _, rs := range existing.RecentServers {
		if sameServerEndpoint(rs, server) {
			continue
		}
		kept = append(kept, rs)
	}
	existing.RecentServers = kept
	return cm.Save(existing)
}
