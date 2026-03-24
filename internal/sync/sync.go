package sync

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"unifi-adguard-sync/internal/adguard"
	"unifi-adguard-sync/internal/config"
	"unifi-adguard-sync/internal/unifi"
)

// Run performs a single sync pass: fetches all UniFi clients and adds or
// updates them in AdGuard Home. When reset is true, all existing AdGuard
// clients are deleted before syncing.
func Run(cfg *config.Config, reset bool) error {
	// ── UniFi ────────────────────────────────────────────────────────────────

	unifiClient, err := unifi.New(cfg.UnifiHost, cfg.UnifiSite)
	if err != nil {
		return fmt.Errorf("creating UniFi client: %w", err)
	}

	slog.Info("logging in to UniFi", "host", cfg.UnifiHost)
	if err := unifiClient.Login(cfg.UnifiUsername, cfg.UnifiPassword, cfg.UnifiTOTPSecret); err != nil {
		return fmt.Errorf("UniFi login: %w", err)
	}

	slog.Info("fetching UniFi clients")
	unifiDevices, err := unifiClient.GetClients()
	if err != nil {
		return fmt.Errorf("fetching UniFi clients: %w", err)
	}
	slog.Info("fetched UniFi clients", "count", len(unifiDevices))

	for _, d := range unifiDevices {
		slog.Debug("unifi client", "name", d.Name, "hostname", d.Hostname, "ip", d.IP, "mac", d.MAC)
	}

	// ── AdGuard Home ─────────────────────────────────────────────────────────

	agClient, err := adguard.New(cfg.AdguardHost)
	if err != nil {
		return fmt.Errorf("creating AdGuard client: %w", err)
	}

	slog.Info("logging in to AdGuard Home", "host", cfg.AdguardHost)
	if err := agClient.Login(cfg.AdguardUsername, cfg.AdguardPassword); err != nil {
		return fmt.Errorf("AdGuard login: %w", err)
	}

	slog.Info("fetching AdGuard clients")
	agClients, err := agClient.GetClients()
	if err != nil {
		return fmt.Errorf("fetching AdGuard clients: %w", err)
	}
	slog.Info("fetched AdGuard clients", "count", len(agClients))

	for _, c := range agClients {
		slog.Debug("adguard client", "name", c.Name, "ids", c.IDs)
	}

	// ── Reset ─────────────────────────────────────────────────────────────────

	if reset {
		slog.Info("reset flag set — deleting all AdGuard clients", "count", len(agClients))
		for _, c := range agClients {
			slog.Info("deleting client", "name", c.Name)
			if err := agClient.DeleteClient(c.Name); err != nil {
				slog.Warn("could not delete client", "name", c.Name, "err", err)
			}
		}
		agClients = nil
	}

	// ── Build lookup maps ─────────────────────────────────────────────────────
	// ipToName: IP → existing AdGuard client name
	// nameSet:  lower-cased name → true (for collision detection)
	ipToName := make(map[string]string)
	nameSet := make(map[string]bool)

	for _, c := range agClients {
		nameSet[strings.ToLower(c.Name)] = true
		for _, id := range c.IDs {
			ipToName[id] = c.Name
		}
	}

	// ── Sync ──────────────────────────────────────────────────────────────────

	var added, updated, skipped int

	for _, device := range unifiDevices {
		name := device.DisplayName()
		ip := device.IP

		if name == "" || ip == "" {
			slog.Debug("skipping client with no name or IP", "name", device.Name, "hostname", device.Hostname, "ip", ip)
			continue
		}

		entry := adguard.ClientEntry{
			Name:                     name,
			IDs:                      []string{ip},
			Tags:                     []string{},
			UseGlobalSettings:        true,
			UseGlobalBlockedServices: true,
		}

		if existingName, ipKnown := ipToName[ip]; ipKnown {
			// IP already in AdGuard — update only if the name changed.
			if strings.EqualFold(existingName, name) {
				slog.Debug("no change", "name", name, "ip", ip)
				continue
			}

			slog.Info("updating client", "old_name", existingName, "new_name", name, "ip", ip)
			if err := agClient.UpdateClient(existingName, entry); err != nil {
				slog.Warn("could not update client", "name", existingName, "err", err)
				skipped++
				continue
			}

			delete(nameSet, strings.ToLower(existingName))
			nameSet[strings.ToLower(name)] = true
			ipToName[ip] = name
			updated++

		} else if nameSet[strings.ToLower(name)] {
			// A different IP already uses this name — skip to avoid collision.
			slog.Warn("skipping client with duplicate name", "name", name, "ip", ip)
			skipped++

		} else {
			// Brand-new client — add it.
			slog.Info("adding client", "name", name, "ip", ip)
			if err := agClient.AddClient(entry); err != nil {
				var apiErr *adguard.APIError
				if errors.As(err, &apiErr) && apiErr.IsDuplicate() {
					slog.Warn("skipping duplicate reported by AdGuard", "name", name, "ip", ip)
				} else {
					slog.Warn("could not add client", "name", name, "ip", ip, "err", err)
				}
				skipped++
				continue
			}

			nameSet[strings.ToLower(name)] = true
			ipToName[ip] = name
			added++
		}
	}

	slog.Info("sync complete", "added", added, "updated", updated, "skipped", skipped)
	return nil
}
