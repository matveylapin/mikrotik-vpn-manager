package main

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
)

// Remove explicitly excluded destinations before staging the inactive list.
func exclude(networks []string, raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return networks, nil
	}

	excluded, err := parse(raw)

	if err != nil || len(excluded) > 128 {
		return nil, errors.New("invalid_exclusions")
	}

	for _, item := range excluded {
		cut := netip.MustParsePrefix(item)
		next := make([]string, 0, len(networks))

		for _, network := range networks {
			block := netip.MustParsePrefix(network)

			if !block.Overlaps(cut) {
				next = append(next, network)
				continue
			}

			// Emit the sibling on each level down to the excluded prefix.
			for block.Bits() < cut.Bits() {
				bit := block.Bits()
				addr := block.Addr().As4()
				addr[bit/8] |= 1 << (7 - bit%8)
				left := netip.PrefixFrom(block.Addr(), bit+1)
				right := netip.PrefixFrom(netip.AddrFrom4(addr), bit+1)

				if right.Contains(cut.Addr()) {
					left, right = right, left
				}

				next = append(next, right.String())
				block = left
			}
		}

		if len(next) > 5000 || len(next) == 0 {
			return nil, errors.New("invalid_exclusions")
		}

		networks = next
	}

	slices.Sort(networks)
	return slices.Compact(networks), nil
}
